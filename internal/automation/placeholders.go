package automation

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Placeholders in commands: {{vlan}} is asked once (snippets) or stored with
// the task, {{session}}, {{host}}, {{user}}, {{date}} and {{time}} are filled
// in for every device.

var placeholderRe = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_-]*)\s*\}\}`)

// Builtin are the placeholders easyTTY fills itself.
var Builtin = []string{"session", "host", "user", "date", "time"}

func isBuiltin(name string) bool {
	for _, b := range Builtin {
		if strings.EqualFold(b, name) {
			return true
		}
	}
	return false
}

// Placeholders lists the placeholders of text that need a value from the
// user (built-ins left out), in order of first appearance.
func Placeholders(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range placeholderRe.FindAllStringSubmatch(text, -1) {
		name := m[1]
		if isBuiltin(name) || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, name)
	}
	return out
}

// BuiltinVars are the values of the built-in placeholders for one device.
func BuiltinVars(session, host, user string, now time.Time) map[string]string {
	return map[string]string{"session": session, "host": host, "user": user,
		"date": now.Format("2006-01-02"), "time": now.Format("15:04")}
}

// Expand fills every placeholder of text from vars (names ignore case). A
// placeholder without a value is an error: a half-filled command must never
// reach a device. Values with a line break are refused for the same reason.
func Expand(text string, vars map[string]string) (string, error) {
	lower := make(map[string]string, len(vars))
	for k, v := range vars {
		lower[strings.ToLower(k)] = v
	}
	var missing []string
	var bad error
	out := placeholderRe.ReplaceAllStringFunc(text, func(m string) string {
		name := placeholderRe.FindStringSubmatch(m)[1]
		v, ok := lower[strings.ToLower(name)]
		if !ok {
			missing = append(missing, name)
			return m
		}
		if strings.ContainsAny(v, "\r\n") {
			bad = fmt.Errorf("Platzhalter {{%s}}: der Wert darf keinen Zeilenumbruch enthalten", name)
		}
		return v
	})
	if bad != nil {
		return "", bad
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return "", fmt.Errorf("Platzhalter ohne Wert: {{%s}}", strings.Join(dedupe(missing), "}}, {{"))
	}
	return out, nil
}

func dedupe(s []string) []string {
	var out []string
	for i, v := range s {
		if i == 0 || !strings.EqualFold(v, s[i-1]) {
			out = append(out, v)
		}
	}
	return out
}

// mergeVars is a copy of base with over on top.
func mergeVars(base, over map[string]string) map[string]string {
	out := make(map[string]string, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}
