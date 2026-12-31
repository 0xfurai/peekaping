package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// The actions of a browser step. The ones that start with expect_ are tests: they change nothing.
const (
	browserClick           = "click"
	browserFill            = "fill"
	browserExpectText      = "expect_text"
	browserExpectNoText    = "expect_no_text"
	browserExpectElement   = "expect_element"
	browserExpectNoElement = "expect_no_element"
	browserExpectURL       = "expect_url"
	browserExpectScript    = "expect_script"
)

// BrowserStep is something a browser check does on the page once it has loaded, or a test of what the
// page shows. A step waits for what it needs until the check's timeout.
type BrowserStep struct {
	Action string `json:"action" validate:"required,oneof=click fill expect_text expect_no_text expect_element expect_no_element expect_url expect_script" example:"click"`
	// Selector is a CSS selector, or text= and the text of the element. A text test may leave it out,
	// and is then of the whole page.
	Selector string `json:"selector,omitempty" validate:"max=1000" example:"text=Sign in"`
	// Value is what to type into a field, the text to look for or the JavaScript expression to test
	Value string `json:"value,omitempty" validate:"max=5000"`
}

// validate checks that the step has the fields its action needs
func (step *BrowserStep) validate() error {
	needsSelector, needsValue := false, false
	switch step.Action {
	case browserClick, browserFill, browserExpectElement, browserExpectNoElement:
		needsSelector = true
	default:
		needsValue = true
	}
	if needsSelector && strings.TrimSpace(strings.TrimPrefix(step.Selector, "text=")) == "" {
		return errors.New("a selector is required")
	}
	if needsValue && strings.TrimSpace(step.Value) == "" {
		return errors.New("a value is required")
	}
	return nil
}

// String names the step in a message. It leaves out what is typed into a field, which can be a password.
func (step *BrowserStep) String() string {
	selector, value := quoteShort(step.Selector), quoteShort(step.Value)
	where := ""
	if step.Selector != "" {
		where = " in " + selector
	}
	switch step.Action {
	case browserClick:
		return "click " + selector
	case browserFill:
		return "fill in " + selector
	case browserExpectText:
		return "expect the text " + value + where
	case browserExpectNoText:
		return "expect no text " + value + where
	case browserExpectElement:
		return "expect the element " + selector
	case browserExpectNoElement:
		return "expect no element " + selector
	case browserExpectURL:
		return "expect the address to contain " + value
	default:
		return "expect the JavaScript " + value
	}
}

// quoteShort quotes the start of a text for a message
func quoteShort(text string) string {
	const most = 100
	if runes := []rune(text); len(runes) > most {
		text = string(runes[:most]) + "…"
	}
	return `"` + text + `"`
}

