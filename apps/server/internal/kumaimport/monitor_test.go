package kumaimport

import (
	"slices"
	"strconv"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/monitor"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// kumaRow is the row Kuma's form writes for a new monitor of the type, with what more holds on top
func kumaRow(kumaType string, more kumaimporttest.Row) kumaimporttest.Row {
	timeouts := map[string]int{"ping": 10, "snmp": 5, "kafka-producer": 1}
	timeout, own := timeouts[kumaType]
	if !own {
		timeout = 48
	}
	r := kumaimporttest.Row{
		"name": "a " + kumaType + " monitor", "type": kumaType, "interval": 60, "retry_interval": 60, "timeout": timeout,
		"url": "https://", "method": "GET", "expiry_notification": 0, "domain_expiry_notification": 0,
		"accepted_statuscodes_json": `["200-299"]`, "maxredirects": 10, "dns_resolve_type": "A", "dns_resolve_server": "1.1.1.1",
		"oauth_auth_method": "client_secret_basic", "http_body_encoding": "json", "mqtt_check_type": "keyword",
		"snmp_version": "2c", "json_path": "$", "json_path_operator": "==", "conditions": "[]",
	}
	for column, value := range more {
		r[column] = value
	}
	return r
}

// importRow imports a database with the row as its only monitor, and holds what comes over to the
// rules of the create route
func importRow(t *testing.T, db *kumaimporttest.DB, values kumaimporttest.Row) (*workspaceport.Monitor, []workspaceport.Change) {
	t.Helper()
	db.Exec("DELETE FROM monitor")
	db.Insert("monitor", values)
	result := convert(t, db)
	if len(result.Document.Monitors) == 0 {
		return nil, result.Notes
	}
	m := result.Document.Monitors[0]
	require.NoError(t, monitor.ValidateCreateDto(&monitor.CreateUpdateDto{
		Type: m.Type, Name: m.Name, Interval: m.Interval, MaxRetries: m.MaxRetries, RetryInterval: m.RetryInterval,
		Timeout: m.Timeout, ResendInterval: m.ResendInterval, NotificationIds: []string{}, Config: string(m.Config),
		LocationRule: shared.LocationRule(m.LocationRule), UpsideDown: &m.UpsideDown,
	}))
	return &m, result.Notes
}

// came imports the row and requires that its monitor comes over
func came(t *testing.T, values kumaimporttest.Row) (workspaceport.Monitor, []workspaceport.Change) {
	t.Helper()
	m, notes := importRow(t, kumaimporttest.New(t, "2.5.3"), values)
	require.NotNil(t, m, "left out: %v", notes)
	return *m, notes
}

// leftOut imports the row and requires that its monitor stays behind, with one note
func leftOut(t *testing.T, values kumaimporttest.Row) workspaceport.Change {
	t.Helper()
	m, notes := importRow(t, kumaimporttest.New(t, "2.5.3"), values)
	require.Nil(t, m)
	require.Len(t, notes, 1)
	return notes[0]
}

// said are notes as "kind reason from>to", without the ones on the whole record
func said(notes []workspaceport.Change) []string {
	short := []string{}
	for _, n := range notes {
		short = append(short, n.Kind+" "+n.Reason+" "+n.From+">"+n.To)
	}
	return short
}

func droppedNote(setting, value string) string {
	return NoteSettingDropped + " " + setting + " " + value + ">"
}

func changedNote(field, from, to string) string {
	return NoteValueChanged + " " + field + " " + from + ">" + to
}

const pushToken = "Xy3abcdefghijklmnopqrstuvw012345"

const healthProto = `syntax = "proto3"; package grpc.health.v1; service Health { rpc Check(HealthCheckRequest) returns (HealthCheckResponse); }`

const plainHTTP = `"url":"https://example.com","method":"GET","headers":"","encoding":"json","body":"","accepted_statuscodes":["2XX"],` +
	`"max_redirects":10,"ignore_tls_errors":false,"check_cert_expiry":false,"authMethod":"none"`

// plainMonitors is a new monitor of each type Peekaping has, as Kuma's form writes it
var plainMonitors = []struct {
	kuma, to string
	timeout  int
	row      kumaimporttest.Row
	config   string
}{
	{"http", "http", 48, kumaimporttest.Row{"url": "https://example.com"}, `{` + plainHTTP + `}`},
	{"keyword", "http-keyword", 48, kumaimporttest.Row{"url": "https://example.com", "keyword": "ok"},
		`{` + plainHTTP + `,"keyword":"ok","invert_keyword":false,"keyword_is_regex":false}`},
	{"json-query", "http-json-query", 48, kumaimporttest.Row{"url": "https://example.com", "expected_value": "up"},
		`{` + plainHTTP + `,"json_query":"","json_condition":"==","expected_value":"up"}`},
	{"port", "tcp", 48, kumaimporttest.Row{"hostname": "db.example.com", "port": 5432}, `{"host":"db.example.com","port":5432}`},
	{"ping", "ping", 16, kumaimporttest.Row{"hostname": "example.com"}, `{"host":"example.com","packet_size":56}`},
	{"dns", "dns", 48, kumaimporttest.Row{"hostname": "example.com", "port": 53},
		`{"host":"example.com","resolver_server":"1.1.1.1","port":53,"resolve_type":"A"}`},
	{"push", "push", 48, kumaimporttest.Row{"push_token": pushToken}, `{"pushToken":"` + pushToken + `"}`},
	{"docker", "docker", 48, kumaimporttest.Row{"docker_container": "web", "docker_host": 1},
		`{"container_id":"web","connection_type":"socket","docker_daemon":"/var/run/docker.sock","tls_enabled":false}`},
	{"grpc-keyword", "grpc-keyword", 48, kumaimporttest.Row{"grpc_url": "localhost:50051", "grpc_protobuf": healthProto,
		"grpc_service_name": "grpc.health.v1.Health", "grpc_method": "check", "grpc_body": "{}", "keyword": "SERVING"},
		`{"grpcUrl":"localhost:50051","grpcProtobuf":` + strconv.Quote(healthProto) + `,"grpcServiceName":"Health",` +
			`"grpcMethod":"check","grpcEnableTls":false,"grpcBody":"{}","keyword":"SERVING","invertKeyword":false}`},
	{"snmp", "snmp", 16, kumaimporttest.Row{"hostname": "10.0.0.1", "port": 161, "radius_password": "public",
		"snmp_oid": "1.3.6.1.2.1.1.1.0", "expected_value": "up"},
		`{"host":"10.0.0.1","port":161,"community":"public","snmp_version":"v2c","oid":"1.3.6.1.2.1.1.1.0",` +
			`"json_path":"$","json_path_operator":"eq","expected_value":"up"}`},
	{"mysql", "mysql", 48, kumaimporttest.Row{"database_connection_string": "mysql://app:secret@db.example.com:3306/shop"},
		`{"connection_string":"mysql://app:secret@db.example.com:3306/shop","query":""}`},
	{"postgres", "postgres", 48, kumaimporttest.Row{"database_connection_string": "postgres://app:secret@db.example.com:5432/shop"},
		`{"database_connection_string":"postgres://app:secret@db.example.com:5432/shop","database_query":""}`},
	{"sqlserver", "sqlserver", 48, kumaimporttest.Row{"database_connection_string": "Server=db.example.com,1433;Database=shop;" +
		"User Id=sa;Password=secret;Encrypt=true;TrustServerCertificate=false;Connection Timeout=30"},
		`{"database_connection_string":"Server=db.example.com,1433;Database=shop;User Id=sa;Password=secret;` +
			`Encrypt=true;TrustServerCertificate=false;Connection Timeout=30","database_query":""}`},
	{"mongodb", "mongodb", 48, kumaimporttest.Row{"database_connection_string": "mongodb://app:secret@db.example.com:27017/shop"},
		`{"connectionString":"mongodb://app:secret@db.example.com:27017/shop?authSource=shop","command":"{\"ping\": 1}",` +
			`"jsonPath":"$","expectedValue":""}`},
	{"redis", "redis", 48, kumaimporttest.Row{"database_connection_string": "redis://user:secret@cache.example.com:6379"},
		`{"databaseConnectionString":"redis://user:secret@cache.example.com:6379","ignoreTls":false}`},
	{"mqtt", "mqtt", 48, kumaimporttest.Row{"hostname": "broker.example.com", "port": 1883, "mqtt_topic": "home/status",
		"mqtt_success_message": "ok"},
		`{"hostname":"broker.example.com","port":1883,"topic":"home/status","username":"","password":"",` +
			`"check_type":"keyword","success_keyword":"ok","json_path":"","expected_value":""}`},
	{"rabbitmq", "rabbitmq", 48, kumaimporttest.Row{"rabbitmq_nodes": `["http://rabbit.example.com:15672"]`,
		"rabbitmq_username": "guest", "rabbitmq_password": "secret"},
		`{"nodes":["http://rabbit.example.com:15672"],"username":"guest","password":"secret"}`},
	{"kafka-producer", "kafka-producer", 48, kumaimporttest.Row{"kafka_producer_brokers": `["kafka.example.com:9092"]`,
		"kafka_producer_topic": "health", "kafka_producer_message": "ping", "kafka_producer_sasl_options": `{"mechanism":"None"}`},
		`{"brokers":["kafka.example.com:9092"],"topic":"health","message":"ping","allow_auto_topic_creation":false,` +
			`"ssl":false,"sasl_options":{"mechanism":"None","username":"","password":""}}`},
	{"smtp", "smtp", 48, kumaimporttest.Row{"hostname": "mail.example.com", "port": 25},
		`{"host":"mail.example.com","port":25,"use_tls":false,"use_direct_tls":false,"ignore_tls_errors":false,` +
			`"check_cert_expiry":false,"test_open_relay":false,"expect_secure_relay":true}`},
	{"websocket-upgrade", "websocket", 48, kumaimporttest.Row{"url": "wss://live.example.com/feed", "accepted_statuscodes_json": `["1000"]`},
		`{"url":"wss://live.example.com/feed","headers":"","subprotocols":"","ignore_tls_errors":false,"ignore_accept_header":false}`},
	{"real-browser", "browser", 48, kumaimporttest.Row{"url": "https://shop.example.com"},
		`{"url":"https://shop.example.com","accepted_statuscodes":["2XX","3XX"],"keyword":"","ignore_tls_errors":false}`},
	{"manual", "manual", 48, kumaimporttest.Row{"manual_status": 1}, `{"status":"up"}`},
}

// AC3, AC8: a new monitor of each type Peekaping has comes over as it is, from both versions, with
// no note but the one on a push monitor's URL
func TestMonitor_EachTypeComesOver(t *testing.T) {
	for _, plain := range plainMonitors {
		t.Run(plain.kuma, func(t *testing.T) {
			eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
				db.Insert("docker_host", kumaimporttest.Row{"user_id": 1, "name": "local", "docker_type": "socket", "docker_daemon": "/var/run/docker.sock"})

				m, notes := importRow(t, db, kumaRow(plain.kuma, plain.row))

				require.NotNil(t, m, "left out: %v", notes)
				assert.Equal(t, "a "+plain.kuma+" monitor", m.Name)
				assert.Equal(t, plain.to, m.Type)
				assert.Equal(t, [5]int{60, plain.timeout, 0, 60, 0}, [5]int{m.Interval, m.Timeout, m.MaxRetries, m.RetryInterval, m.ResendInterval})
				assert.Equal(t, "any", m.LocationRule)
				assert.JSONEq(t, plain.config, string(m.Config))
				if plain.kuma == "push" {
					assert.Equal(t, pushToken, m.PushToken)
					assert.Equal(t, []string{NotePushURL + "  >"}, said(notes))
				} else {
					assert.Empty(t, m.PushToken)
					assert.Empty(t, notes)
				}
			})
		})
	}
}

