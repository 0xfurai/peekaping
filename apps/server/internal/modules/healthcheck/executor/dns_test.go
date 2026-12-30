package executor

import (
	"context"
	"fmt"
	"net"
	"peekaping/internal/modules/shared"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestDNSExecutor_Unmarshal(t *testing.T) {
	// Setup
	logger := zap.NewNop().Sugar()
	executor := NewDNSExecutor(logger)

	tests := []struct {
		name          string
		config        string
		expectedError bool
		expectedHost  string
		expectedPort  int
	}{
		{
			name: "valid config",
			config: `{
				"host": "example.com",
				"resolver_server": "8.8.8.8",
				"port": 53,
				"resolve_type": "A"
			}`,
			expectedError: false,
			expectedHost:  "example.com",
			expectedPort:  53,
		},
		{
			name: "invalid json",
			config: `{
				"host": "example.com",
				invalid
			}`,
			expectedError: true,
		},
		{
			name:          "empty config",
			config:        `{}`,
			expectedError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := executor.Unmarshal(tt.config)
			if tt.expectedError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.expectedHost != "" {
					cfg := result.(*DNSConfig)
					assert.Equal(t, tt.expectedHost, cfg.Host)
					assert.Equal(t, tt.expectedPort, cfg.Port)
				}
			}
		})
	}
}

func TestDNSExecutor_ResolverAddress(t *testing.T) {
	executor := NewDNSExecutor(zap.NewNop().Sugar())
	config := func(resolver string) string {
		return fmt.Sprintf(`{"host":"example.com","resolver_server":%q,"port":53,"resolve_type":"A"}`, resolver)
	}
	for _, tc := range []struct{ resolver, target string }{
		{"192.0.2.1", "192.0.2.1"},
		{"2001:db8::1", "2001:db8::1"},
		{"[2001:db8::1]", "2001:db8::1"},
	} {
		t.Run(tc.resolver, func(t *testing.T) {
			raw := config(tc.resolver)
			require.NoError(t, executor.Validate(raw))
			targets, err := executor.Targets(raw)
			require.NoError(t, err)
			assert.Equal(t, []string{tc.target}, targets)
		})
	}
	for _, invalid := range []string{"[]", "[::1", "::1]", "[[::1]]", "[::1]:53", "[192.0.2.1]", "[example.com]"} {
		assert.Error(t, executor.Validate(config(invalid)), invalid)
	}
}

