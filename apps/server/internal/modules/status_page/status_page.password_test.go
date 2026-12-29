package status_page

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnlock_LastsThirtyDays(t *testing.T) {
	hash, err := hashPassword("open sesame")
	require.NoError(t, err)
	page := &Model{ID: "page-1", PasswordHash: hash, PasswordProtected: true}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	got, err := unlock(page, "open sesame", now)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC), got.ExpiresAt)
	assert.True(t, unlocked(page, got.Token, got.ExpiresAt.Add(-time.Second)))
	assert.False(t, unlocked(page, got.Token, got.ExpiresAt))
}
