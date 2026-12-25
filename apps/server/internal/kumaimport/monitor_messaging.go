package kumaimport

import (
	"cmp"
	"net/url"
	"strconv"
	"strings"
)

// mqttConfig maps what Kuma does with the first message of the topic. Peekaping has no MQTT over
// WebSocket, and takes a message only from the topic as written.
func mqttConfig(b *monitorBuild) {
	hostname, topic := b.r.text("hostname"), b.r.text("mqtt_topic")
	scheme, _, found := strings.Cut(hostname, "://")
	switch {
	case found && scheme != "mqtt" && scheme != "mqtts":
		b.fail("hostname must be for mqtt or mqtts: MQTT over WebSocket isn't supported")
	case strings.ContainsAny(topic, "#+"):
		b.fail("mqtt_topic has a wildcard, which isn't supported")
	}
	port := 1883
	if scheme == "mqtts" {
		port = 8883
	}
	b.config["hostname"], b.config["port"], b.config["topic"] = hostname, cmp.Or(b.r.integer("port"), port), topic
	b.config["username"], b.config["password"] = b.r.text("mqtt_username"), b.r.text("mqtt_password")
	b.config["success_keyword"], b.config["json_path"], b.config["expected_value"] = "", "", ""
	b.mqttCheck()
}

// mqttCheck is what makes a message a good one. Kuma judges by conditions before its check type.
func (b *monitorBuild) mqttCheck() {
	if b.hasConditions() {
		b.config["check_type"] = "none"
		return
	}
	check := cmp.Or(b.r.text("mqtt_check_type"), "keyword")
	b.config["check_type"] = check
	switch check {
	case "keyword":
		b.mqttKeyword()
	case "json-query":
		b.config["json_path"], b.config["expected_value"] = b.r.text("json_path"), b.r.text("expected_value")
	}
}

// mqttKeyword takes any message when there is no keyword to look for, as Kuma does
func (b *monitorBuild) mqttKeyword() {
	keyword := b.r.text("mqtt_success_message")
	if strings.TrimSpace(keyword) != "" {
		b.config["success_keyword"] = keyword
		return
	}
	b.config["check_type"] = "none"
	if keyword != "" {
		b.changed("mqtt_success_message", keyword, "")
	}
}

func rabbitMQConfig(b *monitorBuild) {
	nodes := []string{}
	if b.r.decode("rabbitmq_nodes", &nodes) != nil || !allURLs(nodes) {
		b.fail("rabbitmq_nodes isn't a list of URLs")
	}
	b.config["nodes"] = nodes
	b.config["username"], b.config["password"] = b.r.text("rabbitmq_username"), b.r.text("rabbitmq_password")
}

// allURLs keeps a node that can't be read away from the check of the document, whose error quotes it
// with any password in it
func allURLs(nodes []string) bool {
	for _, node := range nodes {
		if _, err := url.Parse(node); err != nil {
			return false
		}
	}
	return true
}

// saslMechanisms are Peekaping's names of Kuma's mechanisms
var saslMechanisms = map[string]string{
	"": "None", "none": "None", "plain": "PLAIN", "scram-sha-256": "SCRAM-SHA-256", "scram-sha-512": "SCRAM-SHA-512",
}

type kafkaSASL struct {
	Mechanism, Username, Password, AuthorizationIdentity string
}

func kafkaConfig(b *monitorBuild) {
	brokers := []string{}
	if b.r.decode("kafka_producer_brokers", &brokers) != nil {
		b.fail("kafka_producer_brokers isn't a list")
	}
	b.config["brokers"] = brokers
	b.config["topic"], b.config["message"] = b.r.text("kafka_producer_topic"), b.r.text("kafka_producer_message")
	b.config["ssl"] = b.r.flag("kafka_producer_ssl")
	b.config["allow_auto_topic_creation"] = b.r.flag("kafka_producer_allow_auto_topic_creation")
	b.sasl()
	// Kuma's timeout of a Kafka monitor is the one to connect, 1 on a new monitor
	if seconds := b.r.integer("timeout"); seconds != 0 && seconds != 1 {
		b.dropped("timeout", strconv.Itoa(seconds))
	}
}

func (b *monitorBuild) sasl() {
	var sasl kafkaSASL
	if b.r.decode("kafka_producer_sasl_options", &sasl) != nil {
		b.fail("kafka_producer_sasl_options can't be read")
		return
	}
	mechanism, ok := saslMechanisms[strings.ToLower(sasl.Mechanism)]
	if !ok {
		b.fail("SASL mechanism " + sasl.Mechanism + " isn't supported")
		return
	}
	if mechanism == "None" {
		sasl = kafkaSASL{}
	}
	if sasl.AuthorizationIdentity != "" {
		b.dropped("kafka_producer_sasl_options.authorizationIdentity", "")
	}
	b.config["sasl_options"] = map[string]any{"mechanism": mechanism, "username": sasl.Username, "password": sasl.Password}
}
