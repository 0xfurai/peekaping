package kumaimport

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// jsonQueryConfig is the config of an HTTP monitor that reads a value of the response. Kuma finds
// it with a JSONata expression and Peekaping with a gjson path, so only an expression that just
// names a value comes over.
func jsonQueryConfig(b *monitorBuild) {
	httpConfig(b)
	steps, ok := jsonataSteps(b.r.text("json_path"))
	if !ok {
		b.fail(unreadablePath)
		return
	}
	path := gjsonPath(steps)
	operator, expected := b.operator(), b.r.text("expected_value")
	// without a path Peekaping compares the whole response, which it can only for equality
	if path == "" && operator != "==" && operator != "!=" && operator != "contains" {
		path = "@this"
	}
	if operator == "contains" {
		b.changed("json_path_operator", operator, "=~")
		operator, expected = "=~", regexp.QuoteMeta(expected)
	}
	b.config["json_query"], b.config["json_condition"], b.config["expected_value"] = path, operator, expected
	if b.r.flag("retry_only_on_status_code_failure") && b.out.MaxRetries > 0 {
		b.dropped("retry_only_on_status_code_failure", "true")
	}
}

const unreadablePath = "json_path is an expression Peekaping can't read"

// operator is the comparison of a JSON query
func (b *monitorBuild) operator() string {
	if operator := b.r.text("json_path_operator"); operator != "" {
		return operator
	}
	b.changed("json_path_operator", "", "==")
	return "=="
}

// pathStep is a field or an index of a path
type pathStep struct {
	name  string
	index bool
}

const (
	jsonataName = "(?:`[^`]+`|[\\p{L}_][\\p{L}\\p{N}_]*)"
	indexes     = `(?:\[\d+\])*`
)

var (
	plainPath = regexp.MustCompile(`^(?:\$|` + jsonataName + `)` + indexes + `(?:\.` + jsonataName + indexes + `)*$`)
	pathPart  = regexp.MustCompile("`[^`]+`|\\[\\d+\\]|\\$|[\\p{L}_][\\p{L}\\p{N}_]*")
)

// jsonataSteps are the steps of an expression that only names a value, such as $.items[0].state,
// and false for any other. None is the whole response.
func jsonataSteps(expression string) ([]pathStep, bool) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return nil, true
	}
	if !plainPath.MatchString(expression) {
		return nil, false
	}
	parts := pathPart.FindAllString(expression, -1)
	// these words are values in JSONata, not names
	if slices.Contains([]string{"true", "false", "null"}, parts[0]) {
		return nil, false
	}
	if parts[0] == "$" {
		parts = parts[1:]
	}
	steps := []pathStep{}
	for _, part := range parts {
		if strings.HasPrefix(part, "[") {
			steps = append(steps, pathStep{strings.Trim(part, "[]"), true})
		} else {
			steps = append(steps, pathStep{strings.Trim(part, "`"), false})
		}
	}
	return steps, true
}

// gjsonPath writes the steps as gjson reads them: what isn't a letter, digit or _ is escaped
func gjsonPath(steps []pathStep) string {
	names := make([]string, len(steps))
	for i, step := range steps {
		var name strings.Builder
		for _, r := range step.name {
			if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				name.WriteByte('\\')
			}
			name.WriteRune(r)
		}
		names[i] = name.String()
	}
	return strings.Join(names, ".")
}

// fieldPath writes the steps as Peekaping's MongoDB check reads them, which follows names only
func fieldPath(steps []pathStep) (string, bool) {
	path := "$"
	for _, step := range steps {
		if step.index || strings.ContainsAny(step.name, `.\`) {
			return "", false
		}
		path += "." + step.name
	}
	return path, true
}
