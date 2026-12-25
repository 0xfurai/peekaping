package kumaimport

import (
	"encoding/json"
	"strings"
	"testing"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// proxyRow is a proxy of Kuma's. Kuma 2.x gives each proxy a user, which 3.0 doesn't.
func proxyRow(t *testing.T, more kumaimporttest.Row) kumaimporttest.Row {
	r := kumaimporttest.Row{"protocol": "http", "host": "proxy.example.com", "port": 3128, "auth": 0}
	if !strings.HasSuffix(t.Name(), "3.0.0-beta.1") {
		r["user_id"] = 1
	}
	for column, value := range more {
		r[column] = value
	}
	return r
}

// notesAbout are the notes on records of the kind
func notesAbout(result *Result, record string) []workspaceport.Change {
	found := []workspaceport.Change{}
	for _, note := range result.Notes {
		if note.Record == record {
			found = append(found, note)
		}
	}
	return found
}

// assertNoSecrets fails when a note holds one of the secrets
func assertNoSecrets(t *testing.T, result *Result, secrets ...string) {
	t.Helper()
	text, err := json.Marshal(result.Notes)
	require.NoError(t, err)
	for _, secret := range secrets {
		assert.NotContains(t, string(text), secret)
	}
}

func TestConvert_Proxies(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		proxy := db.Insert("proxy", proxyRow(t, kumaimporttest.Row{"auth": 1, "username": "scout", "password": "hunter2pass", "default": 1}))
		db.Insert("monitor", httpMonitor("through", kumaimporttest.Row{"proxy_id": proxy}))

		result := convert(t, db)

		assert.Equal(t, []workspaceport.Proxy{{
			Ref: ref(proxy), Protocol: "http", Host: "proxy.example.com", Port: 3128, Auth: true,
			Username: "scout", Password: "hunter2pass", SensitiveFields: []string{"password"},
		}}, result.Document.Proxies)
		require.Len(t, result.Document.Monitors, 1)
		assert.Equal(t, ref(proxy), result.Document.Monitors[0].ProxyRef)
		assert.Empty(t, notesAbout(result, workspaceport.RecordProxy))
	})
}

func TestConvert_ProxyKinds(t *testing.T) {
	plain := func(protocol string) *workspaceport.Proxy {
		return &workspaceport.Proxy{Protocol: protocol, Host: "proxy.example.com", Port: 3128, SensitiveFields: []string{}}
	}
	cases := map[string]struct {
		row  kumaimporttest.Row
		want *workspaceport.Proxy
		note workspaceport.Change
	}{
		"https":   {row: kumaimporttest.Row{"protocol": "https"}, want: plain("https")},
		"socks":   {row: kumaimporttest.Row{"protocol": "socks"}, want: plain("socks")},
		"socks5":  {row: kumaimporttest.Row{"protocol": "socks5"}, want: plain("socks5")},
		"socks5h": {row: kumaimporttest.Row{"protocol": "socks5h"}, want: plain("socks5h")},
		// Kuma sends no credentials with auth off, whatever is stored
		"auth off": {row: kumaimporttest.Row{"username": "scout", "password": "hunter2pass"}, want: plain("http")},
		// and none with auth on and neither a name nor a password
		"auth with nothing": {row: kumaimporttest.Row{"auth": 1}, want: plain("http")},
		"switched off": {
			row:  kumaimporttest.Row{"active": 0, "auth": 1, "username": "scout", "password": "hunter2pass"},
			note: workspaceport.Change{Kind: NoteSettingDropped, Name: "http://proxy.example.com:3128", Reason: "active", From: "false"},
		},
		// Peekaping speaks SOCKS5 to every SOCKS proxy (healthcheck/executor/http.go)
		"socks4": {
			row: kumaimporttest.Row{"protocol": "socks4"},
			note: workspaceport.Change{
				Kind: NoteSkippedInvalid, Name: "socks4://proxy.example.com:3128",
				Reason: "Peekaping speaks SOCKS5 to every SOCKS proxy, and this one is SOCKS4", Monitors: []string{"through"},
			},
		},
		"a password in the host": {
			row:  kumaimporttest.Row{"host": "scout:hunter2pass@proxy.example.com"},
			note: workspaceport.Change{Kind: NoteSkippedInvalid, Reason: "its address holds a user name or password", Monitors: []string{"through"}},
		},
		"no host": {row: kumaimporttest.Row{"host": " "}, note: workspaceport.Change{Kind: NoteSkippedInvalid, Reason: "Host fails required"}},
		"no port": {row: kumaimporttest.Row{"port": nil}, note: workspaceport.Change{Kind: NoteSkippedInvalid, Name: "proxy.example.com", Reason: "Port fails required"}},
		"a protocol of nobody's": {
			row:  kumaimporttest.Row{"protocol": "ftp"},
			note: workspaceport.Change{Kind: NoteSkippedInvalid, Name: "proxy.example.com", Reason: "Protocol fails oneof=http https socks socks4 socks5 socks5h"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db := kumaimporttest.New(t, "2.5.3")
			proxy := db.Insert("proxy", proxyRow(t, tc.row))
			db.Insert("monitor", httpMonitor("through", kumaimporttest.Row{"proxy_id": proxy}))

			result := convert(t, db)

			assertNoSecrets(t, result, "hunter2pass", "scout")
			if tc.want != nil {
				tc.want.Ref = ref(proxy)
				assert.Equal(t, []workspaceport.Proxy{*tc.want}, result.Document.Proxies)
				assert.Empty(t, notesAbout(result, workspaceport.RecordProxy))
				return
			}
			assert.Empty(t, result.Document.Proxies)
			require.Len(t, result.Document.Monitors, 1)
			assert.Empty(t, result.Document.Monitors[0].ProxyRef)
			tc.note.Record, tc.note.Ref = workspaceport.RecordProxy, ref(proxy)
			notes := notesAbout(result, workspaceport.RecordProxy)
			require.Len(t, notes, 1)
			if tc.note.Name == "" {
				tc.note.Name = notes[0].Name // the core's own, which may be empty
			}
			assert.Equal(t, tc.note, notes[0])
		})
	}
}
