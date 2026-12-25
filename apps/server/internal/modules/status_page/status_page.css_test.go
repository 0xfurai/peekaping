package status_page

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckCustomCSS(t *testing.T) {
	const pixel = "data:image/gif;base64,R0lGODlhAQABAAAAACw="
	for name, css := range map[string]string{
		"nothing":            "",
		"rules":              "body { background: #111; color: rgb(1 2 3) }\n.status-page-title::after { content: '\\2713' }",
		"a media range":      "@media (width < 600px) { h1 { font-size: 1rem } }",
		"a data URL":         ".a { background: url(" + pixel + ") }",
		"a quoted data URL":  `.a { background: URL( "` + pixel + `" ) }`,
		"a fragment":         ".a { filter: url(#blur) }",
		"background-image":   ".a { background-image: linear-gradient(red, blue) }",
		"the longest":        strings.Repeat("é", MaxCustomCSSLength),
		"a trailing slash":   `.a { color: red } \`,
		"an escaped newline": ".a { content: 'one\\\ntwo' }",
		"an escaped quote":   `.a { content: "\"" }`,
	} {
		t.Run("takes "+name, func(t *testing.T) {
			assert.NoError(t, CheckCustomCSS(css))
		})
	}

	for name, css := range map[string]string{
		"an import":                      `@import "https://example.com/a.css";`,
		"an import in capitals":          `@IMPORT url(data:text/css,a);`,
		"an escaped import":              `@\69mport "https://example.com/a.css";`,
		"an import escaped to 6 digits":  `@\000069mport "https://example.com/a.css";`,
		"an import escaped with a space": `@i\6d port "https://example.com/a.css";`,
		"a url":                          ".a { background: url(https://example.com/a.png) }",
		"a quoted url":                   `.a { background: url( 'https://example.com/a.png') }`,
		"a url without a scheme":         ".a { background: url(//example.com/a.png) }",
		"a url of this install":          ".a { background: url(/api/v1/health) }",
		"an escaped url":                 `.a { background: u\72l(https://example.com/a.png) }`,
		"a url escaped by its letter":    `.a { background: \url(https://example.com/a.png) }`,
		"a url after an escape":          `.a { content: "\a url(https://example.com/a.png)" }`,
		"a url after a data URL":         ".a { background: url(" + pixel + "), url(https://example.com/a.png) }",
		"a url behind a comment":         ".a { background: url(/**/data:,https://example.com) }",
		"a url after an escaped newline": ".a { background: url(\"\\\nhttps://example.com/a.png\") }",
		"an escaped double quote":        `.a { background: url(\"data:/../../api/v1/health) }`,
		"an escaped single quote":        `.a { background: url(\'data:/../../api/v1/health) }`,
		"a quote escaped by its number":  `.a { background: url(\22 data:/../../api/v1/health) }`,
		"a font":                         "@font-face { font-family: a; src: url(https://example.com/a.woff2) }",
		"an image set":                   `.a { background: image-set("https://example.com/a.png" 1x) }`,
		"a prefixed image set":           `.a { background: -webkit-image-set("https://example.com/a.png" 1x) }`,
		"an image":                       `.a { background: image("https://example.com/a.png") }`,
		"a src from a variable":          `.a { --b: "https://example.com/a.png"; background: src(var(--b)) }`,
		"a comment that never closes it": `/* \*/ @import "https://example.com/a.css"; /* */`,
		"the end of the style element":   "</style><script>alert(1)</script>",
		"one character too many":         strings.Repeat("é", MaxCustomCSSLength+1),
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			var refused *InvalidCustomCSSError
			assert.ErrorAs(t, CheckCustomCSS(css), &refused)
		})
	}
}
