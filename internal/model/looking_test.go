// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package model

import "testing"

func TestLookingEmoji(t *testing.T) {
	for e, want := range map[string]bool{
		"eyes": true, ":eyes:": true, "EYES": true, "eyes::skin-tone-2": true, "👀": true, "⏳": true, "⌛": true,
		"hourglass_flowing_sand": true, "mag": true, "👁️": true,
		"white_check_mark": false, "+1": false, "thumbsup": false, "✅": false, "👍": false, "": false, "eyeglasses": false,
	} {
		if got := LookingEmoji(e); got != want {
			t.Errorf("LookingEmoji(%q) = %v, want %v", e, got, want)
		}
	}
}
