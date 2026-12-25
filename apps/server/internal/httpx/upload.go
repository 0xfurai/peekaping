package httpx

import (
	"io"
	"net/http"
	"time"
)

// SlowBody gives a route that takes a big file more time to receive it than the server's read
// timeout: the client may pause for up to idle, and the whole body may take up to total. Reading the
// body fails with os.ErrDeadlineExceeded after that. A handler that never reads the body, such as
// one that refuses the caller, keeps the server's timeout.
func SlowBody(idle, total time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = &slowBody{ReadCloser: r.Body, connection: http.NewResponseController(w), idle: idle, end: time.Now().Add(total)}
			next.ServeHTTP(w, r)
		})
	}
}

type slowBody struct {
	io.ReadCloser
	connection *http.ResponseController
	idle       time.Duration
	end        time.Time
}

// Read moves the connection's deadline before it waits for more. A writer without deadlines, as in a
// test without a server, has none to move.
func (b *slowBody) Read(p []byte) (int, error) {
	deadline := time.Now().Add(b.idle)
	if deadline.After(b.end) {
		deadline = b.end
	}
	_ = b.connection.SetReadDeadline(deadline)
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		// The server goes on reading, to notice a client that leaves, and would take the deadline
		// for one while the handler works. It sets its own again for the next request.
		_ = b.connection.SetReadDeadline(time.Time{})
	}
	return n, err
}
