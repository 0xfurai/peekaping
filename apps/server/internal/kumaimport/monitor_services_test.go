package kumaimport

import (
	"strings"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"

	"github.com/stretchr/testify/assert"
)

// typed is the plain monitor of the type with more on top
func typed(t *testing.T, kumaType string, more kumaimporttest.Row) kumaimporttest.Row {
	t.Helper()
	for _, plain := range plainMonitors {
		if plain.kuma != kumaType {
			continue
		}
		r := kumaRow(kumaType, plain.row)
		for column, value := range more {
			r[column] = value
		}
		return r
	}
	t.Fatalf("no plain monitor of %s", kumaType)
	return nil
}

// settingCase is a plain monitor with other settings: the keys of its config that they set, and the
// notes
type settingCase struct {
	name  string
	row   kumaimporttest.Row
	want  map[string]any
	notes []string
}

func runSettingCases(t *testing.T, kumaType string, cases []settingCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config, notes := configOf(t, typed(t, kumaType, tc.row))

			keys := []string{}
			for key := range tc.want {
				keys = append(keys, key)
			}
			assert.Equal(t, tc.want, picked(config, keys...))
			assert.ElementsMatch(t, tc.notes, notes)
		})
	}
}

// invalidCase is a plain monitor that can't come over, and a word its reason holds
type invalidCase struct {
	name, reason string
	row          kumaimporttest.Row
}

// runInvalidCases also holds that no secret gets into the reason
func runInvalidCases(t *testing.T, kumaType string, cases []invalidCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			note := leftOut(t, typed(t, kumaType, tc.row))

			assert.Equal(t, NoteSkippedInvalid, note.Kind)
			assert.Contains(t, note.Reason, tc.reason)
			assert.NotContains(t, note.Reason, "hunter2")
		})
	}
}

func TestMonitor_TCP(t *testing.T) {
	runSettingCases(t, "port", []settingCase{
		{"an expected TLS alert", kumaimporttest.Row{"expected_tls_alert": "certificate_required"},
			map[string]any{"port": 5432.0}, []string{droppedNote("expected_tls_alert", "certificate_required")}},
		{"no alert expected", kumaimporttest.Row{"expected_tls_alert": "none"}, map[string]any{"port": 5432.0}, []string{}},
		{"certificate check over STARTTLS", kumaimporttest.Row{"smtp_security": "starttls", "expiry_notification": 1},
			map[string]any{"port": 5432.0}, []string{droppedNote("smtp_security", "starttls")}},
		{"STARTTLS without the certificate check", kumaimporttest.Row{"smtp_security": "starttls"}, map[string]any{"port": 5432.0}, []string{}},
	})
}

func TestMonitor_Ping(t *testing.T) {
	runSettingCases(t, "ping", []settingCase{
		{"packet size", kumaimporttest.Row{"packet_size": 1000}, map[string]any{"packet_size": 1000.0}, []string{}},
		{"packet size too large", kumaimporttest.Row{"packet_size": 100000}, map[string]any{"packet_size": 65507.0},
			[]string{changedNote("packet_size", "100000", "65507")}},
		{"Kuma's own ping settings", kumaimporttest.Row{"ping_count": 3, "ping_numeric": 0, "ping_per_request_timeout": 5},
			map[string]any{"packet_size": 56.0},
			[]string{droppedNote("ping_count", "3"), droppedNote("ping_numeric", "false"), droppedNote("ping_per_request_timeout", "5")}},
	})
}

func TestMonitor_DNS(t *testing.T) {
	runSettingCases(t, "dns", []settingCase{
		{"record type and port", kumaimporttest.Row{"dns_resolve_type": "MX", "port": 5353, "dns_resolve_server": "9.9.9.9"},
			map[string]any{"resolve_type": "MX", "port": 5353.0, "resolver_server": "9.9.9.9"}, []string{}},
		{"several resolvers", kumaimporttest.Row{"dns_resolve_server": "dns.example.com, 2606:4700:4700::1111,1.1.1.1"},
			map[string]any{"resolver_server": "2606:4700:4700::1111"},
			[]string{changedNote("dns_resolve_server", "dns.example.com, 2606:4700:4700::1111,1.1.1.1", "2606:4700:4700::1111")}},
		{"conditions", kumaimporttest.Row{"conditions": `[{"type":"expression","variable":"record","operator":"equals","value":"a"}]`},
			map[string]any{"host": "example.com"}, []string{droppedNote("conditions", "")}},
	})
	runInvalidCases(t, "dns", []invalidCase{
		{"a resolver by name", "ResolverServer", kumaimporttest.Row{"dns_resolve_server": "dns.example.com"}},
	})
}