func TestDNSExecutor_Validate(t *testing.T) {
	// Setup
	logger := zap.NewNop().Sugar()
	executor := NewDNSExecutor(logger)

	tests := []struct {
		name          string
		config        string
		expectedError bool
	}{
		{
			name: "valid config with all fields",
			config: `{
				"host": "example.com",
				"resolver_server": "8.8.8.8",
				"port": 53,
				"resolve_type": "A"
			}`,
			expectedError: false,
		},
		{
			name: "missing required host",
			config: `{
				"resolver_server": "8.8.8.8",
				"port": 53,
				"resolve_type": "A"
			}`,
			expectedError: true,
		},
		{
			name: "missing required resolver_server",
			config: `{
				"host": "example.com",
				"port": 53,
				"resolve_type": "A"
			}`,
			expectedError: true,
		},
		{
			name: "invalid resolver_server (not IP)",
			config: `{
				"host": "example.com",
				"resolver_server": "not-an-ip",
				"port": 53,
				"resolve_type": "A"
			}`,
			expectedError: true,
		},
		{
			name: "invalid port (too high)",
			config: `{
				"host": "example.com",
				"resolver_server": "8.8.8.8",
				"port": 70000,
				"resolve_type": "A"
			}`,
			expectedError: true,
		},
		{
			name: "invalid port (zero)",
			config: `{
				"host": "example.com",
				"resolver_server": "8.8.8.8",
				"port": 0,
				"resolve_type": "A"
			}`,
			expectedError: true,
		},
		{
			name: "invalid resolve_type",
			config: `{
				"host": "example.com",
				"resolver_server": "8.8.8.8",
				"port": 53,
				"resolve_type": "INVALID"
			}`,
			expectedError: true,
		},
		{
			name: "valid with AAAA type",
			config: `{
				"host": "example.com",
				"resolver_server": "1.1.1.1",
				"port": 53,
				"resolve_type": "AAAA"
			}`,
			expectedError: false,
		},
		{
			name: "valid with MX type",
			config: `{
				"host": "example.com",
				"resolver_server": "8.8.4.4",
				"port": 53,
				"resolve_type": "MX"
			}`,
			expectedError: false,
		},
		{
			name: "valid with alternative port",
			config: `{
				"host": "example.com",
				"resolver_server": "8.8.8.8",
				"port": 5353,
				"resolve_type": "A"
			}`,
			expectedError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := executor.Validate(tt.config)
			if tt.expectedError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// testZone is what startDNSServer answers from. The names are under .test
// (RFC 2606) and the addresses in documentation ranges, so /etc/hosts never
// answers for them first.
var testZone = []string{
	"peekaping.test. 300 IN A 192.0.2.10",
	"peekaping.test. 300 IN AAAA 2001:db8::10",
	"peekaping.test. 300 IN MX 10 mail.peekaping.test.",
	"peekaping.test. 300 IN NS ns1.peekaping.test.",
	`peekaping.test. 300 IN TXT "v=spf1 -all"`,
	`peekaping.test. 300 IN CAA 0 issue "letsencrypt.org"`,
	"peekaping.test. 300 IN SOA ns1.peekaping.test. hostmaster.peekaping.test. 2026101701 7200 3600 1209600 300",
	"mail.peekaping.test. 300 IN A 192.0.2.25",
	"www.peekaping.test. 300 IN CNAME peekaping.test.",
	"_http._tcp.peekaping.test. 300 IN SRV 10 5 8080 peekaping.test.",
	"10.2.0.192.in-addr.arpa. 300 IN PTR peekaping.test.",
}

// startDNSServer serves testZone over UDP on an IPv4 loopback port and returns the port.
func startDNSServer(t *testing.T) int {
	t.Helper()
	return startDNSServerOn(t, "127.0.0.1:0")
}

// startDNSServerOn serves testZone over UDP on addr and returns the port.
func startDNSServerOn(t *testing.T, addr string) int {
	t.Helper()
	var zone []dns.RR
	for _, record := range testZone {
		rr, err := dns.NewRR(record)
		require.NoError(t, err)
		zone = append(zone, rr)
	}
	lookup := func(name string, qtype uint16) []dns.RR {
		var answer []dns.RR
		for _, rr := range zone {
			h := rr.Header()
			if strings.EqualFold(h.Name, name) && (qtype == dns.TypeANY || h.Rrtype == qtype || h.Rrtype == dns.TypeCNAME) {
				answer = append(answer, rr)
			}
		}
		return answer
	}

	handler := dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		resp := new(dns.Msg)
		resp.SetReply(req)
		resp.Authoritative = true
		resp.RecursionAvailable = true
		q := req.Question[0]
		resp.Answer = lookup(q.Name, q.Qtype)
		// Follow a CNAME to its target's records, like a recursive resolver.
		if len(resp.Answer) == 1 && q.Qtype != dns.TypeCNAME {
			if cname, ok := resp.Answer[0].(*dns.CNAME); ok {
				resp.Answer = append(resp.Answer, lookup(cname.Target, q.Qtype)...)
			}
		}
		if len(resp.Answer) == 0 && len(lookup(q.Name, dns.TypeANY)) == 0 {
			resp.Rcode = dns.RcodeNameError
		}
		_ = w.WriteMsg(resp)
	})

	pc, err := net.ListenPacket("udp", addr)
	require.NoError(t, err)
	started := make(chan struct{})
	srv := &dns.Server{PacketConn: pc, Handler: handler, NotifyStartedFunc: func() { close(started) }}
	go srv.ActivateAndServe()
	<-started
	t.Cleanup(func() { _ = srv.Shutdown() })
	return pc.LocalAddr().(*net.UDPAddr).Port
}

func dnsMonitor(port int, host, resolveType string, timeout int) *Monitor {
	return &Monitor{
		ID:      "dns",
		Type:    "dns",
		Name:    host,
		Timeout: timeout,
		Config:  fmt.Sprintf(`{"host": %q, "resolver_server": "127.0.0.1", "port": %d, "resolve_type": %q}`, host, port, resolveType),
	}
}

func TestDNSExecutor_Execute_RecordTypes(t *testing.T) {
	executor := NewDNSExecutor(zap.NewNop().Sugar())
	port := startDNSServer(t)

	tests := []struct {
		resolveType string
		host        string
		wantMessage string
	}{
		{"A", "peekaping.test", "A records: 192.0.2.10"},
		{"AAAA", "peekaping.test", "AAAA records: 2001:db8::10"},
		{"CNAME", "www.peekaping.test", "CNAME: peekaping.test."},
		{"MX", "peekaping.test", "MX records: mail.peekaping.test. (priority: 10)"},
		{"NS", "peekaping.test", "NS records: ns1.peekaping.test."},
		{"TXT", "peekaping.test", "TXT records: v=spf1 -all"},
		{"PTR", "192.0.2.10", "PTR records: peekaping.test."},
		{"SRV", "_http._tcp.peekaping.test", "SRV records (cname: _http._tcp.peekaping.test.): peekaping.test.:8080 (priority: 10, weight: 5)"},
		{"CAA", "peekaping.test", `CAA records: 0 issue "letsencrypt.org"`},
		{"SOA", "peekaping.test", "SOA: Primary NS: ns1.peekaping.test., Admin: hostmaster.peekaping.test., Serial: 2026101701, Refresh: 7200, Retry: 3600, Expire: 1209600, Min TTL: 300"},
	}

	for _, tt := range tests {
		t.Run(tt.resolveType, func(t *testing.T) {
			result := executor.Execute(context.Background(), dnsMonitor(port, tt.host, tt.resolveType, 2), nil)

			assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
			assert.Equal(t, tt.wantMessage, result.Message)
		})
	}
}

func TestDNSExecutor_Execute_IPv6Resolver(t *testing.T) {
	requireIPv6Loopback(t)
	port := startDNSServerOn(t, "[::1]:0")
	// A uses net.Resolver and CNAME queries the server directly with miekg/dns.
	for _, resolver := range []string{"::1", "[::1]"} {
		for _, tc := range []struct{ host, record, want string }{
			{"peekaping.test", "A", "A records: 192.0.2.10"},
			{"www.peekaping.test", "CNAME", "CNAME: peekaping.test."},
		} {
			t.Run(resolver+"/"+tc.record, func(t *testing.T) {
				monitor := dnsMonitor(port, tc.host, tc.record, 2)
				monitor.Config = strings.Replace(monitor.Config, "127.0.0.1", resolver, 1)
				result := NewDNSExecutor(zap.NewNop().Sugar()).Execute(context.Background(), monitor, nil)
				assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
				assert.Equal(t, tc.want, result.Message)
			})
		}
	}
}

func TestDNSExecutor_Execute_NoRecords(t *testing.T) {
	executor := NewDNSExecutor(zap.NewNop().Sugar())
	port := startDNSServer(t)

	tests := []struct {
		name        string
		host        string
		resolveType string
		wantMessage string
	}{
		{name: "non-existent domain", host: "missing.peekaping.test", resolveType: "A", wantMessage: "DNS lookup failed"},
		{name: "no record of the type", host: "mail.peekaping.test", resolveType: "CAA", wantMessage: "No CAA records found for mail.peekaping.test"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := executor.Execute(context.Background(), dnsMonitor(port, tt.host, tt.resolveType, 2), nil)

			assert.Equal(t, shared.MonitorStatusDown, result.Status)
			assert.Contains(t, result.Message, tt.wantMessage)
		})
	}
}

