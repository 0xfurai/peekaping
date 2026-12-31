package executor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"peekaping/internal/modules/shared"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// stepsSite is a shop with a form to sign in and pages that make a step wait or fail
func stepsSite(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	html := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<!doctype html><title>Shop</title><body>" + body))
		})
	}
	html("/", `<form action="/login" method="post">
		<input name="user"><input name="password" type="password"><button><span style="pointer-events:none">Sign <b>in</b></span></button></form>
		<p style="display:none">Hidden text</p><div id="ad">Advert</div><a href="/broken">Broken link</a>
		<button onclick="this.after('Bought')">Buy<span hidden>Buy</span> <b>it</b><span hidden>today</span> now</button><a href="/slow-failure">Slow link</a><a href="/nothing">Stay</a>
		<form action="/slow-failure"><input type="submit" value="Slow form"></form>`)
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.FormValue("user") != "ann" || r.FormValue("password") != "hush" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("<!doctype html><body><h1>Welcome ann</h1>"))
	})
	mux.HandleFunc("/broken", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	mux.HandleFunc("/slow-failure", func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Second)
		w.WriteHeader(http.StatusInternalServerError)
	})
	mux.HandleFunc("/nothing", func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Second)
		w.WriteHeader(http.StatusNoContent)
	})
	html("/telling", `<input><script>
		Object.defineProperty(HTMLInputElement.prototype, "value", { get() { return "" }, set(value) { throw new Error("no " + value) } })</script>`)
	html("/telling-later", `<input><script>
		Element.prototype.scrollIntoView = () => { throw new Error("no " + document.querySelector("input").value) }</script>`)
	html("/app", `<div style="height:3000px"></div>
		<select id="size"><option value="s">Small</option><option value="l">Large</option></select>
		<input id="count" type="number"><input id="off" disabled><input id="fixed" readonly><input id="tick" type="checkbox">
		<div id="note" contenteditable></div><button id="add" disabled>Add</button><p id="out"></p>
		<div style="position:relative"><button id="under">Under</button><div style="position:absolute;inset:0"></div></div>
		<script>
			const out = document.getElementById("out"), add = document.getElementById("add");
			let clicks = 0, trusted = true;
			setTimeout(() => { add.disabled = false }, 500);
			add.addEventListener("click", (e) => { clicks++; trusted &&= e.isTrusted; setTimeout(() => {
				out.textContent = [clicks, trusted, size.value, count.value, note.textContent, tick.checked, changes].join(" ") }, 300) });
			let changes = 0; size.addEventListener("change", () => changes++);
		</script>`)
	html("/alert", `<button onclick="alert('stop'); document.body.append('Closed')">Ask</button>`)
	html("/elsewhere", `<a id="go" href="#">Go</a><script>go.href = "http://localhost:" + location.port + "/app"</script>`)
	site := httptest.NewServer(mux)
	t.Cleanup(site.Close)
	return site
}