func TestMonitor_Push(t *testing.T) {
	m, notes := came(t, typed(t, "push", kumaimporttest.Row{"push_token": nil}))
	assert.Empty(t, m.PushToken)
	assert.JSONEq(t, `{}`, string(m.Config))
	assert.Equal(t, []string{NotePushURL + "  >"}, said(notes))

	m, notes = came(t, typed(t, "push", kumaimporttest.Row{"push_token": strings.Repeat("a", 300)}))
	assert.Empty(t, m.PushToken)
	assert.ElementsMatch(t, []string{NotePushURL + "  >", droppedNote("push_token", "")}, said(notes))
}

func TestMonitor_Docker(t *testing.T) {
	for _, tc := range []struct {
		dockerType, daemon, config string
		notes                      []string
	}{
		{"socket", "unix:///var/run/docker.sock",
			`{"container_id":"web","connection_type":"socket","docker_daemon":"/var/run/docker.sock","tls_enabled":false}`, []string{}},
		{"tcp", "http://docker.example.com:2375",
			`{"container_id":"web","connection_type":"tcp","docker_daemon":"tcp://docker.example.com:2375","tls_enabled":false}`, []string{}},
		{"tcp", "docker.example.com:2375",
			`{"container_id":"web","connection_type":"tcp","docker_daemon":"tcp://docker.example.com:2375","tls_enabled":false}`, []string{}},
		{"tcp", "https://docker.example.com:2376",
			`{"container_id":"web","connection_type":"tcp","docker_daemon":"tcp://docker.example.com:2376","tls_enabled":true,"tls_verify":true}`,
			[]string{droppedNote("docker_tls", "")}},
	} {
		db := kumaimporttest.New(t, "2.5.3")
		host := db.Insert("docker_host", kumaimporttest.Row{"user_id": 1, "docker_type": tc.dockerType, "docker_daemon": tc.daemon})

		m, notes := importRow(t, db, typed(t, "docker", kumaimporttest.Row{"docker_host": host}))

		if assert.NotNil(t, m, tc.daemon) {
			assert.JSONEq(t, tc.config, string(m.Config), tc.daemon)
		}
		assert.Equal(t, tc.notes, said(notes), tc.daemon)
	}
	runInvalidCases(t, "docker", []invalidCase{{"a host that is gone", "DockerDaemon", kumaimporttest.Row{"docker_host": 99}}})
}

func TestMonitor_GRPC(t *testing.T) {
	runSettingCases(t, "grpc-keyword", []settingCase{
		{"TLS, inverted keyword, a service with no package", kumaimporttest.Row{"grpc_enable_tls": 1, "invert_keyword": 1,
			"grpc_service_name": "Health", "grpc_protobuf": "service Health {}"},
			map[string]any{"grpcEnableTls": true, "invertKeyword": true, "grpcServiceName": "Health"}, []string{}},
	})
}

func TestMonitor_SNMP(t *testing.T) {
	runSettingCases(t, "snmp", []settingCase{
		{"version 1, no community, no port", kumaimporttest.Row{"snmp_version": "1", "radius_password": nil, "port": nil},
			map[string]any{"snmp_version": "v1", "community": "public", "port": 161.0}, []string{}},
		{"greater or equal", kumaimporttest.Row{"json_path_operator": ">="}, map[string]any{"json_path_operator": "ge"}, []string{}},
		{"not equal, no path", kumaimporttest.Row{"json_path_operator": "!=", "json_path": ""},
			map[string]any{"json_path_operator": "ne", "json_path": "$"}, []string{}},
	})
	runInvalidCases(t, "snmp", []invalidCase{
		{"version 3", "snmp_version", kumaimporttest.Row{"snmp_version": "3"}},
		{"a path into the value", "json_path", kumaimporttest.Row{"json_path": "$.a"}},
		{"contains", "json_path_operator", kumaimporttest.Row{"json_path_operator": "contains"}},
	})
}

