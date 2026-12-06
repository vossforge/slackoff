// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import "unicode"

// The app's own follow-up prompts are in English: a re-ask with more tools
// allowed, a request to resolve conflicts, the next step of a task. An
// agent that reads one tends to answer in English too, though the owner
// writes in another language. So such a prompt says which language to
// answer in, told from the letters of the owner's last own message.

// scripts are the alphabets a language can be told by alone. A text in
// Latin letters names none: the general rule about the answer's language
// holds for it.
var scripts = []struct {
	table *unicode.RangeTable
	name  string
}{
	{unicode.Cyrillic, "Russian"},
	{unicode.Greek, "Greek"},
	{unicode.Hebrew, "Hebrew"},
	{unicode.Arabic, "Arabic"},
	{unicode.Hangul, "Korean"},
	{unicode.Hiragana, "Japanese"},
	{unicode.Katakana, "Japanese"},
	{unicode.Han, "Chinese"},
	{unicode.Thai, "Thai"},
	{unicode.Devanagari, "Hindi"},
	{unicode.Armenian, "Armenian"},
	{unicode.Georgian, "Georgian"},
}

// Language is the language a text is written in, when its letters tell:
// most of its letters are of one alphabet other than Latin. Empty when they
// do not.
func Language(text string) string {
	counts := map[string]int{}
	letters := 0
	kana := false
	for _, r := range text {
		if !unicode.IsLetter(r) {
			continue
		}
		letters++
		for _, s := range scripts {
			if unicode.Is(s.table, r) {
				counts[s.name]++
				kana = kana || s.name == "Japanese"
				break
			}
		}
	}
	if kana && counts["Chinese"] > 0 { // Japanese writes with Han letters as well
		counts["Japanese"] += counts["Chinese"]
		delete(counts, "Chinese")
	}
	best, most := "", 0
	for name, n := range counts {
		if n > most || n == most && name < best {
			best, most = name, n
		}
	}
	if most == 0 || 2*most < letters {
		return ""
	}
	if best == "Russian" && ukrainian(text) {
		return "Ukrainian"
	}
	return best
}

func ukrainian(text string) bool {
	for _, r := range text {
		switch r {
		case 'і', 'ї', 'є', 'ґ', 'І', 'Ї', 'Є', 'Ґ':
			return true
		}
	}
	return false
}

// AnswerIn is what the app adds to its own prompt so the agent answers the
// owner in their language; empty when it is not known.
func AnswerIn(language string) string {
	if language == "" {
		return ""
	}
	return "\n\n(This note is from the app, not the owner. Answer the owner in " + language + ".)"
}
