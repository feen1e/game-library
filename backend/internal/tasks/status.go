package tasks

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Import sources
const (
	SourceLibrary  = "library"
	SourceWishlist = "wishlist"
)

// Import states
const (
	StateQueued    = "queued"
	StateRunning   = "running"
	StateCompleted = "completed"
	StateFailed    = "failed"
)

// Reasons attached to the import status
const (
	ReasonPrivateProfile   = "private_profile"   // game details on the Steam profile are not public
	ReasonEmptyOrPrivate   = "empty_or_private"  // wishlist is empty or not public
	ReasonSteamUnavailable = "steam_unavailable" // all retries failed while talking to external APIs
	ReasonInternalError    = "internal_error"
)

const importStatusTTL = 24 * time.Hour

// ImportStatus describes the state and result of the last Steam import of a given source
type ImportStatus struct {
	State     string    `json:"state"`
	Reason    string    `json:"reason,omitempty"`
	Imported  int       `json:"imported"`
	Skipped   int       `json:"skipped"`
	UpdatedAt time.Time `json:"updated_at"`
}

// IsInProgress reports whether the import is still queued or running and was updated recently
func (s *ImportStatus) IsInProgress(maxAge time.Duration) bool {
	if s == nil {
		return false
	}
	active := s.State == StateQueued || s.State == StateRunning
	return active && time.Since(s.UpdatedAt) < maxAge
}

func ImportStatusKey(source, userID string) string {
	return fmt.Sprintf("import:steam:%s:%s", source, userID)
}

// SetImportStatus overwrites the import status
func SetImportStatus(ctx context.Context, rc *redis.Client, source, userID string, status ImportStatus) error {
	if rc == nil {
		return nil
	}

	status.UpdatedAt = time.Now().UTC()
	key := ImportStatusKey(source, userID)

	pipe := rc.TxPipeline()
	pipe.Del(ctx, key)
	pipe.HSet(ctx, key,
		"state", status.State,
		"reason", status.Reason,
		"imported", status.Imported,
		"skipped", status.Skipped,
		"updated_at", status.UpdatedAt.Format(time.RFC3339),
	)
	pipe.Expire(ctx, key, importStatusTTL)
	_, err := pipe.Exec(ctx)
	return err
}

// GetImportStatus returns the import status or nil when no import was run in the last 24 hours
func GetImportStatus(ctx context.Context, rc *redis.Client, source, userID string) (*ImportStatus, error) {
	if rc == nil {
		return nil, nil
	}

	values, err := rc.HGetAll(ctx, ImportStatusKey(source, userID)).Result()
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, nil
	}

	status := &ImportStatus{
		State:  values["state"],
		Reason: values["reason"],
	}
	status.Imported, _ = strconv.Atoi(values["imported"])
	status.Skipped, _ = strconv.Atoi(values["skipped"])
	status.UpdatedAt, _ = time.Parse(time.RFC3339, values["updated_at"])

	return status, nil
}

// DeleteImportStatuses removes the status keys of all import sources
func DeleteImportStatuses(ctx context.Context, rc *redis.Client, userID string) error {
	if rc == nil {
		return nil
	}
	return rc.Del(ctx, ImportStatusKey(SourceLibrary, userID), ImportStatusKey(SourceWishlist, userID)).Err()
}
