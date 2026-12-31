package domain_expiry

import (
	"testing"

	"peekaping/internal/modules/healthcheck/executor"
	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func testRegistry() *executor.ExecutorRegistry {
	return executor.NewExecutorRegistry(zap.NewNop().Sugar())
}

func TestRegisteredDomain(t *testing.T) {
	for host, want := range map[string]string{
		"example.com":              "example.com",
		"www.example.com":          "example.com",
		"shop.example.co.uk":       "example.co.uk",
		"a.b.c.example.co.uk":      "example.co.uk",
		"WWW.Example.COM.":         "example.com",
		"bücher.example.de":        "example.de",
		"www.bücher.de":            "xn--bcher-kva.de",
		"me.github.io":             "github.io", // a private suffix: the domain that expires is GitHub's
		"bucket.s3.amazonaws.com":  "amazonaws.com",
		"status.example.test":      "example.test", // a top-level domain nobody listed
		"co.uk":                    "",
		"com":                      "",
		"localhost":                "",
		"redis":                    "",
		"192.168.1.10":             "",
		"::1":                      "",
		"2001:db8::1":              "",
		"":                         "",
		".":                        "",
		"exa mple.com":             "",
		"monitoring.internal.corp": "internal.corp",
	} {
		assert.Equal(t, want, registeredDomain(host), host)
	}
}

func TestDomainOf_ReadsTheTargetOfEachWatchedType(t *testing.T) {
	http := `{"url":"https://user:pass@shop.example.co.uk:8443/health?x=1","method":"GET","encoding":"json","accepted_statuscodes":["2XX"],"authMethod":"none"}`
	for name, tc := range map[string]struct{ monitorType, config, want string }{
		"http":                               {"http", http, "example.co.uk"},
		"http-keyword":                       {"http-keyword", http, "example.co.uk"},
		"http-json-query":                    {"http-json-query", http, "example.co.uk"},
		"tcp":                                {"tcp", `{"host":"db.example.com","port":5432}`, "example.com"},
		"ping":                               {"ping", `{"host":"router.example.com","packet_size":32}`, "example.com"},
		"dns, the name and not the resolver": {"dns", `{"host":"www.example.org","resolver_server":"dns.example.com","port":53,"resolve_type":"A"}`, "example.org"},
		"grpc-keyword":                       {"grpc-keyword", `{"grpcUrl":"grpc.example.com:50051","keyword":"x"}`, "example.com"},
		"smtp":                               {"smtp", `{"host":"mail.example.com","port":25}`, "example.com"},
		"mqtt":                               {"mqtt", `{"hostname":"mqtt.example.com","port":1883,"topic":"t"}`, "example.com"},
		"browser":                            {"browser", `{"url":"https://shop.example.co.uk/cart","accepted_statuscodes":["2XX"]}`, "example.co.uk"},
		"websocket":                          {"websocket", `{"url":"wss://ws.example.co.uk/socket"}`, "example.co.uk"},
		"an IP address":                      {"tcp", `{"host":"10.0.0.1","port":5432}`, ""},
		"a type that isn't watched":          {"redis", `{"databaseConnectionString":"redis://cache.example.com:6379"}`, ""},
		"push":                               {"push", `{}`, ""},
		"a config that isn't JSON":           {"dns", `nope`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := domainOf(testRegistry(), &shared.Monitor{Type: tc.monitorType, Config: tc.config})
			assert.Equal(t, tc.want, got)
		})
	}
}
