// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package runner

import "testing"

func TestTheLanguageIsToldByTheLetters(t *testing.T) {
	for text, want := range map[string]string{
		"Почему главная стала списком?":               "Russian",
		"Почему в main.go стала список, а не плитки?": "Russian",
		"Чому головна стала списком? Її змінили?":     "Ukrainian",
		"Why did Home become a list?":                 "",
		"Warum ist die Startseite eine Liste?":        "",
		"ホームはなぜ一覧になったの？":                              "Japanese",
		"为什么首页变成了列表？":                                 "Chinese",
		"홈이 왜 목록이 됐나요?":                               "Korean",
		"Fix bug в handler.go and server.go please":   "",
		"": "",
	} {
		if got := Language(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestAnAppNoteAsksForTheOwnersLanguage(t *testing.T) {
	if got := AnswerIn("Russian"); got != "\n\n(This note is from the app, not the owner. Answer the owner in Russian.)" {
		t.Errorf("%q", got)
	}
	if AnswerIn("") != "" {
		t.Error("an unknown language asked for something")
	}
}
