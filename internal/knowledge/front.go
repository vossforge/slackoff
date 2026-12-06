// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package knowledge

import (
	"io"
	"os"
	"regexp"
	"strings"
)

// keyFields are the names notes apps and people give the field that holds
// a ticket's key.
var keyFields = []string{"key", "ticket", "issue", "jira", "youtrack", "tracker"}

// Front reads the YAML frontmatter at the top of a note: the "name: value"
// lines between two "---" lines. A list, inline ([a, b]) or one item a
// line, is kept as "a, b". Names are in lower case. It returns the fields
// and the note without them; a note without frontmatter comes back whole.
func Front(note string) (map[string]string, string) {
	text := strings.TrimPrefix(strings.ReplaceAll(note, "\r\n", "\n"), "\ufeff")
	if !strings.HasPrefix(text, "---\n") {
		return nil, note
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return nil, note
	}
	head, body := text[4:4+end+1], text[4+end+4:]
	if i := strings.IndexByte(body, '\n'); i >= 0 && strings.TrimSpace(body[:i]) == "" {
		body = body[i+1:]
	} else if strings.TrimSpace(body) == "" {
		body = ""
	}
	fields, last := map[string]string{}, ""
	for _, line := range strings.Split(head, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#"):
		case strings.HasPrefix(trimmed, "- ") && last != "":
			item := unquote(strings.TrimSpace(trimmed[2:]))
			if fields[last] == "" {
				fields[last] = item
			} else {
				fields[last] += ", " + item
			}
		case line[0] != ' ' && line[0] != '\t' && strings.Contains(line, ":"):
			name, value, _ := strings.Cut(line, ":")
			last = strings.ToLower(strings.TrimSpace(name))
			value = strings.TrimSpace(value)
			if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
				var items []string
				for _, it := range strings.Split(value[1:len(value)-1], ",") {
					if it = unquote(strings.TrimSpace(it)); it != "" {
						items = append(items, it)
					}
				}
				value = strings.Join(items, ", ")
			}
			fields[last] = unquote(value)
		}
	}
	return fields, body
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}

// ticketKey is a tracker's key for one ticket: SHOP-12.
var ticketKey = regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9]{1,9}-[0-9]{1,7}\b`)

// TicketKeys finds the tickets' keys named in the texts, in upper case,
// each once.
func TicketKeys(texts ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range texts {
		for _, k := range ticketKey.FindAllString(t, -1) {
			k = strings.ToUpper(k)
			if !seen[k] && strings.ContainsAny(k[:strings.IndexByte(k, '-')], "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

// fieldKey is the ticket's key a note's frontmatter names, in upper case.
func fieldKey(fields map[string]string) string {
	for _, f := range keyFields {
		if v := strings.TrimSpace(fields[f]); v != "" {
			return strings.ToUpper(v)
		}
	}
	return ""
}

// facts are the fields of a note's frontmatter worth seeing in the index.
func facts(fields map[string]string) string {
	var parts []string
	for _, f := range []string{"type", "project"} {
		if v := shortField(fields[f]); v != "" {
			parts = append(parts, f+" "+v)
		}
	}
	if v := shortField(fieldKey(fields)); v != "" {
		parts = append(parts, "key "+v)
	}
	if v := shortField(fields["status"]); v != "" {
		parts = append(parts, "status "+v)
	}
	return strings.Join(parts, " · ")
}

func shortField(v string) string {
	v = strings.ReplaceAll(strings.TrimSpace(v), "`", "'")
	if r := []rune(v); len(r) > 40 {
		v = string(r[:39]) + "…"
	}
	return v
}

// head reads the start of a file, enough for its frontmatter and title.
func head(path string, n int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, n)
	got, _ := io.ReadFull(f, buf)
	return strings.ToValidUTF8(string(buf[:got]), "")
}

// describe is what the index says of a file: its title (the frontmatter's
// title, else its first heading, else its first line), and the fields of
// its frontmatter worth seeing.
func describe(path string) (string, string) {
	fields, body := Front(head(path, 4096))
	t := strings.TrimSpace(fields["title"])
	if t == "" {
		for _, line := range strings.Split(body, "\n") {
			if s := strings.TrimSpace(line); strings.HasPrefix(s, "# ") {
				t = strings.TrimSpace(s[2:])
				break
			}
		}
	}
	if t == "" {
		t = firstLine(body)
	}
	if r := []rune(t); len(r) > maxTitle {
		t = string(r[:maxTitle-1]) + "…"
	}
	return strings.ReplaceAll(t, "`", "'"), facts(fields)
}

// firstLine is the first line of a text with something in it.
func firstLine(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#-=*> "))
		if line != "" && line != "---" {
			return line
		}
	}
	return ""
}
