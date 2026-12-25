package kumaimport

import (
	"cmp"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

func tcpConfig(b *monitorBuild) {
	b.config["host"], b.config["port"] = b.r.text("hostname"), b.r.integer("port")
	if alert := b.r.text("expected_tls_alert"); alert != "" && alert != "none" {
		b.dropped("expected_tls_alert", alert)
	}
	// with these Kuma also checks the certificate of the port
	security := b.r.text("smtp_security")
	if (security == "secure" || security == "starttls") && b.r.flag("expiry_notification") {
		b.dropped("smtp_security", security)
	}
}

// Kuma's packet size of a new ping monitor, and the largest of Peekaping
const (
	kumaPacketSize = 56
	maxPacketSize  = 65507
)

func pingConfig(b *monitorBuild) {
	b.config["host"], b.config["packet_size"] = b.r.text("hostname"), b.packetSize()
	if count := b.r.integer("ping_count"); !b.r.null("ping_count") && count != 1 {
		b.dropped("ping_count", strconv.Itoa(count))
	}
	if !b.r.null("ping_numeric") && !b.r.flag("ping_numeric") {
		b.dropped("ping_numeric", "false")
	}
	if seconds := b.r.integer("ping_per_request_timeout"); !b.r.null("ping_per_request_timeout") && seconds != 2 {
		b.dropped("ping_per_request_timeout", strconv.Itoa(seconds))
	}
}

func (b *monitorBuild) packetSize() int {
	from := b.r.integer("packet_size")
	to := min(from, maxPacketSize)
	if from <= 0 {
		to = kumaPacketSize
	}
	if from != 0 && to != from {
		b.changed("packet_size", strconv.Itoa(from), strconv.Itoa(to))
	}
	return to
}

func dnsConfig(b *monitorBuild) {
	b.config["host"], b.config["resolver_server"] = b.r.text("hostname"), b.resolver()
	b.config["port"] = cmp.Or(b.r.integer("port"), 53)
	b.config["resolve_type"] = cmp.Or(b.r.text("dns_resolve_type"), "A")
	b.hasConditions()
}

// resolver is the first address among Kuma's resolvers, of which Peekaping asks one, by address
func (b *monitorBuild) resolver() string {
	written := b.r.text("dns_resolve_server")
	servers := strings.Split(written, ",")
	chosen := strings.TrimSpace(servers[0])
	for _, server := range servers {
		if _, err := netip.ParseAddr(strings.TrimSpace(server)); err == nil {
			chosen = strings.TrimSpace(server)
			break
		}
	}
	if chosen != written {
		b.changed("dns_resolve_server", written, chosen)
	}
	return chosen
}

// maxPushToken is the longest push token Peekaping stores
const maxPushToken = 255

// pushConfig keeps the token. A monitor without one gets a new one from the import.
func pushConfig(b *monitorBuild) {
	token := b.r.text("push_token")
	if utf8.RuneCountInString(token) > maxPushToken {
		b.dropped("push_token", "")
		token = ""
	}
	if token != "" {
		b.config["pushToken"], b.out.PushToken = token, token
	}
	b.add(NotePushURL, "", "", "")
}

func dockerConfig(b *monitorBuild) {
	b.config["container_id"] = b.r.text("docker_container")
	b.config["connection_type"], b.config["docker_daemon"], b.config["tls_enabled"] = "socket", "", false
	for _, host := range b.c.data.rows("docker_host") {
		if host.ref() == b.r.text("docker_host") {
			b.dockerHost(host.text("docker_type"), host.text("docker_daemon"))
		}
	}
}

// dockerHost maps the way to the daemon. Kuma keeps the certificates of an https daemon in files
// beside its database, so they don't come over.
func (b *monitorBuild) dockerHost(kind, daemon string) {
	if kind == "socket" {
		b.config["docker_daemon"] = strings.TrimPrefix(daemon, "unix://")
		return
	}
	b.config["connection_type"] = "tcp"
	scheme, address, found := strings.Cut(daemon, "://")
	if !found {
		scheme, address = "tcp", daemon
	}
	if scheme == "https" {
		b.config["tls_enabled"], b.config["tls_verify"] = true, true
		b.dropped("docker_tls", "")
	}
	if address != "" {
		b.config["docker_daemon"] = "tcp://" + address
	}
}

var protoPackage = regexp.MustCompile(`package\s+([^;]+);`)

// grpcConfig names the service without its package, which Peekaping reads from the protobuf and
// puts in front, while Kuma's name of a service holds it
func grpcConfig(b *monitorBuild) {
	protobuf, service := b.r.text("grpc_protobuf"), b.r.text("grpc_service_name")
	if found := protoPackage.FindStringSubmatch(protobuf); found != nil {
		service = strings.TrimPrefix(service, strings.TrimSpace(found[1])+".")
	}
	b.config["grpcUrl"], b.config["grpcProtobuf"], b.config["grpcServiceName"] = b.r.text("grpc_url"), protobuf, service
	b.config["grpcMethod"], b.config["grpcBody"] = b.r.text("grpc_method"), b.r.text("grpc_body")
	b.config["grpcEnableTls"] = b.r.flag("grpc_enable_tls")
	b.config["keyword"], b.config["invertKeyword"] = b.r.text("keyword"), b.r.flag("invert_keyword")
}

var (
	snmpVersions  = map[string]string{"": "v2c", "1": "v1", "2c": "v2c"}
	snmpOperators = map[string]string{"==": "eq", "!=": "ne", "<": "lt", ">": "gt", "<=": "le", ">=": "ge"}
)

// snmpConfig maps a check of one value. Kuma holds the community in radius_password, and Peekaping's
// check compares only with a json_path set.
func snmpConfig(b *monitorBuild) {
	version, versionOK := snmpVersions[b.r.text("snmp_version")]
	operator := b.operator()
	compare, operatorOK := snmpOperators[operator]
	path := b.r.text("json_path")
	switch {
	case !versionOK:
		b.fail("snmp_version " + b.r.text("snmp_version") + " isn't supported")
	case !operatorOK:
		b.fail("json_path_operator " + operator + " isn't supported for SNMP")
	case path != "" && path != "$":
		b.fail("json_path into an SNMP value isn't supported")
	}
	b.config["host"], b.config["port"] = b.r.text("hostname"), cmp.Or(b.r.integer("port"), 161)
	b.config["community"] = cmp.Or(b.r.text("radius_password"), "public")
	b.config["snmp_version"], b.config["oid"] = version, b.r.text("snmp_oid")
	b.config["json_path"], b.config["json_path_operator"] = "$", compare
	b.config["expected_value"] = b.r.text("expected_value")
}

// smtpConfig maps the security. Without one Kuma takes STARTTLS when the server offers it, and
// Peekaping stays in plain text.
func smtpConfig(b *monitorBuild) {
	security := b.r.text("smtp_security")
	b.config["host"], b.config["port"] = b.r.text("hostname"), cmp.Or(b.r.integer("port"), 25)
	b.config["use_tls"], b.config["use_direct_tls"] = security == "starttls", security == "secure"
	b.config["ignore_tls_errors"], b.config["check_cert_expiry"] = false, false
	b.config["test_open_relay"], b.config["expect_secure_relay"] = false, true
}
