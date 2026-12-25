package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadAndValidate_KumaImportMaxMB(t *testing.T) {
	for value, want := range map[string]int{"": 1024, "50": 50} {
		t.Setenv("DB_TYPE", "sqlite")
		t.Setenv("DB_NAME", "peekaping.db")
		t.Setenv("KUMA_IMPORT_MAX_MB", value)
		cfg, err := LoadAndValidate(t.TempDir())
		require.NoError(t, err)
		assert.Equal(t, want, cfg.ToInternalConfig().KumaImportMaxMB)
	}
	t.Setenv("KUMA_IMPORT_MAX_MB", "-1")
	_, err := LoadAndValidate(t.TempDir())
	assert.Error(t, err)
}