func TestBrowserExecutor_RunsTheStepsOfACheck(t *testing.T) {
	endpoint := startBrowser(t)
	site := stepsSite(t)
	type steps = []BrowserStep
	signIn := func(password string) steps {
		return steps{
			{Action: "fill", Selector: "[name=user]", Value: "ann"},
			{Action: "fill", Selector: "[name=password]", Value: password},
			{Action: "click", Selector: "text=sign in"},
		}
	}
	for _, tc := range []struct {
		name, path string
		steps      steps
		up         bool
		message    string
	}{
		{name: "signing in", steps: append(signIn("hush"), steps{
			{Action: "expect_text", Selector: "h1", Value: "Welcome ann"}, {Action: "expect_url", Value: "/login"}, {Action: "expect_no_element", Selector: "form"},
		}...), up: true, message: "200 - page loaded, steps passed: 6"},
		{name: "signing in with a wrong password", steps: append(signIn("wrong-secret"), BrowserStep{Action: "expect_text", Value: "Welcome"}),
			message: "at step 4, the page loaded with status: 401"},
		{name: "tests of a page", steps: steps{
			{Action: "expect_text", Value: "Advert"}, {Action: "expect_no_text", Value: "Hidden text"}, {Action: "expect_element", Selector: "#ad"},
			{Action: "expect_element", Selector: "text=Advert"}, {Action: "expect_no_element", Selector: "text=Hidden text"}, {Action: "expect_no_text", Selector: "#ad", Value: "Sign"},
			{Action: "expect_script", Value: `document.title === "Shop"; // the title`},
			{Action: "expect_script", Value: `fetch("/app").then((r) => r.ok)`},
			{Action: "expect_script", Value: "const answer = await fetch('/app');\nanswer.ok"},
			{Action: "expect_script", Value: "document.querySelector('#ad')"},
		}, up: true, message: "steps passed: 10"},
		{name: "every kind of field", path: "/app", steps: steps{
			{Action: "fill", Selector: "#size", Value: "Large"}, {Action: "fill", Selector: "#count", Value: "3"}, {Action: "fill", Selector: "#note", Value: "hi"},
			{Action: "click", Selector: "#tick"}, {Action: "click", Selector: "#add"}, {Action: "expect_text", Selector: "#out", Value: "1 true l 3 hi true 1"},
		}, up: true},
		{name: "a button that opens an alert", path: "/alert", steps: steps{{Action: "click", Selector: "button"}, {Action: "expect_text", Value: "Closed"}}, up: true},
		{name: "a link to another host", path: "/elsewhere", steps: steps{{Action: "click", Selector: "#go"}, {Action: "expect_url", Value: "/app"}, {Action: "click", Selector: "#add"}, {Action: "expect_text", Value: "1 true"}}, up: true},
		{name: "a link to a page that fails", steps: steps{{Action: "click", Selector: "text=Broken link"}, {Action: "expect_text", Value: "x"}}, message: "at step 2, the page loaded with status: 500"},
		{name: "a link to a slow page that fails", steps: steps{{Action: "click", Selector: "text=Slow link"}, {Action: "expect_no_element", Selector: "#error"}},
			message: "at step 2, the page loaded with status: 500"},
		{name: "a form that leads to a slow page that fails", steps: steps{{Action: "click", Selector: "text=Slow form"}, {Action: "expect_text", Value: "Advert"}},
			message: "at step 2, the page loaded with status: 500"},
		{name: "a link that leads nowhere", steps: steps{{Action: "click", Selector: "text=Stay"}, {Action: "expect_text", Value: "Advert"}}, up: true},
		{name: "a button that also has its text hidden", steps: steps{{Action: "click", Selector: "text=Buy it now"}, {Action: "expect_text", Value: "Bought"}}, up: true},
		{name: "a page that tells what is typed", path: "/telling", steps: steps{{Action: "fill", Selector: "input", Value: "wrong-secret"}}, message: "a script of the page got in the way"},
		{name: "a script that tells what was typed", steps: steps{{Action: "fill", Selector: "[name=user]", Value: "wrong-secret"},
			{Action: "expect_script", Value: `(() => { throw new Error("no " + document.querySelector("[name=user]").value + " here") })()`}}, message: `it threw "Error: no … here"`},
		{name: "a page that tells what was typed at a later step", path: "/telling-later", steps: steps{{Action: "fill", Selector: "input", Value: "wrong-secret"}, {Action: "click", Selector: "input"}},
			message: "a script of the page got in the way"},
		{name: "text that isn't there", steps: steps{{Action: "expect_text", Value: "Advert"}, {Action: "expect_text", Value: "Sold out"}}, message: `step 2 failed: expect the text "Sold out": it is not shown`},
		{name: "text that is there", steps: steps{{Action: "expect_no_text", Selector: "#ad", Value: "Advert"}}, message: `step 1 failed: expect no text "Advert" in "#ad": it is shown`},
		{name: "an element that isn't there", steps: steps{{Action: "click", Selector: "#buy"}}, message: `step 1 failed: click "#buy": no such element is shown`},
		{name: "an element that is there", steps: steps{{Action: "expect_no_element", Selector: "#ad"}}, message: "it is shown"},
		{name: "an address that is another one", steps: steps{{Action: "expect_url", Value: "/cart"}}, message: `expect the address to contain "/cart"`},
		{name: "an element under another", path: "/app", steps: steps{{Action: "click", Selector: "#under"}}, message: "another element covers it"},
		{name: "a field that is disabled", path: "/app", steps: steps{{Action: "fill", Selector: "#off", Value: "wrong-secret"}}, message: `fill in "#off": the element is disabled`},
		{name: "a field that is read-only", path: "/app", steps: steps{{Action: "fill", Selector: "#fixed", Value: "wrong-secret"}}, message: "the field is read-only"},
		{name: "a field that takes numbers", path: "/app", steps: steps{{Action: "fill", Selector: "#count", Value: "wrong-secret"}}, message: "does not take that value"},
		{name: "an option that isn't there", path: "/app", steps: steps{{Action: "fill", Selector: "#size", Value: "wrong-secret"}}, message: "no such option"},
		{name: "something that isn't a field", steps: steps{{Action: "fill", Selector: "#ad", Value: "wrong-secret"}}, message: "the element is not a field"},
		{name: "a selector that isn't one", steps: steps{{Action: "click", Selector: "##"}}, message: `"##" is not a valid CSS selector`},
		{name: "a script that is false", steps: steps{{Action: "expect_script", Value: "1 > 2"}}, message: `expect the JavaScript "1 > 2": it is not true`},
		{name: "a script that finds nothing", steps: steps{{Action: "expect_script", Value: "document.querySelector('#buy')"}}, message: "it is not true"},
		{name: "a script that comes to undefined", steps: steps{{Action: "expect_script", Value: "window.nothing"}}, message: "it is not true"},
		{name: "a script that comes to NaN", steps: steps{{Action: "expect_script", Value: "0 / 0"}}, message: "it is not true"},
		{name: "a script that throws", steps: steps{{Action: "expect_script", Value: "missing.value"}}, message: "ReferenceError: missing is not defined"},
		{name: "a script that isn't one", steps: steps{{Action: "expect_script", Value: "1 +"}}, message: "SyntaxError"},
		{name: "a script that never ends", steps: steps{{Action: "expect_script", Value: "(() => { for (;;); })()"}}, message: "it did not finish in time"},
		{name: "a script that never settles", steps: steps{{Action: "expect_script", Value: "new Promise(() => {})"}}, message: "it did not finish in time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			core, logs := observer.New(zap.DebugLevel)
			executor := NewBrowserExecutor(zap.New(core).Sugar(), BrowserSettings{URL: endpoint})
			monitor := browserMonitor(t, BrowserConfig{Url: site.URL + tc.path, Steps: tc.steps})
			require.NoError(t, executor.Validate(monitor.Config))
			if !tc.up {
				monitor.Timeout = 5
			}

			result := executor.Execute(context.Background(), monitor, nil)

			assert.Equal(t, tc.up, result.Status == shared.MonitorStatusUp, result.Message)
			assert.Contains(t, result.Message, tc.message)
			assert.NotContains(t, result.Message, "wrong-secret", "what is typed into a field can be a password")
			for _, entry := range logs.All() {
				assert.NotContains(t, entry.Message, "wrong-secret")
			}
		})
	}
}

