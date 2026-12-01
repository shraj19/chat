package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const dedupTTL = 5 * time.Minute

// DedupChecker provides message deduplication using Redis.
type DedupChecker struct {
	client *goredis.Client
}

// NewDedupChecker creates a new DedupChecker.
func NewDedupChecker(client *goredis.Client) *DedupChecker {
	return &DedupChecker{client: client}
}

// IsDuplicate checks if a message with the given userID and clientMsgID has already been processed.
// Returns true if duplicate, false if this is the first occurrence.
// Also marks the clientMsgID as seen for future checks.
// The key is scoped to userID so that different users can send the same clientMsgID independently.
func (d *DedupChecker) IsDuplicate(ctx context.Context, userID, clientMsgID string) (bool, error) {
	if d.client == nil {
		return false, nil
	}

	key := fmt.Sprintf("dedup:msg:%s:%s", userID, clientMsgID)
	set, err := d.client.SetNX(ctx, key, "1", dedupTTL).Result()
	if err != nil {
		return false, err
	}

	// SetNX returns true if key was set (not a duplicate), false if key already existed (duplicate)
	return !set, nil
}
