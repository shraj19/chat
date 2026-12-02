package message

import (
	"context"
	"errors"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"chat-v2/internal/domain"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/message"
	"chat-v2/internal/metrics"
)

const (
	defaultPageLimit = 30
	maxPageLimit     = 100
)

var (
	ErrInvalidMessageTarget = errors.New("message must set exactly one of dm_id or group_id")
	ErrInvalidCursor        = errors.New("invalid message cursor")
)

// PostgresRepository implements domain.MessageRepository and transactional
// idempotent message persistence using PostgreSQL.
type PostgresRepository struct {
	client *ent.Client
}

// NewPostgresRepository creates a new PostgreSQL message repository.
func NewPostgresRepository(client *ent.Client) *PostgresRepository {
	return &PostgresRepository{client: client}
}

// Verify interface compliance at compile time.
var _ domain.MessageRepository = (*PostgresRepository)(nil)

// Create inserts a new message into PostgreSQL.
func (r *PostgresRepository) Create(ctx context.Context, msg *domain.Message) error {
	if msg == nil || msg.SenderID == uuid.Nil || strings.TrimSpace(msg.Content) == "" {
		return ErrInvalidMessage
	}
	hasDM := msg.DMID != nil && *msg.DMID != uuid.Nil
	hasGroup := msg.GroupID != nil && *msg.GroupID != uuid.Nil
	if hasDM == hasGroup {
		return ErrInvalidMessageTarget
	}

	builder := r.client.Message.Create().
		SetSenderID(msg.SenderID).
		SetContent(msg.Content)
	if hasDM {
		builder.SetDmID(*msg.DMID)
	} else {
		builder.SetGroupID(*msg.GroupID)
	}

	start := time.Now()
	m, err := builder.Save(ctx)
	metrics.ObserveDBQuery("postgres_create_message", start, err)
	if err != nil {
		return err
	}

	msg.ID = m.ID.String()
	msg.CreatedAt = m.CreatedAt.UTC()
	return nil
}

// CreateIdempotentWithMetadata atomically inserts a message (with optional
// client_msg_id idempotency) and updates the parent DM or Group's
// last_message_* metadata inside a single PostgreSQL transaction.
//
// Returns (msg, true, nil) when a new message was created, or (existing, false, nil)
// when (sender_id, client_msg_id) already existed.
func (r *PostgresRepository) CreateIdempotentWithMetadata(
	ctx context.Context,
	senderID, targetID uuid.UUID,
	targetType domain.ConversationType,
	content, clientMsgID, requestHash string,
) (*domain.Message, bool, error) {
	if senderID == uuid.Nil || targetID == uuid.Nil || strings.TrimSpace(content) == "" {
		return nil, false, ErrInvalidMessage
	}
	if !targetType.IsValid() {
		return nil, false, ErrInvalidTarget
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, false, err
	}

	builder := tx.Message.Create().
		SetSenderID(senderID).
		SetContent(content)
	if targetType == domain.ConversationTypeDM {
		builder.SetDmID(targetID)
	} else {
		builder.SetGroupID(targetID)
	}
	if clientMsgID != "" {
		builder.SetClientMsgID(clientMsgID)
		builder.SetRequestHash(requestHash)
	}

	start := time.Now()
	m, err := builder.Save(ctx)
	metrics.ObserveDBQuery("postgres_create_message_tx", start, err)
	if err != nil {
		_ = tx.Rollback()
		if clientMsgID != "" && ent.IsConstraintError(err) {
			existing, qerr := r.GetByClientMsgID(ctx, senderID, clientMsgID)
			if qerr != nil {
				return nil, false, qerr
			}
			return existing, false, nil
		}
		return nil, false, err
	}

	switch targetType {
	case domain.ConversationTypeDM:
		err = tx.DirectConversation.
			UpdateOneID(targetID).
			SetLastMessageContent(content).
			SetLastMessageAt(m.CreatedAt).
			SetLastMessageSenderID(senderID).
			Exec(ctx)
	case domain.ConversationTypeGroup:
		err = tx.Group.
			UpdateOneID(targetID).
			SetLastMessageContent(content).
			SetLastMessageAt(m.CreatedAt).
			SetLastMessageSenderID(senderID).
			Exec(ctx)
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, false, err
	}

	if err := tx.Commit(); err != nil {
		return nil, false, err
	}

	return toDomainMessage(m), true, nil
}