func TestDNSExecutor_Execute_ResolveTypeEdges(t *testing.T) {
	executor := NewDNSExecutor(zap.NewNop().Sugar())
	port := startDNSServer(t)

	tests := []struct {
		name        string
		host        string
		resolveType string
		wantStatus  shared.MonitorStatus
		wantMessage string
	}{
		{name: "lower case type", host: "peekaping.test", resolveType: "a", wantStatus: shared.MonitorStatusUp, wantMessage: "A records: 192.0.2.10"},
		{name: "unsupported type", host: "peekaping.test", resolveType: "HINFO", wantStatus: shared.MonitorStatusDown, wantMessage: "DNS lookup failed: unsupported record type: HINFO"},
		{name: "no CNAME record", host: "peekaping.test", resolveType: "CNAME", wantStatus: shared.MonitorStatusDown, wantMessage: "No CNAME records found for peekaping.test"},
		{name: "no CNAME record for NXDOMAIN", host: "missing.peekaping.test", resolveType: "CNAME", wantStatus: shared.MonitorStatusDown, wantMessage: "No CNAME records found for missing.peekaping.test"},
		{name: "no SOA record", host: "mail.peekaping.test", resolveType: "SOA", wantStatus: shared.MonitorStatusDown, wantMessage: "No SOA records found for mail.peekaping.test"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := executor.Execute(context.Background(), dnsMonitor(port, tt.host, tt.resolveType, 2), nil)

			assert.Equal(t, tt.wantStatus, result.Status, result.Message)
			assert.Equal(t, tt.wantMessage, result.Message)
		})
	}
}