func TestMonitor_SMTP(t *testing.T) {
	runSettingCases(t, "smtp", []settingCase{
		{"implicit TLS", kumaimporttest.Row{"smtp_security": "secure", "port": 465},
			map[string]any{"use_direct_tls": true, "use_tls": false, "port": 465.0}, []string{}},
		{"STARTTLS", kumaimporttest.Row{"smtp_security": "starttls"}, map[string]any{"use_direct_tls": false, "use_tls": true}, []string{}},
		{"no STARTTLS, no port", kumaimporttest.Row{"smtp_security": "nostarttls", "port": nil},
			map[string]any{"use_direct_tls": false, "use_tls": false, "port": 25.0}, []string{}},
	})
}

func TestMonitor_MQTT(t *testing.T) {
	runSettingCases(t, "mqtt", []settingCase{
		{"json query", kumaimporttest.Row{"mqtt_check_type": "json-query", "json_path": "a.b", "expected_value": "on",
			"mqtt_username": "u", "mqtt_password": "p"},
			map[string]any{"check_type": "json-query", "json_path": "a.b", "expected_value": "on", "success_keyword": "",
				"username": "u", "password": "p"}, []string{}},
		{"any message", kumaimporttest.Row{"mqtt_success_message": ""}, map[string]any{"check_type": "none"}, []string{}},
		{"a blank message", kumaimporttest.Row{"mqtt_success_message": " "}, map[string]any{"check_type": "none"},
			[]string{changedNote("mqtt_success_message", " ", "")}},
		{"conditions take the place of the keyword", kumaimporttest.Row{"conditions": `[{"type":"expression"}]`},
			map[string]any{"check_type": "none", "success_keyword": ""}, []string{droppedNote("conditions", "")}},
		{"TLS, no port", kumaimporttest.Row{"hostname": "mqtts://broker.example.com", "port": nil},
			map[string]any{"hostname": "mqtts://broker.example.com", "port": 8883.0}, []string{}},
	})
	runInvalidCases(t, "mqtt", []invalidCase{
		{"WebSocket", "WebSocket", kumaimporttest.Row{"hostname": "wss://broker.example.com"}},
		{"a wildcard", "mqtt_topic", kumaimporttest.Row{"mqtt_topic": "home/+/status"}},
		{"every topic below", "mqtt_topic", kumaimporttest.Row{"mqtt_topic": "home/#"}},
	})
}

func TestMonitor_RabbitMQ(t *testing.T) {
	runInvalidCases(t, "rabbitmq", []invalidCase{
		{"a node that is no URL", "rabbitmq_nodes", kumaimporttest.Row{"rabbitmq_nodes": `["http://u:hunter2@[::1"]`}},
		{"nodes that are no list", "rabbitmq_nodes", kumaimporttest.Row{"rabbitmq_nodes": `hunter2`}},
	})
}

func TestMonitor_Kafka(t *testing.T) {
	runSettingCases(t, "kafka-producer", []settingCase{
		{"SASL, TLS, automatic topics", kumaimporttest.Row{"kafka_producer_ssl": 1, "kafka_producer_allow_auto_topic_creation": 1,
			"kafka_producer_sasl_options": `{"mechanism":"scram-sha-256","username":"u","password":"p"}`},
			map[string]any{"ssl": true, "allow_auto_topic_creation": true,
				"sasl_options": map[string]any{"mechanism": "SCRAM-SHA-256", "username": "u", "password": "p"}}, []string{}},
		{"an identity to act as", kumaimporttest.Row{
			"kafka_producer_sasl_options": `{"mechanism":"plain","username":"u","password":"p","authorizationIdentity":"other"}`},
			map[string]any{"sasl_options": map[string]any{"mechanism": "PLAIN", "username": "u", "password": "p"}},
			[]string{droppedNote("kafka_producer_sasl_options.authorizationIdentity", "")}},
		{"a connection timeout of its own", kumaimporttest.Row{"timeout": 5}, map[string]any{"topic": "health"},
			[]string{droppedNote("timeout", "5")}},
	})
	runInvalidCases(t, "kafka-producer", []invalidCase{
		{"AWS sign in", "aws", kumaimporttest.Row{"kafka_producer_sasl_options": `{"mechanism":"aws","secretAccessKey":"hunter2"}`}},
	})
}
