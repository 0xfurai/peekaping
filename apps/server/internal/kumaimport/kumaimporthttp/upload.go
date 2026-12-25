package kumaimporthttp

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"peekaping/internal/httpx"
)

// upload is a file that was received, in the temporary directory. It holds the secrets of the
// Kuma install, so only this process's user can read it, and remove has to follow.
type upload struct{ path string }

func (u *upload) remove() error { return os.Remove(u.path) }

// uploadPattern names the files of the uploads
const uploadPattern = "peekaping-kuma-*.db"

// staleAfter is past the longest upload and its import, so that a file this old is of a process that
// ended before it could delete it
const staleAfter = 2 * uploadTotal

// removeStale deletes the uploads that a process left behind when it was killed. Another process of
// the install can be using the same directory, so a newer file stays.
func removeStale(now time.Time) error {
	left, err := filepath.Glob(filepath.Join(os.TempDir(), uploadPattern))
	if err != nil {
		return err
	}
	for _, path := range left {
		info, statErr := os.Lstat(path)
		if statErr != nil || now.Sub(info.ModTime()) < staleAfter {
			continue
		}
		if removeErr := os.Remove(path); !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}
	return err
}

// receive stores the body in a temporary file. A body that can't be read is an answer to the client
// (httpx.ResponseError), and a file that can't be written an error of this server.
func receive(body io.Reader) (_ *upload, err error) {
	file, err := os.CreateTemp("", uploadPattern)
	if err != nil {
		return nil, fmt.Errorf("make the temporary file of the upload: %w", err)
	}
	u := &upload{path: file.Name()}
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("store the upload: %w", closeErr)
		}
		if err != nil {
			err = errors.Join(err, u.remove())
		}
	}()
	source := &bodyReader{body: body}
	if _, err := io.Copy(file, source); err != nil {
		if source.err != nil {
			return nil, unreadable(source.err)
		}
		return nil, fmt.Errorf("store the upload: %w", err)
	}
	return u, nil
}

// bodyReader remembers the error of the body, to tell it from one of the file it is copied to
type bodyReader struct {
	body io.Reader
	err  error
}

func (b *bodyReader) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if err != nil && err != io.EOF {
		b.err = err
	}
	return n, err
}

// unreadable is the answer to a body that ended early
func unreadable(err error) error {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return httpx.Fail(http.StatusRequestEntityTooLarge, httpx.ErrorBody{Message: "request body too large"})
	case errors.Is(err, os.ErrDeadlineExceeded):
		return httpx.Fail(http.StatusRequestTimeout, httpx.ErrorBody{Message: "The upload took too long"})
	}
	return httpx.Fail(http.StatusBadRequest, httpx.ErrorBody{Message: "The upload was cut off"})
}
