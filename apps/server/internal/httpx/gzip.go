package httpx

import (
	"net/http"
	"strconv"
	"strings"
)

// AcceptsGzip reports whether the request's Accept-Encoding names gzip, with a quality above zero
func AcceptsGzip(header http.Header) bool {
	for _, value := range header.Values("Accept-Encoding") {
		for _, coding := range strings.Split(value, ",") {
			name, params, _ := strings.Cut(strings.TrimSpace(coding), ";")
			if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
				continue
			}
			for _, param := range strings.Split(params, ";") {
				key, quality, _ := strings.Cut(strings.TrimSpace(param), "=")
				if !strings.EqualFold(strings.TrimSpace(key), "q") {
					continue
				}
				if q, err := strconv.ParseFloat(strings.TrimSpace(quality), 64); err == nil && q <= 0 {
					return false
				}
			}
			return true
		}
	}
	return false
}
