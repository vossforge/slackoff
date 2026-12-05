// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package media

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	png  = "\x89PNG\r\n\x1a\n and the rest of a picture"
	webm = "\x1a\x45\xdf\xa3 and the rest of a recording"
)

// machine stands in for the programs that hear and watch.
type machine struct {
	has     map[string]bool
	video   bool
	length  string // what the recording says about its length
	said    string
	noSound bool
	calls   []string
}

func (m *machine) tools(model string) Tools {
	return Tools{Model: model,
		Look: func(name string) (string, bool) { return "/programs/" + name, m.has[name] },
		Run: func(_ context.Context, program string, args ...string) (string, error) {
			name, last := filepath.Base(program), args[len(args)-1]
			m.calls = append(m.calls, name+" "+strings.Join(args, " "))
			switch {
			case name == "ffprobe" && strings.Contains(strings.Join(args, " "), "packet=pts_time"):
				return "0.000000\n7.200000,\n3.100000\n", nil
			case name == "ffprobe":
				out := "duration=" + m.length + "\n"
				if m.video {
					out = "codec_type=video\n" + out
				}
				return out, nil
			case name == "ffmpeg" && strings.HasSuffix(last, "-%02d.jpg"):
				for _, n := range []string{"01", "02", "03"} {
					os.WriteFile(strings.Replace(last, "%02d", n, 1), []byte("a still"), 0o600)
				}
				return "", nil
			case name == "ffmpeg" && m.noSound:
				return "", errors.New("no sound")
			case name == "ffmpeg":
				return "", os.WriteFile(last, []byte("sound"), 0o600)
			case name == "whisper-cli":
				return m.said, nil
			}
			return "", errors.New("unknown program")
		}}
}

func everything() *machine {
	return &machine{has: map[string]bool{"ffmpeg": true, "ffprobe": true, "whisper-cli": true}, length: "12.4", said: "[BLANK_AUDIO]\n Hello there.\n (music)\n It rounds twice.\n"}
}