// AC3: a type Peekaping doesn't have is left out and named
func TestMonitor_LeavesOutTheTypesPeekapingLacks(t *testing.T) {
	for _, kumaType := range []string{"sftp", "ntp", "sip-options", "radius", "oracledb",
		"tailscale-ping", "system-service", "pm2", "gamedig", "steam", "globalping", "something-new", ""} {
		t.Run(kumaType, func(t *testing.T) {
			note := leftOut(t, kumaRow(kumaType, nil))

			assert.Equal(t, NoteMonitorSkippedType, note.Kind)
			assert.Equal(t, kumaType, note.Reason)
			assert.Equal(t, "a "+kumaType+" monitor", note.Name)
			assert.Equal(t, workspaceport.RecordMonitor, note.Record)
		})
	}
}

// AC6: an upside down monitor of every type stays one, and never becomes a normal one. A manual one
// has its status turned instead (TestMonitor_ManualStatus).
func TestMonitor_KeepsUpsideDown(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	db.Insert("docker_host", kumaimporttest.Row{"user_id": 1, "name": "local", "docker_type": "socket", "docker_daemon": "/var/run/docker.sock"})
	for _, plain := range plainMonitors {
		if plain.kuma == "manual" {
			continue
		}
		for _, upsideDown := range []bool{false, true} {
			row := kumaRow(plain.kuma, plain.row)
			row["upside_down"] = upsideDown
			m, notes := importRow(t, db, row)
			require.NotNil(t, m, "%s: left out: %v", plain.kuma, notes)
			assert.Equal(t, upsideDown, m.UpsideDown, plain.kuma)
		}
	}
}

