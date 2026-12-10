package main

// Corrections in code for what small language models get wrong about a question.

import (
	"regexp"
	"strings"
	"time"
)

var (
	fillerWords = map[string]bool{"show": true, "shows": true, "something": true, "anything": true, "watch": true, "tv": true,
		"on": true, "today": true, "tonight": true, "tomorrow": true, "morning": true, "afternoon": true, "evening": true,
		"night": true, "weekend": true, "program": true, "programs": true, "channel": true, "good": true, "new": true}
	dayWords  = regexp.MustCompile(`(?i)\b(today|tonight|tomorrow|weekend|week|monday|tuesday|wednesday|thursday|friday|saturday|sunday|mon|tue|wed|thu|fri|sat|sun)\b`)
	timeWords = regexp.MustCompile(`(?i)\b(tonight|morning|afternoon|evening|night|late|noon|midnight|after|before|prime ?time|\d{1,2} ?(am|pm|o'?clock))\b`)
)

// tidy corrects what small models often add: filler words, a category given as a word,
// and a day or time the question never mentioned.
func (f filters) tidy(q string, kinds []string) filters {
	var words []string
	for _, w := range f.Words {
		if fillerWords[w] {
			continue
		}
		if k := kindOf(w, kinds); k != "" {
			if !hasAny(f.Kinds, k) {
				f.Kinds = append(f.Kinds, k)
			}
			continue
		}
		words = append(words, w)
	}
	f.Words = words
	var real []string
	for _, k := range f.Kinds {
		if hasAny(kinds, k) {
			real = append(real, k)
		}
	}
	f.Kinds = real
	if !dayWords.MatchString(q) {
		f.Days = nil
	}
	if !timeWords.MatchString(q) {
		f.FromHour, f.ToHour = 0, 0
	}
	if f.FromHour == 0 && f.ToHour == 24 {
		f.ToHour = 0
	}
	return f
}

// kindOf finds the category a word names ("movie" or "movies" for Movies), or "".
func kindOf(w string, kinds []string) string {
	for _, k := range kinds {
		lk := strings.ToLower(k)
		if w == lk || w+"s" == lk || w == lk+"s" || (lk == "kids" && (w == "children" || w == "kid")) {
			return k
		}
	}
	return ""
}

var weekdays = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

// daysIn works out the days a question names, counted from today; the model only guesses.
// With no day word it keeps what it was given (tidy has already dropped unasked days).
func daysIn(q string, now time.Time, given []int) []int {
	q = strings.ToLower(q)
	var days []int
	add := func(d int) {
		for _, x := range days {
			if x == d {
				return
			}
		}
		days = append(days, d)
	}
	if strings.Contains(q, "today") || strings.Contains(q, "tonight") {
		add(0)
	}
	if strings.Contains(q, "tomorrow") {
		add(1)
	}
	for i, name := range weekdays {
		if strings.Contains(q, name) {
			add((i - int(now.Weekday()) + 7) % 7)
		}
	}
	if strings.Contains(q, "weekend") {
		for _, wd := range []int{6, 0} { // Saturday, Sunday (today counts when it is one)
			add((wd - int(now.Weekday()) + 7) % 7)
		}
	}
	if len(days) == 0 {
		return given
	}
	return days
}
