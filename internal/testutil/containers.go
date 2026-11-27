package testutil

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.mongodb.org/mongo-driver/v2/bson"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/storage/mongo"
)

// PostgresContainer holds a running PostgreSQL testcontainer (or external DSN) and its DSN.
type PostgresContainer struct {
	Container *tcpostgres.PostgresContainer
	DSN       string
}

// Close terminates the underlying container if one was started.
func (p *PostgresContainer) Close(ctx context.Context) error {
	if p != nil && p.Container != nil {
		return p.Container.Terminate(ctx)
	}
	return nil
}

// RedisContainer holds a running Redis testcontainer (or external address) and its endpoint.
type RedisContainer struct {
	Container *tcredis.RedisContainer
	Addr      string
}

// Close terminates the underlying container if one was started.
func (r *RedisContainer) Close(ctx context.Context) error {
	if r != nil && r.Container != nil {
		return r.Container.Terminate(ctx)
	}
	return nil
}

// MongoContainer holds a running MongoDB testcontainer (or external URI) and its connection info.
type MongoContainer struct {
	Container testcontainers.Container
	URI       string
	DBName    string
}

// Close terminates the underlying container if one was started.
func (m *MongoContainer) Close(ctx context.Context) error {
	if m != nil && m.Container != nil {
		return m.Container.Terminate(ctx)
	}
	return nil
}

// StartPostgres spins up a PostgreSQL container for testing, or uses TEST_POSTGRES_DSN if set.
// Call Close() in TestMain cleanup.
func StartPostgres(ctx context.Context) (*PostgresContainer, error) {
	if dsn := os.Getenv("TEST_POSTGRES_DSN"); dsn != "" {
		db, err := stdsql.Open("pgx", dsn)
		if err != nil {
			return nil, fmt.Errorf("invalid TEST_POSTGRES_DSN: %w", err)
		}
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		err = db.PingContext(pingCtx)
		_ = db.Close()
		if err != nil {
			return nil, fmt.Errorf("TEST_POSTGRES_DSN unreachable: %w", err)
		}
		return &PostgresContainer{DSN: dsn}, nil
	}

	container, err := tcpostgres.Run(ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("testdb"),
		tcpostgres.WithUsername("testuser"),
		tcpostgres.WithPassword("testpass"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to start postgres container: %w", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("failed to get postgres DSN: %w", err)
	}

	return &PostgresContainer{
		Container: container,
		DSN:       dsn,
	}, nil
}

// StartRedis spins up a Redis container for testing, or uses TEST_REDIS_ADDR if set.
func StartRedis(ctx context.Context) (*RedisContainer, error) {
	if addr := os.Getenv("TEST_REDIS_ADDR"); addr != "" {
		client := redis.NewClient(&redis.Options{Addr: addr})
		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		err := client.Ping(pingCtx).Err()
		_ = client.Close()
		if err != nil {
			return nil, fmt.Errorf("TEST_REDIS_ADDR unreachable: %w", err)
		}
		return &RedisContainer{Addr: addr}, nil
	}

	container, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		return nil, fmt.Errorf("failed to start redis container: %w", err)
	}

	endpoint, err := container.Endpoint(ctx, "")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("failed to get redis endpoint: %w", err)
	}

	return &RedisContainer{
		Container: container,
		Addr:      endpoint,
	}, nil
}

// StartMongo spins up a MongoDB container for testing, or uses TEST_MONGO_URI if set.
// Call Close() in TestMain cleanup.
func StartMongo(ctx context.Context) (*MongoContainer, error) {
	dbName := os.Getenv("TEST_MONGO_DB")
	if dbName == "" {
		dbName = "relay_test"
	}

	if uri := os.Getenv("TEST_MONGO_URI"); uri != "" {
		client, err := mongo.NewClient(uri, dbName)
		if err != nil {
			return nil, fmt.Errorf("TEST_MONGO_URI unreachable: %w", err)
		}
		_ = client.Close(ctx)
		return &MongoContainer{URI: uri, DBName: dbName}, nil
	}

	req := testcontainers.ContainerRequest{
		Image:        "mongo:7",
		ExposedPorts: []string{"27017/tcp"},
		WaitingFor: wait.ForLog("Waiting for connections").
			WithStartupTimeout(45 * time.Second),
	}
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to start mongo container: %w", err)
	}

	endpoint, err := container.Endpoint(ctx, "")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, fmt.Errorf("failed to get mongo endpoint: %w", err)
	}

	return &MongoContainer{
		Container: container,
		URI:       "mongodb://" + endpoint,
		DBName:    dbName,
	}, nil
}

// NewEntClient creates a new Ent client connected to the test PostgreSQL instance.
// It runs auto-migration to create all tables.
func NewEntClient(t *testing.T, dsn string) *ent.Client {
	t.Helper()

	// pgx/stdlib registers as driver "pgx", but Ent needs dialect "postgres"
	// Use database/sql to open, then wrap with Ent's dialect driver
	db, err := stdsql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}

	drv := entsql.OpenDB(dialect.Postgres, db)
	client := ent.NewClient(ent.Driver(drv), ent.Log(t.Log))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := client.Schema.Create(ctx); err != nil {
		client.Close()
		t.Fatalf("failed to create schema: %v", err)
	}

	t.Cleanup(func() {
		client.Close()
	})

	return client
}

// NewRedisClient creates a new Redis client connected to the test Redis instance.
func NewRedisClient(t *testing.T, addr string) *redis.Client {
	t.Helper()

	client := redis.NewClient(&redis.Options{
		Addr: addr,
	})

	t.Cleanup(func() {
		client.FlushAll(context.Background())
		client.Close()
	})

	return client
}

// NewMongoClient creates a Mongo client connected to the test MongoDB instance
// and cleans the test database on test completion.
func NewMongoClient(t *testing.T, uri, dbName string) *mongo.Client {
	t.Helper()

	client, err := mongo.NewClient(uri, dbName)
	if err != nil {
		t.Fatalf("failed to connect to test mongo: %v", err)
	}

	t.Cleanup(func() {
		_ = CleanupMongoData(context.Background(), client)
		_ = client.Close(context.Background())
	})

	return client
}

// CleanupMongoData removes all documents from test collections without dropping indexes.
func CleanupMongoData(ctx context.Context, client *mongo.Client) error {
	if client == nil {
		return nil
	}
	_, err := client.Database().Collection("messages").DeleteMany(ctx, bson.D{})
	return err
}

// CleanupEntData truncates all tables for a clean test slate.
// Use between tests that share the same Ent client.
func CleanupEntData(ctx context.Context, client *ent.Client) error {
	// Delete child/edge tables first to respect foreign keys
	if _, err := client.FriendRequest.Delete().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.GroupJoinRequest.Delete().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.GroupMember.Delete().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.Group.Delete().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.DirectConversation.Delete().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.ConversationParticipant.Delete().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.Message.Delete().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.Conversation.Delete().Exec(ctx); err != nil {
		return err
	}
	if _, err := client.User.Delete().Exec(ctx); err != nil {
		return err
	}
	return nil
}
