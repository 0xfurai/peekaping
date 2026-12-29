//go:build !slim

package executor

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// The full build has an executor for every monitor type. The server is always built this way:
// only the probe has a slim build (see types_slim_test.go).
func TestExecutorRegistry_Types(t *testing.T) {
	registry := NewExecutorRegistry(zap.NewNop().Sugar())

	assert.Equal(t, []string{
		"browser", "dns", "docker", "grpc-keyword", "http", "http-json-query", "http-keyword", "kafka-producer", "manual", "mongodb", "mqtt",
		"mysql", "ping", "postgres", "push", "rabbitmq", "redis", "smtp", "snmp", "sqlserver", "tcp", "websocket",
	}, registry.Types())
}

// KnownTypes is what DISABLED_MONITOR_TYPES is checked against, so it is the registry's types
func TestKnownTypes_AreTheRegistrysTypes(t *testing.T) {
	assert.Equal(t, NewExecutorRegistry(zap.NewNop().Sugar()).Types(), KnownTypes())
	assert.Contains(t, KnownTypes(), "docker")
	assert.Contains(t, KnownTypes(), "push")
}
