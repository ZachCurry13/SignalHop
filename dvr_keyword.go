package main

import "strings"

// keywordMatch says whether a keyword rule wants a show: its words appear in the
// title or episode title (sports games name the teams there, e.g. "Vikings at Bears").
func keywordMatch(r *rule, s show) bool {
	if r.SportsOnly && !contains(s.Filter, "Sports") {
		return false
	}
	w := strings.ToLower(r.Title)
	return w != "" && (strings.Contains(strings.ToLower(s.Title), w) || strings.Contains(strings.ToLower(s.EpisodeTitle), w))
}
