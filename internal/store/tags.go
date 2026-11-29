package store

import "strings"

const (
	maxTags   = 20
	maxTagLen = 30 // runes
)

// CleanTags trims tags, drops a leading '#', commas and empty ones, keeps the
// first spelling of tags that differ only in case, and caps their number and
// length. nil stays nil, so sessions without tags keep no empty list.
func CleanTags(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "#"))
		t = strings.Join(strings.Fields(strings.ReplaceAll(t, ",", " ")), "-")
		t = clip(t, maxTagLen)
		key := strings.ToLower(t)
		if t == "" || seen[key] || len(out) >= maxTags {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out
}

// withTags adds and removes tags (removing ignores case).
func withTags(have, add, remove []string) []string {
	drop := map[string]bool{}
	for _, t := range CleanTags(remove) {
		drop[strings.ToLower(t)] = true
	}
	var out []string
	for _, t := range append(append([]string(nil), have...), CleanTags(add)...) {
		if !drop[strings.ToLower(t)] {
			out = append(out, t)
		}
	}
	return CleanTags(out)
}