func model(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ggml-test.bin")
	if err := os.WriteFile(path, []byte("a model"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func add(b *Box, scope, name, body string) (File, error) {
	return b.Add(context.Background(), scope, name, strings.NewReader(body))
}

func refused(t *testing.T, err error, words string) {
	t.Helper()
	var no refusal
	if !errors.As(err, &no) || !strings.Contains(err.Error(), words) {
		t.Errorf("got %v, want a refusal that says %q", err, words)
	}
}

func left(t *testing.T, b *Box, scope string) []string {
	t.Helper()
	entries, _ := os.ReadDir(b.Dir(scope))
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestAPictureIsKeptAsWhatItIs(t *testing.T) {
	b := New(t.TempDir(), Tools{})
	f, err := add(b, "general", "../../etc/shot\n.html", png)
	if err != nil {
		t.Fatal(err)
	}
	if f.Kind != Picture || f.Type != "image/png" || f.Name != "....etcshot.html" || f.Size != int64(len(png)) {
		t.Errorf("the picture: %+v", f)
	}
	k, ok := b.Get(f.ID)
	if !ok || filepath.Dir(k.Path) != b.Dir("general") || filepath.Ext(k.Path) != ".png" || strings.Contains(k.Path, "shot") {
		t.Fatalf("where it lies: %+v", k)
	}
	if data, _ := os.ReadFile(k.Path); string(data) != png {
		t.Errorf("what was kept: %q", data)
	}

	// Only real pictures and recordings are taken, whatever a file is called.
	for body, words := range map[string]string{
		"":                                "empty",
		"<html><script>alert(1)</script>": "only pictures",
		"<svg xmlns='http://www.w3.org/2000/svg'/>": "only pictures",
		"\x00\x00\x00\x18ftypheic and more":         "JPEG or PNG",
	} {
		_, err := add(b, "general", "picture.png", body)
		refused(t, err, words)
	}
	if names := left(t, b, "general"); len(names) != 2 {
		t.Errorf("refused files were kept: %v", names)
	}

	// A file belongs to its conversation, and no name from outside reaches the disk.
	if _, err := b.Of("task:T-1", []string{f.ID}); err == nil {
		t.Error("another conversation may use the file")
	}
	if list, err := b.Of("general", []string{f.ID}); err != nil || len(list) != 1 {
		t.Errorf("its own conversation: %v %v", list, err)
	}
	for _, id := range []string{"", "x", "../../etc/passwd", f.ID + "/..", strings.Replace(f.ID, "-", "/", 1), strings.ToUpper(f.ID)} {
		if _, ok := b.Get(id); ok && id != f.ID {
			t.Errorf("%q was found", id)
		}
	}
	b.Remove("../" + f.ID)
	if _, ok := b.Get(f.ID); !ok {
		t.Fatal("a wrong name removed a file")
	}

	// What was attached and never sent goes after a day; what was sent stays with its conversation.
	spare, _ := add(b, "general", "spare.png", png)
	b.sweep(group("general"), time.Now().Add(Unsent+time.Hour))
	if _, ok := b.Get(spare.ID); ok {
		t.Error("a file nobody sent was kept")
	}
	if _, ok := b.Get(f.ID); !ok {
		t.Fatal("a file that was sent was swept away")
	}
	b.Remove(f.ID)
	if _, ok := b.Get(f.ID); ok || len(left(t, b, "general")) != 0 {
		t.Errorf("after removing: %v", left(t, b, "general"))
	}
}

func TestAVoiceMessageBecomesText(t *testing.T) {
	m := everything()
	b := New(t.TempDir(), m.tools(model(t)))
	f, err := add(b, "general", "", webm)
	if err != nil {
		t.Fatal(err)
	}
	if f.Kind != Voice || f.Type != "audio/webm" || f.Seconds != 13 || f.Text != "Hello there. It rounds twice." {
		t.Errorf("the voice message: %+v", f)
	}
	if names := left(t, b, "general"); len(names) != 2 {
		t.Errorf("more than the recording and its note was kept: %v", names)
	}
	for _, call := range m.calls {
		if strings.HasPrefix(call, "ff") && !strings.Contains(call, "-protocol_whitelist file") {
			t.Errorf("a recording may point the program elsewhere: %s", call)
		}
	}

	// A recording by a browser does not say how long it is.
	m.length = "N/A"
	if f, err = add(b, "general", "", webm); err != nil || f.Seconds != 8 {
		t.Errorf("the length from the recording itself: %+v %v", f, err)
	}

	// Nothing heard, nothing sent.
	m.said = "[BLANK_AUDIO]\n"
	_, err = add(b, "task:T-1", "", webm)
	refused(t, err, "no words")
	if names := left(t, b, "task:T-1"); len(names) != 0 {
		t.Errorf("a recording without words was kept: %v", names)
	}

	// What is missing is said in plain words.
	for _, c := range []struct {
		gone, words string
		model       string
	}{{"ffmpeg", "ffmpeg", model(t)}, {"whisper-cli", "whisper-cli", model(t)}, {"", "speech model", filepath.Join(t.TempDir(), "none.bin")}} {
		m := everything()
		delete(m.has, c.gone)
		b := New(t.TempDir(), m.tools(c.model))
		_, err := add(b, "general", "", webm)
		refused(t, err, c.words)
		if ok, why := b.Hears(); ok || !strings.Contains(why, c.words) {
			t.Errorf("without %s: %v %q", c.words, ok, why)
		}
	}
}

func TestAVideoBecomesPicturesAndWords(t *testing.T) {
	m := everything()
	m.video = true
	b := New(t.TempDir(), m.tools(model(t)))
	f, err := add(b, "task:T-1", "bug.webm", webm)
	if err != nil {
		t.Fatal(err)
	}
	if f.Kind != Video || f.Type != "video/webm" || f.Stills != 3 || f.Text != "Hello there. It rounds twice." {
		t.Errorf("the video: %+v", f)
	}
	k, _ := b.Get(f.ID)
	if len(k.Stills) != 3 || !strings.HasSuffix(k.Stills[0], "-01.jpg") || filepath.Dir(k.Stills[2]) != b.Dir("task:T-1") {
		t.Errorf("its pictures: %v", k.Stills)
	}

	// Without sound, or without a way to hear, the pictures are still worth sending.
	m.noSound = true
	if f, err = add(b, "task:T-1", "", webm); err != nil || f.Text != "" || f.Stills != 3 {
		t.Errorf("a silent video: %+v %v", f, err)
	}
	m = everything()
	m.video = true
	delete(m.has, "whisper-cli")
	b = New(t.TempDir(), m.tools(""))
	if f, err = add(b, "general", "", webm); err != nil || f.Text != "" || f.Stills != 3 {
		t.Errorf("a video where nothing hears: %+v %v", f, err)
	}
	if ok, _ := b.Watches(); !ok {
		t.Error("videos are said not to work")
	}

	b.Forget("general")
	if _, ok := b.Get(f.ID); ok {
		t.Error("a forgotten conversation kept its files")
	}
}

// xlsx is a one-sheet Excel file.
func xlsx(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"xl/workbook.xml":          `<workbook><sheets><sheet name="Orders"/></sheets></workbook>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c t="inlineStr"><is><t>order</t></is></c><c><v>42</v></c></row></sheetData></worksheet>`,
	} {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.String()
}

func TestASpreadsheetIsKeptAsText(t *testing.T) {
	b := New(t.TempDir(), Tools{})
	f, err := add(b, "general", "orders.xlsx", xlsx(t))
	if err != nil {
		t.Fatal(err)
	}
	k, ok := b.Get(f.ID)
	if f.Kind != Table || f.Name != "orders.xlsx" || !strings.HasPrefix(f.Type, "text/plain") || !ok || filepath.Ext(k.Path) != ".csv" {
		t.Fatalf("the table: %+v %+v", f, k)
	}
	if data, _ := os.ReadFile(k.Path); string(data) != "order,42\n" {
		t.Errorf("as text: %q", data)
	}

	f, err = add(b, "general", "Export.CSV", "a,b\n1,2\n")
	if k, _ := b.Get(f.ID); err != nil || f.Kind != Table {
		t.Errorf("a CSV file: %+v %v", f, err)
	} else if data, _ := os.ReadFile(k.Path); string(data) != "a,b\n1,2\n" {
		t.Errorf("a CSV file as kept: %q", data)
	}

	// An old .xls, a CSV that is not text, and a zip of something else are refused and not kept.
	before := len(left(t, b, "general"))
	_, err = add(b, "general", "old.xls", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1 rest")
	refused(t, err, ".xlsx")
	_, err = add(b, "general", "x.csv", "a\x00b")
	refused(t, err, "UTF-8")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("notes.md")
	w.Write([]byte("hi"))
	zw.Close()
	_, err = add(b, "general", "notes.zip", buf.String())
	refused(t, err, "spreadsheets")
	if after := len(left(t, b, "general")); after != before {
		t.Errorf("refused files were kept: %v", left(t, b, "general"))
	}
}