func TestDNSExecutor_Execute_Timeout(t *testing.T) {
	executor := NewDNSExecutor(zap.NewNop().Sugar())
	// A UDP socket that is never read from, so no query gets an answer.
	silent, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	defer silent.Close()
	port := silent.LocalAddr().(*net.UDPAddr).Port

	// A goes through net.Resolver, SOA and CNAME through miekg/dns.
	for _, resolveType := range []string{"A", "SOA", "CNAME"} {
		t.Run(resolveType, func(t *testing.T) {
			start := time.Now()
			result := executor.Execute(context.Background(), dnsMonitor(port, "peekaping.test", resolveType, 1), nil)

			assert.Equal(t, shared.MonitorStatusDown, result.Status)
			assert.Contains(t, result.Message, "DNS lookup failed")
			assert.Less(t, time.Since(start), 1500*time.Millisecond, "should give up after the 1s monitor timeout")
		})
	}

	t.Run("CNAME honors caller deadline earlier than monitor timeout", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()
		start := time.Now()
		result := executor.Execute(ctx, dnsMonitor(port, "peekaping.test", "CNAME", 10), nil)

		assert.Equal(t, shared.MonitorStatusDown, result.Status)
		assert.Contains(t, result.Message, "DNS lookup failed")
		assert.Less(t, time.Since(start), time.Second)
	})
}

// serveDNS serves handler on conn, a UDP PacketConn or a TCP Listener, until the test ends.
func serveDNS(t *testing.T, conn any, handler dns.HandlerFunc) {
	t.Helper()
	started := make(chan struct{})
	srv := &dns.Server{Handler: handler, NotifyStartedFunc: func() { close(started) }}
	switch c := conn.(type) {
	case net.PacketConn:
		srv.PacketConn = c
	case net.Listener:
		srv.Listener = c
	}
	go srv.ActivateAndServe()
	<-started
	t.Cleanup(func() { _ = srv.Shutdown() })
}

// listenUDPAndTCP opens a UDP socket and a TCP listener on one loopback port. The OS picks the UDP
// port, and another process may hold that TCP port, so it tries a few ports.
func listenUDPAndTCP(t *testing.T) (net.PacketConn, net.Listener, int) {
	t.Helper()
	for range 10 {
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		require.NoError(t, err)
		port := pc.LocalAddr().(*net.UDPAddr).Port
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return pc, ln, port
		}
		_ = pc.Close()
	}
	t.Fatal("no loopback port free for both UDP and TCP")
	return nil, nil, 0
}

