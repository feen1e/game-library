package tasks

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportStatus_RoundTrip(t *testing.T) {
	mr := miniredis.RunT(t)
	rc := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rc.Close() })
	ctx := context.Background()

	status, err := GetImportStatus(ctx, rc, SourceLibrary, "user-1")
	require.NoError(t, err)
	assert.Nil(t, status)

	err = SetImportStatus(ctx, rc, SourceLibrary, "user-1", ImportStatus{
		State:    StateCompleted,
		Imported: 12,
		Skipped:  3,
	})
	require.NoError(t, err)

	status, err = GetImportStatus(ctx, rc, SourceLibrary, "user-1")
	require.NoError(t, err)
	require.NotNil(t, status)
	assert.Equal(t, StateCompleted, status.State)
	assert.Equal(t, 12, status.Imported)
	assert.Equal(t, 3, status.Skipped)
	assert.False(t, status.UpdatedAt.IsZero())
	assert.True(t, mr.TTL(ImportStatusKey(SourceLibrary, "user-1")) > 0)

	// new status replaces all fields of the previous one
	err = SetImportStatus(ctx, rc, SourceLibrary, "user-1", ImportStatus{State: StateFailed, Reason: ReasonPrivateProfile})
	require.NoError(t, err)
	status, err = GetImportStatus(ctx, rc, SourceLibrary, "user-1")
	require.NoError(t, err)
	assert.Equal(t, ReasonPrivateProfile, status.Reason)
	assert.Equal(t, 0, status.Imported)

	require.NoError(t, DeleteImportStatuses(ctx, rc, "user-1"))
	status, err = GetImportStatus(ctx, rc, SourceLibrary, "user-1")
	require.NoError(t, err)
	assert.Nil(t, status)
}

func TestImportStatus_IsInProgress(t *testing.T) {
	var nilStatus *ImportStatus
	assert.False(t, nilStatus.IsInProgress(time.Minute))

	assert.True(t, (&ImportStatus{State: StateRunning, UpdatedAt: time.Now()}).IsInProgress(time.Minute))
	assert.False(t, (&ImportStatus{State: StateRunning, UpdatedAt: time.Now().Add(-time.Hour)}).IsInProgress(time.Minute))
	assert.False(t, (&ImportStatus{State: StateCompleted, UpdatedAt: time.Now()}).IsInProgress(time.Minute))
}

func TestImportStatus_NilClient(t *testing.T) {
	ctx := context.Background()
	assert.NoError(t, SetImportStatus(ctx, nil, SourceLibrary, "u", ImportStatus{State: StateQueued}))
	status, err := GetImportStatus(ctx, nil, SourceLibrary, "u")
	assert.NoError(t, err)
	assert.Nil(t, status)
}
