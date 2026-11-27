package message

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	mongodrv "go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"chat-v2/internal/domain"
	"chat-v2/internal/metrics"
	"chat-v2/internal/storage/mongo"
)

const (
	defaultPageLimit = 30
	maxPageLimit     = 100
)

var (
	ErrInvalidMessageTarget = errors.New("message must set exactly one of dm_id or group_id")
	ErrInvalidMongoCursor   = errors.New("invalid mongo message cursor")
)

// MongoRepository handles message persistence in MongoDB.
// Implements domain.MessageRepository.
type MongoRepository struct {
	client *mongo.Client
}

// NewMongoRepository creates a new MongoDB message repository.
func NewMongoRepository(client *mongo.Client) *MongoRepository {
	return &MongoRepository{client: client}
}

// Verify interface compliance at compile time.
var _ domain.MessageRepository = (*MongoRepository)(nil)

// EnsureIndexes creates the compound indexes required for cursor-paginated DM and group message queries.
func (r *MongoRepository) EnsureIndexes(ctx context.Context) error {
	coll := r.client.Collection(&MongoMessage{})
	indexes := []mongodrv.IndexModel{
		{
			Keys: bson.D{
				{Key: "dm_id", Value: 1},
				{Key: "created_at", Value: -1},
				{Key: "_id", Value: -1},
			},
			Options: options.Index().
				SetName("idx_messages_dm_created_id").
				SetPartialFilterExpression(bson.M{"dm_id": bson.M{"$exists": true}}),
		},
		{
			Keys: bson.D{
				{Key: "group_id", Value: 1},
				{Key: "created_at", Value: -1},
				{Key: "_id", Value: -1},
			},
			Options: options.Index().
				SetName("idx_messages_group_created_id").
				SetPartialFilterExpression(bson.M{"group_id": bson.M{"$exists": true}}),
		},
	}
	_, err := coll.Indexes().CreateMany(ctx, indexes)
	return err
}

// Create inserts a new message into MongoDB.
// Only SenderID is persisted; SenderUsername is intentionally omitted and hydrated at read/delivery time.
func (r *MongoRepository) Create(ctx context.Context, msg *domain.Message) error {
	if msg == nil || msg.SenderID == uuid.Nil || strings.TrimSpace(msg.Content) == "" {
		return ErrInvalidMessage
	}
	hasDM := msg.DMID != nil && *msg.DMID != uuid.Nil
	hasGroup := msg.GroupID != nil && *msg.GroupID != uuid.Nil
	if hasDM == hasGroup {
		return ErrInvalidMessageTarget
	}

	coll := r.client.Collection(&MongoMessage{})
	mongoMsg := &MongoMessage{
		DMID:     msg.DMID,
		GroupID:  msg.GroupID,
		SenderID: msg.SenderID,
		Content:  msg.Content,
	}

	start := time.Now()
	err := coll.CreateWithCtx(ctx, mongoMsg)
	metrics.ObserveDBQuery("mongo_create_message", start, err)
	if err != nil {
		return err
	}

	msg.ID = mongoMsg.ID.Hex()
	// MongoDB DateTime stores millisecond precision; truncate in-memory timestamp to match
	// so cursor equality comparisons on created_at stay exact.
	msg.CreatedAt = mongoMsg.CreatedAt.UTC().Truncate(time.Millisecond)
	return nil
}

// FindByDMID returns a cursor-paginated page of messages (oldest-first) for a direct conversation.
func (r *MongoRepository) FindByDMID(ctx context.Context, dmID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	return r.findByTarget(ctx, "dm_id", dmID, before, limit)
}

// FindByGroupID returns a cursor-paginated page of messages (oldest-first) for a group conversation.
func (r *MongoRepository) FindByGroupID(ctx context.Context, groupID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	return r.findByTarget(ctx, "group_id", groupID, before, limit)
}