// GetByClientMsgID retrieves the original message by (sender_id, client_msg_id).
func (r *PostgresRepository) GetByClientMsgID(
	ctx context.Context,
	senderID uuid.UUID,
	clientMsgID string,
) (*domain.Message, error) {
	m, err := r.client.Message.Query().
		Where(
			message.SenderIDEQ(senderID),
			message.ClientMsgIDEQ(clientMsgID),
		).
		Only(ctx)
	if err != nil {
		return nil, err
	}
	return toDomainMessage(m), nil
}

// FindByDMID returns a cursor-paginated page of messages (oldest-first) for a direct conversation.
func (r *PostgresRepository) FindByDMID(ctx context.Context, dmID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	return r.findByTarget(ctx, true, dmID, before, limit)
}

// FindByGroupID returns a cursor-paginated page of messages (oldest-first) for a group conversation.
func (r *PostgresRepository) FindByGroupID(ctx context.Context, groupID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	return r.findByTarget(ctx, false, groupID, before, limit)
}

func (r *PostgresRepository) findByTarget(
	ctx context.Context,
	isDM bool,
	targetID uuid.UUID,
	before *domain.MessageCursor,
	limit int,
) (*domain.MessagePage, error) {
	if targetID == uuid.Nil {
		return nil, ErrInvalidMessageTarget
	}
	if limit <= 0 || limit > maxPageLimit {
		limit = defaultPageLimit
	}

	var (
		beforeID uuid.UUID
		err      error
	)
	if before != nil {
		beforeID, err = uuid.Parse(before.ID)
		if err != nil || beforeID == uuid.Nil || before.CreatedAt.IsZero() {
			return nil, ErrInvalidCursor
		}
	}

	q := r.client.Message.Query()
	if isDM {
		q = q.Where(message.DmIDEQ(targetID))
	} else {
		q = q.Where(message.GroupIDEQ(targetID))
	}

	if before != nil {
		q = q.Where(
			message.Or(
				message.CreatedAtLT(before.CreatedAt),
				message.And(
					message.CreatedAtEQ(before.CreatedAt),
					message.IDLT(beforeID),
				),
			),
		)
	}

	start := time.Now()
	rows, err := q.
		Order(
			message.ByCreatedAt(sql.OrderDesc()),
			message.ByID(sql.OrderDesc()),
		).
		Limit(limit + 1).
		All(ctx)
	metrics.ObserveDBQuery("postgres_list_messages", start, err)
	if err != nil {
		return nil, err
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	// Reverse newest-first query slice into oldest-first chat display order.
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}

	msgs := toDomainMessages(rows)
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
func (r *PostgresRepository) GetLatestByDMID(ctx context.Context, dmID uuid.UUID) (*domain.Message, error) {
	return r.getLatestByTarget(ctx, true, dmID)
}

// GetLatestByGroupID returns the most recent message for a group, or (nil, nil) if none exists.
func (r *PostgresRepository) GetLatestByGroupID(ctx context.Context, groupID uuid.UUID) (*domain.Message, error) {
	return r.getLatestByTarget(ctx, false, groupID)
}

func (r *PostgresRepository) getLatestByTarget(ctx context.Context, isDM bool, targetID uuid.UUID) (*domain.Message, error) {
	if targetID == uuid.Nil {
		return nil, ErrInvalidMessageTarget
	}

	q := r.client.Message.Query()
	if isDM {
		q = q.Where(message.DmIDEQ(targetID))
	} else {
		q = q.Where(message.GroupIDEQ(targetID))
	}

	start := time.Now()
	m, err := q.
		Order(
			message.ByCreatedAt(sql.OrderDesc()),
			message.ByID(sql.OrderDesc()),
		).
		First(ctx)
	metrics.ObserveDBQuery("postgres_latest_message", start, err)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	return toDomainMessage(m), nil
}

func toDomainMessage(m *ent.Message) *domain.Message {
	msg := &domain.Message{
		ID:        m.ID.String(),
		DMID:      m.DmID,
		GroupID:   m.GroupID,
		SenderID:  m.SenderID,
		Content:   m.Content,
		CreatedAt: m.CreatedAt.UTC(),
	}
	if m.RequestHash != nil {
		msg.RequestHash = *m.RequestHash
	}
	return msg
}

func toDomainMessages(rows []*ent.Message) []*domain.Message {
	result := make([]*domain.Message, len(rows))
	for i, m := range rows {
		result[i] = toDomainMessage(m)
	}
	return result
}
