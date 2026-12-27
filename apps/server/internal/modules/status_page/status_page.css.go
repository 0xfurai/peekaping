package status_page

// Custom CSS (PP-419). A member of a workspace writes it and every visitor of the public page runs
// it, on the origin the dashboard is served from. CSS can't run a script, but it can make the
// browser fetch an address, which tells that address who visits and lets it change the page after it
// was saved. So the CSS a page takes loads nothing.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxCustomCSSLength is the most characters the custom CSS of a page has
const MaxCustomCSSLength = 50_000

// InvalidCustomCSSError is custom CSS that no page can have
type InvalidCustomCSSError struct{ Reason string }

func (e *InvalidCustomCSSError) Error() string { return e.Reason }

var (
	cssEscape = regexp.MustCompile(`\\(?:([0-9a-fA-F]{1,6})(?:\r\n|[ \t\r\n\f])?|(\r\n|(?s:.)))`)
	// cssLoads are the constructs that load what they name, whatever they name
	cssLoads = regexp.MustCompile(`(?i)@import|image-set\(|image\(|src\(`)
	cssURL   = regexp.MustCompile(`(?i)url\(`)
	// cssLocalURL is a url() that loads nothing: its content is in it, or in the page
	cssLocalURL = regexp.MustCompile(`(?i)^url\([ \t\r\n\f]*["']?(?:data:|#)`)
)

// CheckCustomCSS refuses CSS that is too long, that could load anything from an address, or that
// could end the style element it is in. It looks for the constructs anywhere, in comments and
// strings too, so that it never has to agree with a browser about where those end.
func CheckCustomCSS(css string) error {
	if utf8.RuneCountInString(css) > MaxCustomCSSLength {
		return &InvalidCustomCSSError{Reason: fmt.Sprintf("custom_css can have at most %d characters", MaxCustomCSSLength)}
	}
	if strings.Contains(css, "</") {
		return &InvalidCustomCSSError{Reason: "custom_css can't contain </"}
	}
	// A browser reads u\72l( as url(
	plain := unescapeCSS(css)
	if found := cssLoads.FindString(plain); found != "" {
		return &InvalidCustomCSSError{Reason: fmt.Sprintf("custom_css can't load anything from another address: remove %s", found)}
	}
	for _, at := range cssURL.FindAllStringIndex(plain, -1) {
		if !cssLocalURL.MatchString(plain[at[0]:]) {
			return &InvalidCustomCSSError{Reason: "custom_css can't load anything from another address: url() takes only a data: URL or a #fragment"}
		}
	}
	return nil
}

// unescapeCSS replaces each CSS escape with the character it stands for. An escaped quote never opens
// or closes a string, so it becomes a character that isn't a quote: url(\"data:x) names the relative
// address "data:x, not a data: URL.
func unescapeCSS(css string) string {
	return cssEscape.ReplaceAllStringFunc(css, func(escape string) string {
		parts := cssEscape.FindStringSubmatch(escape)
		plain := strings.Trim(parts[2], "\r\n\f") // an escaped line break stands for nothing
		if parts[1] != "" {
			code, err := strconv.ParseInt(parts[1], 16, 32)
			if err != nil || code == 0 || !utf8.ValidRune(rune(code)) {
				return string(utf8.RuneError)
			}
			plain = string(rune(code))
		}
		if plain == `"` || plain == "'" {
			return string(utf8.RuneError)
		}
		return plain
	})
}
