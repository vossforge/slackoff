// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"reflect"
	"strings"
	"testing"
)

func TestFrontmatterIsReadAndLeftOutOfTheNote(t *testing.T) {
	fields, body := Front("---\r\ntype: task\r\nProject: \"Shop\"\r\nticket: shop-12\r\ntags: [tea, 'web']\r\naliases:\r\n  - Checkout\r\n  - Pay page\r\n---\r\n# Pay with a card\r\n\r\nThe button moves.\r\n")
	want := map[string]string{"type": "task", "project": "Shop", "ticket": "shop-12", "tags": "tea, web", "aliases": "Checkout, Pay page"}
	if !reflect.DeepEqual(fields, want) {
		t.Errorf("fields %v", fields)
	}
	if !strings.HasPrefix(body, "# Pay with a card") {
		t.Errorf("body %q", body)
	}
	for _, plainNote := range []string{"# Just a note\n", "---\nno end", "--- a rule\n"} {
		if f, b := Front(plainNote); f != nil || b != plainNote {
			t.Errorf("%q: %v %q", plainNote, f, b)
		}
	}
}

func TestTheIndexNamesANoteByItsTitleAndItsHeader(t *testing.T) {
	s := shelf(t, DefaultLimits)
	_, err := s.Add("vault.zip", archive(t,
		entry{name: "tasks/shop-12.md", data: "---\ntype: task\nproject: Shop\nticket: shop-12\nstatus: in progress\n---\n\n# Pay with a card\n\nThe button moves."},
		entry{name: "tasks/named.md", data: "---\ntitle: Named in the header\ntype: note\n---\nFirst line of the text."},
		entry{name: "tasks/bare.md", data: "---\ntype: idea\n---\nOnly a line, no heading."},
		entry{name: "tasks/plain.md", data: "Nothing above this line."},
	), day)
	if err != nil {
		t.Fatal(err)
	}
	index := indexOf(t, s)
	for _, line := range []string{
		"- `vault/tasks/shop-12.md`: Pay with a card (type task · project Shop · key SHOP-12 · status in progress)",
		"- `vault/tasks/named.md`: Named in the header (type note)",
		"- `vault/tasks/bare.md`: Only a line, no heading. (type idea)",
		"- `vault/tasks/plain.md`: Nothing above this line.\n",
	} {
		if !strings.Contains(index, line) {
			t.Errorf("no %q in\n%s", line, index)
		}
	}
	if strings.Contains(index, "type: task") {
		t.Error("the frontmatter's first line stands for a title")
	}
}

func TestTicketKeysAreFoundInText(t *testing.T) {
	got := TicketKeys("claude/shop-12-pay", "Fixes SHOP-12 and GARDEN-3; not 2026-01 or x-1 or 12-34")
	if want := []string{"SHOP-12", "GARDEN-3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
}
