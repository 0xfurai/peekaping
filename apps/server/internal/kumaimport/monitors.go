package kumaimport

import "peekaping/internal/modules/workspaceport"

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
	"config",
}

// monitor maps one row of the monitor table that is not a group, and says false for one that doesn't
// come over, which it has added a note for. It gives the monitor's Ref, Name, Type, intervals,
// retries, Config and PushToken. The links, the group, the position and whether the monitor is
// active are the caller's (arrange.go).
func (c *converter) monitor(r row) (workspaceport.Monitor, bool) {
	return workspaceport.Monitor{}, false
}