func TestBrowserExecutor_ValidatesTheSteps(t *testing.T) {
	executor := newBrowserExecutor("")
	validate := func(steps ...BrowserStep) error {
		config, err := json.Marshal(BrowserConfig{Url: "https://example.com", AcceptedStatusCodes: []string{"2XX"}, Steps: steps})
		require.NoError(t, err)
		return executor.Validate(string(config))
	}
	click := BrowserStep{Action: "click", Selector: "#a"}

	assert.NoError(t, validate(click, BrowserStep{Action: "fill", Selector: "#a"}), "a fill without a value empties the field")
	assert.NoError(t, validate(BrowserStep{Action: "expect_text", Value: "a"}))
	assert.ErrorContains(t, validate(click, BrowserStep{Action: "click"}), "step 2: a selector is required")
	assert.ErrorContains(t, validate(BrowserStep{Action: "click", Selector: "text= "}), "a selector is required")
	assert.ErrorContains(t, validate(BrowserStep{Action: "expect_text", Selector: "#a"}), "a value is required")
	assert.Error(t, validate(BrowserStep{Action: "hover", Selector: "#a"}))
	assert.Error(t, validate(BrowserStep{Action: "expect_text", Value: strings.Repeat("a", 5001)}))
	assert.Error(t, validate(make([]BrowserStep, 51)...))
}
