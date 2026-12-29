package kumaimport

import (
	"encoding/json"
	"math"
	"strconv"

	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspaceport"
)

// monitorColumns are the columns read of the monitor table
var monitorColumns = []string{
	"id", "name", "active", "interval", "url", "type", "weight", "hostname", "port", "keyword", "maxretries", "ignore_tls",
	"upside_down", "maxredirects", "accepted_statuscodes_json", "dns_resolve_type", "dns_resolve_server", "retry_interval",
	"push_token", "method", "body", "headers", "basic_auth_user", "basic_auth_pass", "docker_host", "docker_container",
	"proxy_id", "expiry_notification", "mqtt_topic", "mqtt_success_message", "mqtt_username", "mqtt_password",
	"database_connection_string", "database_query", "auth_method", "auth_domain", "auth_workstation", "grpc_url",
	"grpc_protobuf", "grpc_body", "grpc_metadata", "grpc_method", "grpc_service_name", "grpc_enable_tls", "resend_interval",
	"packet_size", "http_body_encoding", "description", "tls_ca", "tls_cert", "tls_key", "parent", "invert_keyword",
	"json_path", "expected_value", "kafka_producer_topic", "kafka_producer_brokers", "kafka_producer_sasl_options",
	"kafka_producer_message", "oauth_client_id", "oauth_client_secret", "oauth_token_url", "oauth_scopes",
	"oauth_auth_method", "oauth_audience", "timeout", "kafka_producer_ssl", "kafka_producer_allow_auto_topic_creation",
	"mqtt_check_type", "mqtt_websocket_path", "snmp_oid", "snmp_version", "snmp_v3_username", "json_path_operator",
	"cache_bust", "conditions", "rabbitmq_nodes", "rabbitmq_username", "rabbitmq_password", "smtp_security", "ping_count",
	"ping_numeric", "ping_per_request_timeout", "ip_family", "domain_expiry_notification", "save_response",
	"save_error_response", "response_max_length", "expected_tls_alert", "retry_only_on_status_code_failure", "bearer_token",
	"config", "radius_password", "ws_subprotocol", "ws_ignore_sec_websocket_accept_header", "manual_status",
	"remote_browser", "screenshot_delay",
}

// monitorKind is how a monitor type of Kuma comes over
type monitorKind struct {
	to string
	// config fills the config of the build from its row
	config func(b *monitorBuild)
	// timeout is what Kuma's form writes as the timeout of a new monitor of the type, for a type
	// whose check Kuma ends by it. It is 0 for the types that Kuma ends by the interval or not at all,
	// whatever the timeout column holds.
	timeout int
}

// monitorKinds are the types of Kuma that Peekaping has, by Kuma's name
var monitorKinds = map[string]monitorKind{
	"http":              {"http", httpConfig, 48},
	"keyword":           {"http-keyword", keywordConfig, 48},
	"json-query":        {"http-json-query", jsonQueryConfig, 48},
	"port":              {"tcp", tcpConfig, 0},
	"ping":              {"ping", pingConfig, 10},
	"dns":               {"dns", dnsConfig, 0},
	"push":              {"push", pushConfig, 0},
	"docker":            {"docker", dockerConfig, 0},
	"grpc-keyword":      {"grpc-keyword", grpcConfig, 0},
	"snmp":              {"snmp", snmpConfig, 5},
	"mysql":             {"mysql", mysqlConfig, 0},
	"postgres":          {"postgres", postgresConfig, 0},
	"sqlserver":         {"sqlserver", sqlServerConfig, 0},
	"mongodb":           {"mongodb", mongoConfig, 0},
	"redis":             {"redis", redisConfig, 0},
	"mqtt":              {"mqtt", mqttConfig, 0},
	"rabbitmq":          {"rabbitmq", rabbitMQConfig, 48},
	"kafka-producer":    {"kafka-producer", kafkaConfig, 0},
	"smtp":              {"smtp", smtpConfig, 0},
	"websocket-upgrade": {"websocket", webSocketConfig, 48},
	"real-browser":      {"browser", browserConfig, 0},
	"manual":            {"manual", manualConfig, 0},
}

// monitorBuild is one monitor while it is mapped. Its notes are dropped if it doesn't come over.
type monitorBuild struct {
	about
	r      row
	out    *workspaceport.Monitor
	config map[string]any
	// problem is why the monitor can't come over, "" while it can. It ends up in a note, so it never
	// quotes a value that can hold a secret.
	problem string
}