func TestDNSExecutor_Execute_CNAME_TruncatedRetriesOverTCP(t *testing.T) {
	targetRR, err := dns.NewRR("www.peekaping.test. 300 IN CNAME peekaping.test.")
	require.NoError(t, err)

	tests := map[string]func(w dns.ResponseWriter, resp *dns.Msg){
		"truncated reply with no records": func(w dns.ResponseWriter, resp *dns.Msg) {
			_ = w.WriteMsg(resp)
		},
		// A resolver may cut the packet inside a record; miekg/dns then returns the reply with an
		// unpack error.
		"truncated reply cut inside a record": func(w dns.ResponseWriter, resp *dns.Msg) {
			resp.Answer = []dns.RR{targetRR}
			packed, err := resp.Pack()
			require.NoError(t, err)
			_, _ = w.Write(packed[:len(packed)-4])
		},
	}
	for name, writeUDP := range tests {
		t.Run(name, func(t *testing.T) {
			pc, ln, port := listenUDPAndTCP(t)
			serveDNS(t, pc, func(w dns.ResponseWriter, req *dns.Msg) {
				resp := new(dns.Msg)
				resp.SetReply(req)
				resp.Truncated = true
				writeUDP(w, resp)
			})
			serveDNS(t, ln, func(w dns.ResponseWriter, req *dns.Msg) {
				resp := new(dns.Msg)
				resp.SetReply(req)
				resp.Answer = []dns.RR{targetRR}
				_ = w.WriteMsg(resp)
			})

			result := NewDNSExecutor(zap.NewNop().Sugar()).Execute(context.Background(), dnsMonitor(port, "www.peekaping.test", "CNAME", 2), nil)
			assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
			assert.Equal(t, "CNAME: peekaping.test.", result.Message)
		})
	}
}

func TestDNSExecutor_Execute_CNAME_ResolverFailureRcode(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	serveDNS(t, pc, func(w dns.ResponseWriter, req *dns.Msg) {
		resp := new(dns.Msg)
		resp.SetReply(req)
		resp.Rcode = dns.RcodeServerFailure
		_ = w.WriteMsg(resp)
	})

	result := NewDNSExecutor(zap.NewNop().Sugar()).Execute(context.Background(), dnsMonitor(pc.LocalAddr().(*net.UDPAddr).Port, "www.peekaping.test", "CNAME", 2), nil)
	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Contains(t, result.Message, "DNS lookup failed: resolver returned SERVFAIL")
}

// A CNAME record in the answer for another name is not the monitored host's CNAME.
func TestDNSExecutor_Execute_CNAME_OtherOwnerDoesNotCount(t *testing.T) {
	otherRR, err := dns.NewRR("unrelated.test. 300 IN CNAME elsewhere.test.")
	require.NoError(t, err)
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	serveDNS(t, pc, func(w dns.ResponseWriter, req *dns.Msg) {
		resp := new(dns.Msg)
		resp.SetReply(req)
		resp.Answer = []dns.RR{otherRR}
		_ = w.WriteMsg(resp)
	})

	result := NewDNSExecutor(zap.NewNop().Sugar()).Execute(context.Background(), dnsMonitor(pc.LocalAddr().(*net.UDPAddr).Port, "peekaping.test", "CNAME", 2), nil)
	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Equal(t, "No CNAME records found for peekaping.test", result.Message)
}

func TestDNSExecutor_Execute_InvalidConfig(t *testing.T) {
	monitor := &Monitor{ID: "dns", Type: "dns", Name: "dns", Timeout: 2, Config: `{invalid json}`}

	result := NewDNSExecutor(zap.NewNop().Sugar()).Execute(context.Background(), monitor, nil)

	assert.Equal(t, shared.MonitorStatusDown, result.Status)
	assert.Contains(t, result.Message, "failed to parse config")
}

func TestDNSExecutor_Execute_IgnoresProxy(t *testing.T) {
	port := startDNSServer(t)
	proxy := &Proxy{ID: "proxy1", Host: "127.0.0.1", Port: closedPort(t), Protocol: "http"}

	result := NewDNSExecutor(zap.NewNop().Sugar()).Execute(context.Background(), dnsMonitor(port, "peekaping.test", "A", 2), proxy)

	assert.Equal(t, shared.MonitorStatusUp, result.Status, result.Message)
}

func TestNewDNSExecutor(t *testing.T) {
	// Setup
	logger := zap.NewNop().Sugar()

	// Test executor creation
	executor := NewDNSExecutor(logger)

	// Verify executor is properly initialized
	assert.NotNil(t, executor)
	assert.NotNil(t, executor.logger)
}
