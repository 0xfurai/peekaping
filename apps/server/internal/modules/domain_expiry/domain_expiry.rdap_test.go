package domain_expiry

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// registry is a fake IANA list and the RDAP server it names
type registry struct {
	*httptest.Server
	// lists counts the reads of the list, and listDown makes them fail
	lists    atomic.Int32
	listDown atomic.Bool
	// answers are what the RDAP server says by domain: a body, or nothing for 404
	answers map[string]string
	accept  atomic.Value
}

func newRegistry(t *testing.T, answers map[string]string) *registry {
	t.Helper()
	r := &registry{answers: answers}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /dns.json", func(w http.ResponseWriter, _ *http.Request) {
		r.lists.Add(1)
		if r.listDown.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		_, _ = fmt.Fprintf(w, `{"version":"1.0","services":[
			[["com","NET"],["%[1]s/verisign/"]],
			[["uk"],["%[1]s/wrong"]],
			[["co.uk"],["%[1]s/nominet"]],
			[["broken"],[]]]}`, r.URL)
	})
	mux.HandleFunc("GET /{server}/domain/{domain}", func(w http.ResponseWriter, req *http.Request) {
		r.accept.Store(req.Header.Get("Accept"))
		switch body := r.answers[req.PathValue("server")+" "+req.PathValue("domain")]; body {
		case "":
			w.WriteHeader(http.StatusNotFound)
		case "429":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			_, _ = w.Write([]byte(body))
		}
	})
	r.Server = httptest.NewServer(mux)
	t.Cleanup(r.Close)
	return r
}

func expires(date string) string {
	return fmt.Sprintf(`{"objectClassName":"domain","events":[{"eventAction":"registration","eventDate":"1995-08-14T04:00:00Z"},{"eventAction":"expiration","eventDate":%q}]}`, date)
}

func TestRDAP_ReadsTheExpiryDateFromTheDomainsRegistry(t *testing.T) {
	r := newRegistry(t, map[string]string{
		"verisign example.com":  expires("2027-08-13T04:00:00Z"),
		"verisign example.net":  expires("2027-08-13T06:00:00.5+02:00"),
		"nominet example.co.uk": expires("2027-01-02"),
		"verisign nodate.com":   `{"events":[{"eventAction":"registration","eventDate":"1995-08-14T04:00:00Z"}]}`,
		"verisign odd.com":      expires("next year"),
		"verisign html.com":     `<html>`,
		"verisign busy.com":     "429",
	})
	client := NewRDAP(r.URL + "/dns.json")
	ctx := context.Background()

	for domain, want := range map[string]time.Time{
		"example.com":   time.Date(2027, 8, 13, 4, 0, 0, 0, time.UTC),
		"example.net":   time.Date(2027, 8, 13, 4, 0, 0, 5e8, time.UTC),
		"example.co.uk": time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC),
	} {
		got, err := client.ExpiresAt(ctx, domain)
		require.NoError(t, err, domain)
		assert.Equal(t, want, got, domain)
	}
	assert.Contains(t, r.accept.Load(), "application/rdap+json")

	for domain, want := range map[string]error{
		"example.nowhere": errUnsupported,
		"example.broken":  errUnsupported,
		"missing.com":     errNotFound,
		"nodate.com":      errNoDate,
	} {
		_, err := client.ExpiresAt(ctx, domain)
		assert.ErrorIs(t, err, want, domain)
	}
	for _, domain := range []string{"odd.com", "html.com", "busy.com"} {
		_, err := client.ExpiresAt(ctx, domain)
		require.Error(t, err, domain)
		for _, final := range []error{errUnsupported, errNotFound, errNoDate} {
			assert.NotErrorIs(t, err, final, domain)
		}
	}
	assert.EqualValues(t, 1, r.lists.Load(), "the list of servers is read once")
}

func TestRDAP_ReadsTheListOfServersAgainAfterADayAndKeepsItWhenThatFails(t *testing.T) {
	r := newRegistry(t, map[string]string{"verisign example.com": expires("2027-08-13T04:00:00Z")})
	client := NewRDAP(r.URL + "/dns.json")
	now := time.Now()
	client.now = func() time.Time { return now }
	ctx := context.Background()

	r.listDown.Store(true)
	_, err := client.ExpiresAt(ctx, "example.com")
	require.Error(t, err, "no list yet")
	r.listDown.Store(false)
	_, err = client.ExpiresAt(ctx, "example.com")
	require.NoError(t, err)

	now = now.Add(serversFor)
	r.listDown.Store(true)
	_, err = client.ExpiresAt(ctx, "example.com")
	require.NoError(t, err, "the list read before still serves")
	assert.EqualValues(t, 3, r.lists.Load())

	_, err = client.ExpiresAt(ctx, "example.com")
	require.NoError(t, err)
	assert.EqualValues(t, 3, r.lists.Load(), "not read again for each lookup while it can't be")
	now = now.Add(retryAfter)
	_, err = client.ExpiresAt(ctx, "example.com")
	require.NoError(t, err)
	assert.EqualValues(t, 4, r.lists.Load())
}

// A missing list must not read as a domain the registry doesn't know: that is only tried again the
// next day
func TestRDAP_AMissingListIsAFailure(t *testing.T) {
	r := newRegistry(t, nil)

	_, err := NewRDAP(r.URL+"/elsewhere.json").ExpiresAt(context.Background(), "example.com")

	require.Error(t, err)
	assert.NotErrorIs(t, err, errNotFound)
}