func httpRow(more kumaimporttest.Row) kumaimporttest.Row {
	r := kumaRow("http", kumaimporttest.Row{"url": "https://example.com"})
	for column, value := range more {
		r[column] = value
	}
	return r
}

func TestMonitor_RaisesShortTimes(t *testing.T) {
	m, notes := came(t, httpRow(kumaimporttest.Row{"interval": 5, "retry_interval": 10, "timeout": 3}))
	assert.Equal(t, [3]int{20, 20, 16}, [3]int{m.Interval, m.RetryInterval, m.Timeout})
	assert.ElementsMatch(t, []string{
		changedNote("interval", "5", "20"), changedNote("retryInterval", "10", "20"), changedNote("timeout", "3", "16"),
	}, said(notes))

	// no retry interval is the interval
	m, notes = came(t, httpRow(kumaimporttest.Row{"interval": 120, "retry_interval": 0}))
	assert.Equal(t, [3]int{120, 120, 48}, [3]int{m.Interval, m.RetryInterval, m.Timeout})
	assert.Empty(t, notes)

	// no timeout is 80% of the interval
	m, notes = came(t, httpRow(kumaimporttest.Row{"interval": 120, "timeout": 0}))
	assert.Equal(t, 96, m.Timeout)
	assert.Empty(t, notes)
	m, notes = came(t, httpRow(kumaimporttest.Row{"interval": 10, "retry_interval": 0, "timeout": 0}))
	assert.Equal(t, [2]int{20, 16}, [2]int{m.Interval, m.Timeout})
	assert.ElementsMatch(t, []string{changedNote("interval", "10", "20"), changedNote("timeout", "0", "16")}, said(notes))
}

