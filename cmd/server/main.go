package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"chat-v2/internal/auth"
	"chat-v2/internal/config"
	"chat-v2/internal/conversation"
	"chat-v2/internal/dm"
	"chat-v2/internal/domain"
	"chat-v2/internal/friend"
	"chat-v2/internal/group"
	"chat-v2/internal/message"
	"chat-v2/internal/metrics"
	"chat-v2/internal/middleware"
	"chat-v2/internal/pkg/logger"
	"chat-v2/internal/realtime"
	"chat-v2/internal/storage/mongo"
	"chat-v2/internal/storage/postgres"
	"chat-v2/internal/storage/redis"
	"chat-v2/internal/user"
)

func main() {
	// Load config
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Init logger
	logger.Init(cfg.Env)
	logger.Info("Starting Relay server...", "env", cfg.Env)

	// Register Prometheus metrics
	metrics.Register(prometheus.DefaultRegisterer)

	// Connect to Postgres
	db, err := postgres.NewClient(cfg.DBSource)
	if err != nil {
		logger.Error("Failed to connect to database", "error", err)
		log.Fatalf("Database connection failed: %v", err)
	}
	defer db.Close()
	logger.Info("Database connected")

	// Connect to Redis
	redisClient, err := redis.NewClient(cfg.RedisAddr, cfg.RedisUsername, cfg.RedisPassword, cfg.RedisDB, cfg.RedisTLS)
	if err != nil || redisClient == nil {
		if cfg.Env == "production" {
			log.Fatalf("Redis required in production: %v", err)
		}
		logger.Warn("Redis unavailable, using in-memory fallbacks", "error", err)
	} else {
		defer redisClient.Close()
		logger.Info("Redis connected", "addr", cfg.RedisAddr, "db", cfg.RedisDB, "tls", cfg.RedisTLS)
	}

	// connect to MongoDB
	var mongoClient *mongo.Client
	mongoClient, err = mongo.NewClient(cfg.MongoURI, cfg.MongoDBName)
	if err != nil {
		if cfg.Env == "production" {
			log.Fatalf("MongoDB required in production: %v", err)
		}
		logger.Warn("MongoDB unavailable, new DM/Group APIs won't work", "error", err)
	} else {
		defer mongoClient.Close(context.Background())
		logger.Info("MongoDB connected", "db", cfg.MongoDBName)
	}

	// Init stores
	presenceStore := redis.NewPresenceStore(redisClient)

	// Init repositories
	userRepo := user.NewRepository(db)
	convRepo := conversation.NewRepository(db)

	// Legacy Ent-based message repo (used by existing service/handler)
	msgRepoLegacy := message.NewRepository(db)

	// New MongoDB message repo (for new DM/Group APIs)
	var mongoMsgRepo *message.MongoRepository
	if mongoClient != nil {
		mongoMsgRepo = message.NewMongoRepository(mongoClient)
		idxCtx, idxCancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := mongoMsgRepo.EnsureIndexes(idxCtx); err != nil {
			logger.Warn("Failed to ensure MongoDB message indexes", "error", err)
		}
		idxCancel()
	}

	// DM / Group / Friend repositories (ent-based)
	dmRepo := dm.NewRepository(db)
	groupRepo := group.NewRepository(db)
	friendRepo := friend.NewRepository(db)

	// Init JWT
	jwtMaker, err := auth.NewJWTMaker(cfg.JWTSecret)
	if err != nil {
		log.Fatalf("Failed to create JWT maker: %v", err)
	}

	// Init caches
	participantCache := conversation.NewParticipantCache(redisClient, convRepo)

	var msgCache message.MsgCache
	if redisClient != nil {
		msgCache = message.NewRedisCache(redisClient, 24*time.Hour)
	} else {
		msgCache = message.NewMemoryCache(10 * time.Minute)
	}

	// Init hub
	hub := realtime.NewHub()
	go hub.Run()
	go hub.StartIdleChecker(5*time.Minute, 1*time.Minute)

	// Init publisher
	var publisher domain.EventPublisher
	if redisClient != nil {
		redisPub := realtime.NewRedisPublisher(redisClient)
		if err := redisPub.Subscribe(context.Background(), hub); err != nil {
			logger.Warn("Redis pub/sub failed, using local", "error", err)
			publisher = realtime.NewLocalPublisher(hub)
		} else {
			publisher = redisPub
			logger.Info("Using Redis Pub/Sub")
		}
	} else {
		publisher = realtime.NewLocalPublisher(hub)
		logger.Info("Using local publisher")
	}

	// Init services
	var dedup message.DedupChecker
	if redisClient != nil {
		dedup = redis.NewDedupChecker(redisClient)
	}
	var cachedMsgService *message.CachedService
	if mongoMsgRepo != nil {
		msgService := message.NewService(mongoMsgRepo, dmRepo, groupRepo, publisher, dedup)
		cachedMsgService = message.NewCachedService(msgService, msgCache)
	}

	// Init handlers
	userHandler := user.NewHandler(userRepo, jwtMaker)
	convHandler := conversation.NewHandler(convRepo, userRepo, presenceStore, participantCache)
	msgHandler := message.NewHandler(msgRepoLegacy, participantCache, msgCache)
	wsHandler := realtime.NewHandler(hub, userRepo, dmRepo, groupRepo, cachedMsgService, presenceStore, cfg.WSAllowedOrigins)

	// DM / Group handlers (need mongoMsgRepo; skip if MongoDB unavailable)
	var dmHandler *dm.Handler
	var groupHandler *group.Handler
	if mongoMsgRepo != nil {
		dmHandler = dm.NewHandler(dmRepo, mongoMsgRepo)
		groupHandler = group.NewHandler(groupRepo, mongoMsgRepo)
	}

	// Friend handler (ent-only, no MongoDB dependency)
	friendHandler := friend.NewHandler(friendRepo)

	// Setup routes
	mux := http.NewServeMux()
	authMW := auth.Middleware(jwtMaker)

	// Rate limiters (with trusted proxy config for proper client IP detection)
	loginRL := middleware.RateLimitWithConfig(redisClient, "login", 5, time.Minute, cfg.TrustedProxies)
	signupRL := middleware.RateLimitWithConfig(redisClient, "signup", 3, time.Hour, cfg.TrustedProxies)
	apiRL := middleware.RateLimitWithConfig(redisClient, "api", 60, time.Minute, cfg.TrustedProxies)
	wsRL := middleware.RateLimitWithConfig(redisClient, "ws", 10, time.Minute, cfg.TrustedProxies)

	// Health
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Auth routes
	mux.Handle("POST /api/signup", signupRL(userHandler.SignUp()))
	mux.Handle("POST /api/login", loginRL(userHandler.Login()))
	mux.Handle("POST /api/logout", authMW(userHandler.Logout()))
	mux.Handle("GET /api/me", apiRL(authMW(userHandler.Me())))
	mux.Handle("GET /api/users/search", apiRL(authMW(userHandler.Search())))

	// Conversation routes
	mux.Handle("POST /api/conversation/create", apiRL(authMW(convHandler.Create())))
	mux.Handle("GET /api/conversation/list", apiRL(authMW(convHandler.List())))
	mux.Handle("POST /api/conversation/join", apiRL(authMW(convHandler.Join())))
	mux.Handle("POST /api/conversation/leave", apiRL(authMW(convHandler.Leave())))
	mux.Handle("GET /api/conversation/members", apiRL(authMW(convHandler.Members())))
	mux.Handle("GET /api/conversation/messages", apiRL(authMW(msgHandler.List())))

	// DM routes
	if dmHandler != nil {
		mux.Handle("POST /api/dm/create", apiRL(authMW(dmHandler.Create())))
		mux.Handle("GET /api/dm/list", apiRL(authMW(dmHandler.List())))
		mux.Handle("GET /api/dm/{id}/messages", apiRL(authMW(dmHandler.Messages())))
	}

	// Group routes
	if groupHandler != nil {
		mux.Handle("POST /api/group/create", apiRL(authMW(groupHandler.Create())))
		mux.Handle("GET /api/group/list", apiRL(authMW(groupHandler.List())))
		mux.Handle("GET /api/group/public", apiRL(authMW(groupHandler.Public())))
		mux.Handle("GET /api/group/{id}/messages", apiRL(authMW(groupHandler.GetMessages())))
		mux.Handle("POST /api/group/{id}/join", apiRL(authMW(groupHandler.Join())))
		mux.Handle("GET /api/group/{id}/requests", apiRL(authMW(groupHandler.PendingRequests())))
		mux.Handle("POST /api/group/{id}/requests/{requestId}/reject", apiRL(authMW(groupHandler.RejectRequest())))
		mux.Handle("POST /api/group/{id}/requests/{requestId}/approve", apiRL(authMW(groupHandler.ApproveRequest())))
	}

	// Friend routes
	mux.Handle("POST /api/friend/request", apiRL(authMW(friendHandler.Request())))
	mux.Handle("POST /api/friend/{id}/accept", apiRL(authMW(friendHandler.Accept())))
	mux.Handle("POST /api/friend/{id}/reject", apiRL(authMW(friendHandler.Reject())))
	mux.Handle("GET /api/friend/pending", apiRL(authMW(friendHandler.Pending())))
	mux.Handle("GET /api/friend/list", apiRL(authMW(friendHandler.List())))

	// Presence
	mux.Handle("GET /api/presence", apiRL(authMW(convHandler.Presence())))

	// WebSocket
	mux.Handle("GET /api/ws", wsRL(authMW(wsHandler)))

	// Metrics endpoint
	mux.Handle("/metrics", promhttp.Handler())

	// Apply CORS
	handler := middleware.CORS(cfg.WSAllowedOrigins)(mux)

	// Apply request ID middleware (before metrics so request_id is available)
	handler = middleware.RequestID(handler)

	// Apply Prometheus metrics middleware
	handler = middleware.Metrics()(handler)

	// Apply logging middleware
	// handler = middleware.Logging(logger.GetLogger())(handler)

	// Start server
	server := &http.Server{
		Addr:    fmt.Sprintf(":%s", cfg.Port),
		Handler: handler,
	}

	go func() {
		logger.Info("Server starting", "port", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// Graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	logger.Info("Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	server.Shutdown(ctx)
	hub.Stop()
	<-hub.Done()

	logger.Info("Server stopped")
}