func (r *MongoRepository) findByTarget(ctx context.Context, targetField string, targetID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	if targetID == uuid.Nil {
		return nil, ErrInvalidMessageTarget
	}
	if limit <= 0 || limit > maxPageLimit {
		limit = defaultPageLimit
	}

	filter := bson.M{targetField: targetID}
	if before != nil {
		beforeID, err := bson.ObjectIDFromHex(before.ID)
		if err != nil || before.CreatedAt.IsZero() {
			return nil, ErrInvalidMongoCursor
		}
		cursorTime := before.CreatedAt.UTC().Truncate(time.Millisecond)
		filter["$or"] = bson.A{
			bson.M{"created_at": bson.M{"$lt": cursorTime}},
			bson.M{
				"created_at": cursorTime,
				"_id":        bson.M{"$lt": beforeID},
			},
		}
	}

	coll := r.client.Collection(&MongoMessage{})
	var mongoMsgs []*MongoMessage

	opts := options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(int64(limit + 1))

	start := time.Now()
	err := coll.SimpleFindWithCtx(ctx, &mongoMsgs, filter, opts)
	metrics.ObserveDBQuery("mongo_list_messages", start, err)
	if err != nil {
		return nil, err
	}

	hasMore := len(mongoMsgs) > limit
	if hasMore {
		mongoMsgs = mongoMsgs[:limit]
	}

	// Reverse newest-first query slice into oldest-first chat display order.
	for i, j := 0, len(mongoMsgs)-1; i < j; i, j = i+1, j-1 {
		mongoMsgs[i], mongoMsgs[j] = mongoMsgs[j], mongoMsgs[i]
	}

	msgs := toDomainMessages(mongoMsgs)
	var nextCursor string
	if hasMore && len(msgs) > 0 {
		oldest := msgs[0]
		nextCursor = domain.EncodeMessageCursor(domain.MessageCursor{
			CreatedAt: oldest.CreatedAt,
			ID:        oldest.ID,
		})
	}

	return &domain.MessagePage{
		Messages:   msgs,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// GetLatestByDMID returns the most recent message for a DM, or (nil, nil) if none exists.
func (r *MongoRepository) GetLatestByDMID(ctx context.Context, dmID uuid.UUID) (*domain.Message, error) {
	return r.getLatestByTarget(ctx, "dm_id", dmID)
}

// GetLatestByGroupID returns the most recent message for a group, or (nil, nil) if none exists.
func (r *MongoRepository) GetLatestByGroupID(ctx context.Context, groupID uuid.UUID) (*domain.Message, error) {
	return r.getLatestByTarget(ctx, "group_id", groupID)
}

func (r *MongoRepository) getLatestByTarget(ctx context.Context, targetField string, targetID uuid.UUID) (*domain.Message, error) {
	if targetID == uuid.Nil {
		return nil, ErrInvalidMessageTarget
	}

	coll := r.client.Collection(&MongoMessage{})
	var mongoMsg MongoMessage

	filter := bson.M{targetField: targetID}
	opts := options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}})

	start := time.Now()
	err := coll.FirstWithCtx(ctx, filter, &mongoMsg, opts)
	metrics.ObserveDBQuery("mongo_latest_message", start, err)
	if err != nil {
		if errors.Is(err, mongodrv.ErrNoDocuments) {
			return nil, nil
		}
		return nil, err
	}

	return toDomainMessage(&mongoMsg), nil
}

// toDomainMessage converts a MongoDB message document to a domain message.
func toDomainMessage(m *MongoMessage) *domain.Message {
	var createdAt time.Time
	if !m.CreatedAt.IsZero() {
		createdAt = m.CreatedAt.UTC().Truncate(time.Millisecond)
	}

	return &domain.Message{
		ID:        m.ID.Hex(),
		DMID:      m.DMID,
		GroupID:   m.GroupID,
		SenderID:  m.SenderID,
		Content:   m.Content,
		CreatedAt: createdAt,
	}
}

// toDomainMessages converts a slice of MongoDB messages to domain messages.
func toDomainMessages(msgs []*MongoMessage) []*domain.Message {
	result := make([]*domain.Message, len(msgs))
	for i, m := range msgs {
		result[i] = toDomainMessage(m)
	}
	return result
}