// Peekaping wants the timeout at 80% of the interval at the most
func TestMonitor_CutsATimeoutTooLongForTheInterval(t *testing.T) {
	m, notes := came(t, httpRow(kumaimporttest.Row{"interval": 30, "retry_interval": 30, "timeout": 48}))

	assert.Equal(t, 24, m.Timeout)
	assert.Equal(t, []string{changedNote("timeout", "48", "24")}, said(notes))
}

// A type whose check Kuma ends by the interval, not by the timeout column, gets 80% of the interval
func TestMonitor_TimeoutOfTypesThatDontUseKumas(t *testing.T) {
	for _, plain := range plainMonitors {
		if plain.to != "tcp" && plain.to != "dns" && plain.to != "docker" && plain.to != "mysql" {
			continue
		}
		db := kumaimporttest.New(t, "2.5.3")
		db.Insert("docker_host", kumaimporttest.Row{"user_id": 1, "docker_type": "socket", "docker_daemon": "/var/run/docker.sock"})
		row := kumaRow(plain.kuma, plain.row)
		row["interval"], row["timeout"] = 300, 2

		m, notes := importRow(t, db, row)

		require.NotNil(t, m, plain.kuma)
		assert.Equal(t, 240, m.Timeout, plain.kuma)
		assert.Empty(t, notes, plain.kuma)
	}
}

