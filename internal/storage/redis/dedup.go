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

// IsDuplicate checks if a message with the given clientMsgID has already been processed.
// Returns true if duplicate, false if this is the first occurrence.
// Also marks the clientMsgID as seen for future checks.
func (d *DedupChecker) IsDuplicate(ctx context.Context, clientMsgID string) (bool, error) {
	if d.client == nil {
		return false, nil
	}

	key := fmt.Sprintf("dedup:msg:%s", clientMsgID)
	set, err := d.client.SetNX(ctx, key, "1", dedupTTL).Result()
	if err != nil {
		return false, err
	}

	// SetNX returns true if key was set (not a duplicate), false if key already existed (duplicate)
	return !set, nil
}