func (b *monitorBuild) fail(problem string) { b.problem = problem }

// monitor maps one row of the monitor table that is not a group, and says false for one that doesn't
// come over, which it has added a note for. It gives the monitor's Ref, Name, Type, intervals,
// retries, UpsideDown, DomainExpiryNotification, Config and PushToken. The links, the group, the
// position and whether the monitor is active are the caller's (arrange.go).
func (c *converter) monitor(r row) (workspaceport.Monitor, bool) {
	kind, known := monitorKinds[r.text("type")]
	original := c.about(workspaceport.RecordMonitor, r.ref(), r.text("name"))
	if !known {
		original.add(NoteMonitorSkippedType, r.text("type"), "", "")
		return workspaceport.Monitor{}, false
	}
	mark := len(c.notes)
	m := workspaceport.Monitor{
		Ref: r.ref(), Name: c.fitName(workspaceport.RecordMonitor, r.ref(), r.text("name"), kind.to, 3, maxMonitorName), Type: kind.to,
		MaxRetries: atMost(r.integer("maxretries")), ResendInterval: atMost(r.integer("resend_interval")),
		LocationRule: string(shared.LocationRuleAny), UpsideDown: r.flag("upside_down"),
		DomainExpiryNotification: r.flag("domain_expiry_notification"),
	}
	b := &monitorBuild{about: c.about(workspaceport.RecordMonitor, m.Ref, m.Name), r: r, out: &m, config: map[string]any{}}
	b.times(kind.timeout)
	if r.text("description") != "" {
		b.dropped("description", "")
	}
	kind.config(b)
	if b.problem != "" {
		c.notes = c.notes[:mark]
		original.add(NoteSkippedInvalid, b.problem, "", "")
		return workspaceport.Monitor{}, false
	}
	// strings, numbers, booleans and lists and maps of them can't fail to marshal
	m.Config, _ = json.Marshal(b.config)
	return m, true
}

// maxMonitorName is what the column of Peekaping holds
const maxMonitorName = 150

// The shortest times of Peekaping, and the longest that stays one in every calculation
const (
	minInterval = 20
	minTimeout  = 16
	maxSeconds  = math.MaxInt32
)

// atMost keeps a count from 0 to maxSeconds
func atMost(n int) int { return min(max(n, 0), maxSeconds) }

// longestTimeout is 80% of the interval, which is what Kuma takes without a timeout and the longest
// that Peekaping allows
func longestTimeout(interval int) int { return int(int64(atMost(interval)) * 4 / 5) }

// times sets the interval, the retry interval and the timeout
func (b *monitorBuild) times(kumaTimeout int) {
	b.out.Interval = b.atLeast("interval", b.r.integer("interval"), minInterval)
	b.out.RetryInterval = b.out.Interval
	if retry := b.r.integer("retry_interval"); retry > 0 {
		b.out.RetryInterval = b.atLeast("retryInterval", retry, minInterval)
	}
	b.out.Timeout = b.timeout(kumaTimeout)
}

func (b *monitorBuild) atLeast(field string, from, least int) int {
	to := min(max(from, least), maxSeconds)
	if to != from {
		b.changed(field, strconv.Itoa(from), strconv.Itoa(to))
	}
	return to
}

// timeout is Kuma's timeout where Kuma uses it, within what Peekaping takes. Kuma's form writes less
// than Peekaping's shortest for some types, and raising that one is not worth a note on each.
func (b *monitorBuild) timeout(kumaTimeout int) int {
	longest := longestTimeout(b.out.Interval)
	if kumaTimeout == 0 {
		return longest
	}
	from := b.r.integer("timeout")
	wanted := from
	if from <= 0 {
		wanted = longestTimeout(b.r.integer("interval"))
	}
	to := min(max(wanted, minTimeout), longest)
	if to != wanted && (from != kumaTimeout || from >= minTimeout) {
		b.changed("timeout", strconv.Itoa(from), strconv.Itoa(to))
	}
	return to
}

// hasConditions reports whether Kuma judges the check by conditions, which Peekaping doesn't have,
// and notes it
func (b *monitorBuild) hasConditions() bool {
	var conditions []any
	if err := b.r.decode("conditions", &conditions); err == nil && len(conditions) == 0 {
		return false
	}
	b.dropped("conditions", "")
	return true
}