func TestMonitor_PingAndSNMPTimeouts(t *testing.T) {
	ping := kumaRow("ping", kumaimporttest.Row{"hostname": "example.com", "timeout": 30})
	m, notes := came(t, ping)
	assert.Equal(t, 30, m.Timeout)
	assert.Empty(t, notes)

	ping["timeout"] = 12
	m, notes = came(t, ping)
	assert.Equal(t, 16, m.Timeout)
	assert.Equal(t, []string{changedNote("timeout", "12", "16")}, said(notes))
}

func TestMonitor_Retries(t *testing.T) {
	m, notes := came(t, httpRow(kumaimporttest.Row{"maxretries": 3, "resend_interval": 5}))
	assert.Equal(t, [2]int{3, 5}, [2]int{m.MaxRetries, m.ResendInterval})
	assert.Empty(t, notes)

	m, _ = came(t, httpRow(kumaimporttest.Row{"maxretries": -1, "resend_interval": -5}))
	assert.Equal(t, [2]int{0, 0}, [2]int{m.MaxRetries, m.ResendInterval})
}

func TestMonitor_ShortNames(t *testing.T) {
	for name, want := range map[string]string{"db": "db http", "": "http", "  x  ": "x http"} {
		m, notes := came(t, httpRow(kumaimporttest.Row{"name": name}))

		assert.Equal(t, want, m.Name)
		require.Len(t, notes, 1)
		assert.Equal(t, NoteNameChanged, notes[0].Kind)
	}
}

// AC4: what has no place is named, without anything that can be a secret
func TestMonitor_NamesWhatIsDropped(t *testing.T) {
	m, notes := came(t, httpRow(kumaimporttest.Row{"description": "the shop", "ip_family": "ipv6", "cache_bust": 1,
		"save_response": 1, "save_error_response": 0, "response_max_length": 2048, "maxretries": 2,
		"retry_only_on_status_code_failure": 1}))
	require.NotEmpty(t, m.Config)
	assert.ElementsMatch(t, []string{
		droppedNote("description", ""), droppedNote("ip_family", "ipv6"), droppedNote("cache_bust", "true"),
		droppedNote("save_response", "true"), droppedNote("save_error_response", "false"), droppedNote("response_max_length", "2048"),
	}, said(notes))

	// retry only on a failed status code is a setting of the JSON query monitor, and needs retries
	row := kumaRow("json-query", kumaimporttest.Row{"url": "https://example.com", "expected_value": "up", "retry_only_on_status_code_failure": 1})
	_, notes = came(t, row)
	assert.Empty(t, notes)
	row["maxretries"] = 2
	_, notes = came(t, row)
	assert.Equal(t, []string{droppedNote("retry_only_on_status_code_failure", "true")}, said(notes))
}

// Every value of an uploaded file can be anything: the monitor comes over or is named
func TestMonitor_SurvivesAbsurdRows(t *testing.T) {
	values := []any{nil, "", "{", "[1,{}]", "{}", "null", `"`, int64(-1), int64(1) << 62, 1e300, []byte{0, 0xff}, "://", "a b%zz@[:", "x://:@:"}
	kept := []string{"id", "type", "upside_down", "parent", "active"}
	for _, plain := range plainMonitors {
		// 3.0 has every column that is read
		db := kumaimporttest.New(t, "3.0.0-beta.1")
		db.Exec("PRAGMA synchronous = OFF")
		for _, value := range values {
			db.Exec("DELETE FROM monitor")
			db.Exec("DELETE FROM docker_host")
			db.Insert("docker_host", kumaimporttest.Row{"id": 1, "docker_type": value, "docker_daemon": value})
			db.Insert("monitor", kumaRow(plain.kuma, plain.row))
			for _, column := range monitorColumns {
				if !slices.Contains(kept, column) {
					db.Exec(`UPDATE OR IGNORE monitor SET "`+column+`" = ?`, value)
				}
			}

			result := convert(t, db)

			assert.Equal(t, 1, len(result.Document.Monitors)+len(notesOf(result, NoteSkippedInvalid)), "%s %#v", plain.kuma, value)
		}
	}
}