// browserStepScript tries a step on the page. It answers with done, or with why the step can't be done
// or doesn't hold yet. For a click it only finds the place, which then gets a real mouse click.
const browserStepScript = `(({ action, selector = "", value = "" }) => {
	const body = document.body;
	if (!body) return { why: "the page is empty" };
	const visible = (e) => {
		const box = e.getBoundingClientRect();
		return e.checkVisibility({ visibilityProperty: true, checkVisibilityCSS: true }) && box.width > 0 && box.height > 0;
	};
	const flat = (text) => text.replace(/\s+/g, " ").trim().toLowerCase();
	const byText = (text) => {
		const buttons = "input[type=submit], input[type=button]";
		const own = (e) => flat(e.matches(buttons) ? e.value : e.innerText ?? e.textContent);
		// The deepest shown elements with the text. An element that isn't displayed has an innerText too.
		const deepest = (e) => {
			if (!own(e).includes(text)) return [];
			const inside = [...e.children].flatMap(deepest);
			return inside.length || !visible(e) ? inside : [e];
		};
		const found = [...deepest(body), ...[...body.querySelectorAll(buttons)].flatMap(deepest)];
		return found.find((e) => own(e) === text) ?? found[0];
	};
	const find = () => selector.startsWith("text=")
		? byText(flat(selector.slice(5)))
		: [...document.querySelectorAll(selector)].find(visible);
	const shows = () => {
		if (selector) {
			const element = find();
			return !!element && (element.innerText ?? element.textContent).includes(value);
		}
		// The innerText of a body that isn't displayed is all of its text
		return [document.documentElement, body].every((e) => getComputedStyle(e).display !== "none") &&
			body.innerText.includes(value);
	};
	const check = (holds, why) => (holds ? { done: true } : { why });

	try {
		switch (action) {
			case "expect_text": return check(shows(), "it is not shown");
			case "expect_no_text": return check(!shows(), "it is shown");
			case "expect_element": return check(find(), "it is not shown");
			case "expect_no_element": return check(!find(), "it is shown");
			case "expect_url": return check(location.href.includes(value), "the address is another one");
		}
		const element = find();
		if (!element) return { why: "no such element is shown" };
		if (element.matches(":disabled")) return { why: "the element is disabled" };

		if (action === "click") {
			element.scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
			const box = element.getClientRects()[0];
			const x = box.x + box.width / 2, y = box.y + box.height / 2;
			const hit = document.elementFromPoint(x, y);
			// A click on a part of a button that lets clicks through goes to the button
			const takes = element.contains(hit) || hit?.closest("a, button, label, [role=button]")?.contains(element);
			return takes ? { done: true, x, y } : { why: "another element covers it" };
		}

		element.focus();
		if (element.isContentEditable) {
			element.textContent = value;
		} else if (element.matches("select")) {
			const option = [...element.options].find((o) => o.value === value || flat(o.text) === flat(value));
			if (!option) return { why: "the field has no such option" };
			element.value = option.value;
		} else if (element.matches("textarea, input:not([type=checkbox], [type=radio], [type=file], [type=submit], [type=button])")) {
			if (element.readOnly) return { why: "the field is read-only" };
			// The setter of the class: a framework such as React puts its own on the element, and would
			// take the change for one it made itself
			const proto = element.matches("textarea") ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
			Object.getOwnPropertyDescriptor(proto, "value").set.call(element, value);
			if (value && !element.value) return { why: "the field does not take that value" };
		} else {
			return { why: "the element is not a field" };
		}
		element.dispatchEvent(new InputEvent("input", { bubbles: true }));
		element.dispatchEvent(new Event("change", { bubbles: true }));
		return { done: true };
	} catch (error) {
		if (error.name === "SyntaxError") return { invalid: true };
		// Not what it threw: that can quote a value that was typed, which can be a password
		return { why: "a script of the page got in the way" };
	}
})(%s)`

// pageLeft is why nothing can be tried on a page that is being left
const pageLeft = "the page is on its way to another one"

// attempt is how a try at something on the page went: it is done, or why it isn't yet
type attempt struct {
	Done bool    `json:"done"`
	Why  string  `json:"why"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	// Invalid says that the selector is not one, so that trying again is no use
	Invalid bool `json:"invalid"`
	// Thrown is the error that the JavaScript of a step threw
	Thrown string `json:"-"`
}

// try tries the step once. A test that held on a page that gave way to another one meanwhile isn't
// done: the other one has a status of its own.
func (p *browserPage) try(step *BrowserStep) (attempt, error) {
	document := p.document
	tried, err := p.tryOnce(step)
	if step.Action == browserClick && err == nil && tried.Done {
		return tried, p.click(tried.X, tried.Y)
	}
	if strings.HasPrefix(step.Action, "expect_") && (p.leaving || p.document != document) {
		return attempt{Why: pageLeft}, err
	}
	return tried, err
}

func (p *browserPage) tryOnce(step *BrowserStep) (attempt, error) {
	if step.Action == browserExpectScript {
		return p.tryScript(step.Value)
	}
	quoted, err := json.Marshal(step)
	if err != nil {
		return attempt{}, err
	}
	answer, err := p.evaluate("Runtime.evaluate", map[string]any{
		"expression": fmt.Sprintf(browserStepScript, quoted), "returnByValue": true,
	})
	switch {
	case err != nil || answer == nil:
		return attempt{Why: pageLeft}, err
	case answer.Exception != nil:
		return attempt{Why: "a script of the page got in the way"}, nil
	}
	var tried attempt
	if err := json.Unmarshal(answer.Result.Value, &tried); err != nil {
		return tried, fmt.Errorf("the page gave an answer that can't be read: %w", err)
	}
	if tried.Invalid {
		return tried, fmt.Errorf("%s is not a valid CSS selector", quoteShort(step.Selector))
	}
	return tried, nil
}

// tryScript tests whether a JavaScript expression is true, or resolves to something true. It runs in
// the page, with what the page's own scripts can do, and nothing of it runs in this process.
func (p *browserPage) tryScript(expression string) (attempt, error) {
	// replMode takes an await, and the same declaration again on the next try
	answer, err := p.evaluate("Runtime.evaluate", map[string]any{"expression": expression, "replMode": true})
	if err == nil && answer != nil && answer.Result.Subtype == "promise" {
		answer, err = p.evaluate("Runtime.awaitPromise", map[string]any{"promiseObjectId": answer.Result.ObjectID})
	}
	switch {
	case err != nil || answer == nil:
		return attempt{Why: pageLeft}, err
	case answer.Exception != nil:
		return attempt{Thrown: answer.thrown()}, nil
	}
	return attempt{Done: answer.truthy(), Why: "it is not true"}, nil
}

// browserAnswer is what a script in the page came to
type browserAnswer struct {
	Result struct {
		Type           string          `json:"type"`
		Subtype        string          `json:"subtype"`
		Value          json.RawMessage `json:"value"`
		Unserializable string          `json:"unserializableValue"` // such as NaN, -0 and 0n
		ObjectID       string          `json:"objectId"`
	} `json:"result"`
	Exception *struct {
		Text      string `json:"text"`
		Exception struct {
			Description string `json:"description"`
		} `json:"exception"`
	} `json:"exceptionDetails"`
}

// truthy reports whether JavaScript takes the answer for true
func (a *browserAnswer) truthy() bool {
	switch a.Result.Unserializable {
	case "NaN", "-0", "0n":
		return false
	}
	switch string(a.Result.Value) {
	case "false", "0", `""`, "null":
		return false
	}
	return a.Result.Type != "undefined"
}

// thrown is the error that the script threw
func (a *browserAnswer) thrown() string {
	if a.Exception.Exception.Description == "" {
		return a.Exception.Text
	}
	return a.Exception.Exception.Description
}

// evaluate has the browser run a script in the page. The answer is nil when the page went to another
// one meanwhile.
func (p *browserPage) evaluate(method string, params map[string]any) (*browserAnswer, error) {
	var answer browserAnswer
	err := p.call(method, params, &answer)
	var refused *browserRefusal
	if errors.As(err, &refused) {
		return nil, nil
	}
	return &answer, err
}

// click clicks at a place of the page, as a mouse does
func (p *browserPage) click(x, y float64) error {
	for _, event := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := map[string]any{"type": event, "x": x, "y": y}
		if event != "mouseMoved" {
			params["button"], params["clickCount"] = "left", 1
		}
		err := p.call("Input.dispatchMouseEvent", params, nil)
		var refused *browserRefusal
		if errors.As(err, &refused) {
			// The page went to another one because of the click
			return nil
		}
		if err != nil {
			return err
		}
	}
	// The page starts to load another one in a task of its own, such as for a form. Once a later task has
	// run, the browser has told of it, and the next step waits for that page.
	_, err := p.evaluate("Runtime.evaluate", map[string]any{
		"expression": "new Promise((done) => setTimeout(done))", "awaitPromise": true,
	})
	return err
}

// runSteps runs the steps of a check in order on a page that has loaded, and returns the status of the
// page they end on
func (c *browserCheck) runSteps(ctx context.Context, status int) (int, error) {
	for i := range c.cfg.Steps {
		step := &c.cfg.Steps[i]
		why := "it did not finish in time"
		var pageErr *browserPageError
		var err error
		status, err = c.until(ctx, func() (bool, error) {
			tried, err := c.page.try(step)
			if err == nil && !tried.Done {
				why = c.whyNot(tried)
			}
			return tried.Done, err
		})
		switch {
		case err == nil:
			continue
		case errors.As(err, &pageErr):
			return status, fmt.Errorf("at step %d, %w", i+1, err)
		case ctx.Err() != nil:
			err = errors.New(why)
		}
		return status, fmt.Errorf("step %d failed: %s: %w", i+1, step, err)
	}
	return status, nil
}

// whyNot is why a try didn't make it. An error can quote what the steps typed, which can be a password,
// so that is taken out before the error is cut to its first line.
func (c *browserCheck) whyNot(tried attempt) string {
	if tried.Thrown == "" {
		return tried.Why
	}
	thrown := tried.Thrown
	for _, step := range c.cfg.Steps {
		if step.Action == browserFill && step.Value != "" {
			thrown = strings.ReplaceAll(thrown, step.Value, "…")
		}
	}
	line, _, _ := strings.Cut(thrown, "\n")
	return "it threw " + quoteShort(line)
}
