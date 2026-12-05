// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package media keeps what the owner attaches to a message: pictures,
// voice messages and videos. An agent can look at a picture and read text
// and nothing else, so speech is turned into text and a video into a few
// still pictures before the message is sent, by programs on this machine
// (ffmpeg and whisper.cpp). Nothing is sent anywhere. Only real media files
// are kept, every size is limited, and a file is found by a name the app
// made up, never by one that came from outside.
package media

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vossforge/slackoff/internal/sheet"
)

const (
	Picture = "picture"
	Voice   = "voice"
	Video   = "video"
	Table   = "table" // a spreadsheet or a CSV file, kept as text

	// How large one attachment may be, by kind.
	MaxPicture = 20 << 20
	MaxVoice   = 100 << 20
	MaxVideo   = 500 << 20
	MaxTable   = 50 << 20
	// MaxTableText is how much of a table is kept as text for the agent.
	MaxTableText = 8 << 20
	// MaxName is how much of a file's name is kept.
	MaxName = 120
	// MaxStills is how many pictures are taken out of one video.
	MaxStills = 12
	// MaxHeard is how much of what is said is kept, in bytes.
	MaxHeard = 20_000
	// MaxSeconds is how much of a recording is heard.
	MaxSeconds = 30 * 60
	// MaxKept is how many attachments one conversation holds.
	MaxKept = 200

	// Unsent is how long a file is kept that was attached and never sent.
	Unsent = 24 * time.Hour

	stillEvery = 5 // seconds between two pictures of a short video
	stillWidth = 1280
	prepare    = 10 * time.Minute
	upload     = ".upload-"
	sniffed    = 16
)

// File is one attachment as the pages and the agents hear of it.
type File struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // picture, voice, video, table
	Name    string `json:"name"`
	Type    string `json:"type"` // what it is served as
	Size    int64  `json:"size"`
	Seconds int    `json:"seconds,omitempty"`
	Text    string `json:"text,omitempty"`   // what is said in it
	Stills  int    `json:"stills,omitempty"` // pictures taken out of a video
}

// Kept is an attachment and where it lies, for the agent that reads it.
type Kept struct {
	File
	Path   string
	Stills []string
}

// Tools are the programs that hear and watch. Look finds one; Run starts it
// and returns what it printed. Model is the speech model's file.
type Tools struct {
	Look  func(name string) (path string, ok bool)
	Run   func(ctx context.Context, program string, args ...string) (string, error)
	Model string
}

// LocalTools are the programs of this machine.
func LocalTools(model string) Tools {
	return Tools{Model: model,
		Look: func(name string) (string, bool) {
			path, err := exec.LookPath(name)
			return path, err == nil
		},
		Run: func(ctx context.Context, program string, args ...string) (string, error) {
			cmd := exec.CommandContext(ctx, program, args...)
			cmd.Stdin = nil
			var out bytes.Buffer
			cmd.Stdout = &out
			if err := cmd.Run(); err != nil {
				return "", errors.New(filepath.Base(program) + " did not finish")
			}
			return out.String(), nil
		}}
}

// Box is the folder the attachments are kept in.
type Box struct {
	dir   string
	tools Tools
}

// New opens the folder; it is created when the first file arrives.
func New(dir string, tools Tools) *Box { return &Box{dir: dir, tools: tools} }

type refusal string

func (r refusal) Error() string { return string(r) }

func refuse(format string, args ...any) error { return refusal(fmt.Sprintf(format, args...)) }

func (b *Box) program(name string) (string, bool) {
	if b.tools.Look == nil {
		return "", false
	}
	return b.tools.Look(name)
}

func (b *Box) model() bool {
	info, err := os.Stat(b.tools.Model)
	return b.tools.Model != "" && err == nil && info.Mode().IsRegular()
}

// Watches says whether a video can be turned into pictures here, and what
// is missing when it cannot.
func (b *Box) Watches() (bool, string) {
	_, ffmpeg := b.program("ffmpeg")
	_, ffprobe := b.program("ffprobe")
	if ffmpeg && ffprobe {
		return true, ""
	}
	return false, "the program ffmpeg was not found on this machine"
}

// Hears says whether speech can be turned into text here, and what is
// missing when it cannot.
func (b *Box) Hears() (bool, string) {
	if ok, why := b.Watches(); !ok {
		return false, why
	}
	if _, ok := b.program("whisper-cli"); !ok {
		return false, "the program whisper-cli (whisper.cpp) was not found on this machine"
	}
	if !b.model() {
		return false, "no speech model file was found; name one with -voice-model when the app starts"
	}
	return true, ""
}

func group(scope string) string {
	sum := sha256.Sum256([]byte(scope))
	return hex.EncodeToString(sum[:8])
}

func isHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// place splits an attachment's name into its conversation's folder and its
// own part. Anything that is not such a name is refused, so no name from
// outside ever reaches the file system.
func place(id string) (folder, own string, ok bool) {
	folder, own, ok = strings.Cut(id, "-")
	return folder, own, ok && isHex(folder, 16) && isHex(own, 16)
}

// kind reads what a file is from its first bytes: the family (picture or
// recording), the container and the file ending. What a file calls itself
// does not count.
func kind(head []byte) (family, container, ext string) {
	has := func(at int, sig string) bool { return len(head) >= at+len(sig) && string(head[at:at+len(sig)]) == sig }
	switch {
	case has(0, "\x89PNG\r\n\x1a\n"):
		return Picture, "png", ".png"
	case has(0, "\xff\xd8\xff"):
		return Picture, "jpeg", ".jpg"
	case has(0, "GIF87a"), has(0, "GIF89a"):
		return Picture, "gif", ".gif"
	case has(0, "RIFF") && has(8, "WEBP"):
		return Picture, "webp", ".webp"
	case has(0, "RIFF") && has(8, "WAVE"):
		return Voice, "wav", ".wav"
	case has(0, "\x1a\x45\xdf\xa3"):
		return Video, "webm", ".webm"
	case has(0, "OggS"):
		return Video, "ogg", ".ogg"
	case has(0, "fLaC"):
		return Voice, "flac", ".flac"
	case has(0, "ID3"), has(0, "\xff\xfb"), has(0, "\xff\xf3"), has(0, "\xff\xf2"):
		return Voice, "mpeg", ".mp3"
	case has(4, "ftyp"):
		switch brand := strings.TrimSpace(string(head[8:min(12, len(head))])); {
		case brand == "qt":
			return Video, "quicktime", ".mov"
		case strings.HasPrefix(brand, "hei"), strings.HasPrefix(brand, "hev"), brand == "mif1", brand == "msf1", brand == "avif":
			return "", brand, ""
		}
		return Video, "mp4", ".mp4"
	}
	return "", "", ""
}

func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	for len(name) > MaxName {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return name
}

// Add keeps one attachment of a conversation and prepares it for an agent.
// The file is read to the end before anything is decided, and removed again
// when it is refused.
func (b *Box) Add(ctx context.Context, scope, name string, body io.Reader) (File, error) {
	if scope == "" {
		return File{}, refuse("say which conversation the file belongs to")
	}
	folder := filepath.Join(b.dir, group(scope))
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return File{}, refuse("the file could not be kept")
	}
	b.sweep(group(scope), time.Now())
	if entries, _ := os.ReadDir(folder); len(entries) > 3*MaxKept {
		return File{}, refuse("this conversation holds many attachments already; start a new chat")
	}
	tmp, err := os.CreateTemp(folder, upload)
	if err != nil {
		return File{}, refuse("the file could not be kept")
	}
	keep := false
	defer func() {
		tmp.Close()
		if !keep {
			os.Remove(tmp.Name())
		}
	}()
	size, err := io.Copy(tmp, io.LimitReader(body, MaxVideo+1))
	if err != nil {
		return File{}, refuse("the file did not arrive whole")
	}
	head := make([]byte, sniffed)
	n, _ := tmp.ReadAt(head, 0)
	family, container, ext := kind(head[:n])
	if family == "" && size > 0 {
		if f, ok, err := b.addTable(scope, folder, name, tmp, size, head[:n]); ok {
			return f, err
		}
	}
	switch {
	case size == 0:
		return File{}, refuse("the file is empty")
	case family == "" && container != "":
		return File{}, refuse("this picture format cannot be read here; send it as JPEG or PNG")
	case family == "":
		return File{}, refuse("only pictures (PNG, JPEG, GIF, WebP), voice recordings, videos and spreadsheets (.xlsx, .ods, .csv) can be attached")
	}
	if err := tmp.Close(); err != nil {
		return File{}, refuse("the file could not be kept")
	}

	f := File{Kind: family, Name: cleanName(name), Size: size}
	if family != Picture {
		// A recording says itself whether it has a picture; without ffmpeg neither kind can be used.
		if ok, why := b.Watches(); !ok {
			return File{}, refuse("voice and video cannot be used here yet: %s", why)
		}
		ctx, cancel := context.WithTimeout(ctx, prepare)
		defer cancel()
		probe, _ := b.program("ffprobe")
		seen, _ := b.tools.Run(ctx, probe, "-v", "error", "-protocol_whitelist", "file", "-select_streams", "v:0", "-show_entries", "stream=codec_type:format=duration",
			"-of", "default=noprint_wrappers=1", tmp.Name())
		f.Kind = Voice
		for _, line := range strings.Split(seen, "\n") {
			key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
			switch key {
			case "codec_type":
				if value == "video" {
					f.Kind = Video
				}
			case "duration":
				if secs, err := strconv.ParseFloat(value, 64); err == nil && secs > 0 {
					f.Seconds = int(math.Ceil(secs))
				}
			}
		}
		if f.Seconds == 0 { // a recording made by a browser does not say how long it is: the last moment in it does
			times, _ := b.tools.Run(ctx, probe, "-v", "error", "-protocol_whitelist", "file", "-show_entries", "packet=pts_time", "-of", "csv=p=0", tmp.Name())
			last := 0.0
			for _, line := range strings.Split(times, "\n") {
				if at, err := strconv.ParseFloat(strings.Trim(strings.TrimSpace(line), ","), 64); err == nil {
					last = max(last, at)
				}
			}
			f.Seconds = int(math.Ceil(last))
		}
		if f.Kind == Voice {
			if ok, why := b.Hears(); !ok {
				return File{}, refuse("speech cannot be turned into text here yet: %s", why)
			}
		}
	}
	limit, what := int64(MaxPicture), "a picture"
	switch f.Kind {
	case Voice:
		limit, what = MaxVoice, "a voice recording"
	case Video:
		limit, what = MaxVideo, "a video"
	}
	if size > limit {
		return File{}, refuse("%s may be at most %d MB", what, limit>>20)
	}
	f.Type = served(f.Kind, container)

	own := make([]byte, 8)
	if _, err := rand.Read(own); err != nil {
		return File{}, refuse("the file could not be kept")
	}
	f.ID = group(scope) + "-" + hex.EncodeToString(own)
	path := filepath.Join(folder, hex.EncodeToString(own)+ext)
	if err := os.Rename(tmp.Name(), path); err != nil {
		return File{}, refuse("the file could not be kept")
	}
	keep = true
	err = b.prepare(ctx, &f, path)
	if err == nil {
		err = b.note(f, filepath.Base(path))
	}
	if err != nil {
		b.Remove(f.ID)
		return File{}, err
	}
	return f, nil
}

// addTable keeps a spreadsheet or a CSV file as text an agent reads with
// its file tool. ok is false when the file is neither; err says why one
// was refused.
func (b *Box) addTable(scope, folder, name string, tmp *os.File, size int64, head []byte) (File, bool, error) {
	var text []byte
	csvName := strings.ToLower(filepath.Ext(name))
	switch {
	case sheet.Old(head):
		return File{}, true, refuse("%s", sheet.ErrOld.Error())
	case bytes.HasPrefix(head, []byte("PK\x03\x04")):
		if size > MaxTable {
			return File{}, true, refuse("a spreadsheet may be at most %d MB", MaxTable>>20)
		}
		zr, err := zip.NewReader(tmp, size)
		if err != nil || !sheet.Is(zr) {
			return File{}, false, nil
		}
		book, _, err := sheet.Read(zr, MaxTableText)
		if err != nil {
			return File{}, true, refuse("%s", err.Error())
		}
		text = book.Text()
	case csvName == ".csv" || csvName == ".tsv":
		if size > MaxTableText {
			return File{}, true, refuse("a CSV file may be at most %d MB", MaxTableText>>20)
		}
		text = make([]byte, size)
		if _, err := tmp.ReadAt(text, 0); err != nil && err != io.EOF {
			return File{}, true, refuse("the file could not be kept")
		}
		if bytes.IndexByte(text, 0) >= 0 || !utf8.Valid(text) {
			return File{}, true, refuse("this CSV file is not text; save it as UTF-8")
		}
	default:
		return File{}, false, nil
	}
	own := make([]byte, 8)
	if _, err := rand.Read(own); err != nil {
		return File{}, true, refuse("the file could not be kept")
	}
	stored := hex.EncodeToString(own) + ".csv"
	f := File{ID: group(scope) + "-" + hex.EncodeToString(own), Kind: Table, Name: cleanName(name), Type: "text/plain; charset=utf-8", Size: int64(len(text))}
	if err := os.WriteFile(filepath.Join(folder, stored), text, 0o600); err != nil {
		return File{}, true, refuse("the file could not be kept")
	}
	if err := b.note(f, stored); err != nil {
		b.Remove(f.ID)
		return File{}, true, err
	}
	return f, true, nil
}

func served(family, container string) string {
	switch {
	case family == Picture:
		return "image/" + container
	case container == "quicktime":
		return "video/quicktime"
	case family == Voice:
		return "audio/" + container
	}
	return "video/" + container
}

// prepare makes a recording readable for an agent: the words said in it,
// and for a video a few pictures spread over its length.
func (b *Box) prepare(ctx context.Context, f *File, path string) error {
	if f.Kind == Picture {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, prepare)
	defer cancel()
	ffmpeg, _ := b.program("ffmpeg")
	base := strings.TrimSuffix(path, filepath.Ext(path))
	if f.Kind == Video {
		count := min(max(f.Seconds/stillEvery, 1), MaxStills)
		rate := fmt.Sprintf("fps=%d/%d,scale='min(%d,iw)':-2", count, max(f.Seconds, 1), stillWidth)
		_, _ = b.tools.Run(ctx, ffmpeg, "-nostdin", "-v", "error", "-protocol_whitelist", "file", "-i", path, "-vf", rate, "-frames:v", strconv.Itoa(count), "-q:v", "4", "-y", base+"-%02d.jpg")
		stills, _ := filepath.Glob(base + "-[0-9][0-9].jpg")
		if f.Stills = len(stills); f.Stills == 0 {
			return refuse("no picture could be taken out of this video")
		}
	}
	if ok, _ := b.Hears(); !ok {
		return nil // a video without its words is still worth looking at
	}
	wav := base + ".hear.wav"
	defer os.Remove(wav)
	if _, err := b.tools.Run(ctx, ffmpeg, "-nostdin", "-v", "error", "-protocol_whitelist", "file", "-i", path, "-vn", "-ac", "1", "-ar", "16000", "-t", strconv.Itoa(MaxSeconds), "-y", wav); err != nil {
		if f.Kind == Video {
			return nil // it has no sound
		}
		return refuse("the recording could not be read")
	}
	whisper, _ := b.program("whisper-cli")
	said, err := b.tools.Run(ctx, whisper, "-m", b.tools.Model, "-f", wav, "-l", "auto", "-nt", "-np")
	if f.Text = heard(said); f.Kind == Voice && (err != nil || f.Text == "") {
		return refuse("no words could be heard in the recording")
	}
	return nil
}

// heard tidies what the speech program printed: one line of words, without
// the marks it writes for silence or music.
func heard(said string) string {
	var words []string
	for _, line := range strings.Split(said, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") || strings.HasPrefix(line, "(") && strings.HasSuffix(line, ")") {
			continue
		}
		words = append(words, line)
	}
	text := strings.ToValidUTF8(strings.Join(words, " "), "")
	for len(text) > MaxHeard {
		_, size := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-size]
	}
	return text
}

type kept struct {
	File
	Stored string `json:"stored"` // the file's own name in the folder
	Sent   bool   `json:"sent,omitempty"`
}

func (b *Box) note(f File, stored string) error {
	return b.write(kept{File: f, Stored: stored})
}

func (b *Box) write(k kept) error {
	folder, own, _ := place(k.ID)
	text, err := json.Marshal(k)
	if err == nil {
		err = os.WriteFile(filepath.Join(b.dir, folder, own+".json"), text, 0o600)
	}
	if err != nil {
		return refuse("the file could not be kept")
	}
	return nil
}

func (b *Box) read(id string) (kept, bool) {
	folder, own, ok := place(id)
	if !ok {
		return kept{}, false
	}
	text, err := os.ReadFile(filepath.Join(b.dir, folder, own+".json"))
	var k kept
	if err != nil || json.Unmarshal(text, &k) != nil || k.ID != id || filepath.Base(k.Stored) != k.Stored {
		return kept{}, false
	}
	return k, true
}

// sweep removes what was attached in a conversation long ago and never
// sent: the owner closed the page, or changed their mind.
func (b *Box) sweep(folder string, now time.Time) {
	notes, _ := filepath.Glob(filepath.Join(b.dir, folder, "*.json"))
	for _, path := range notes {
		id := folder + "-" + strings.TrimSuffix(filepath.Base(path), ".json")
		info, err := os.Stat(path)
		if k, ok := b.read(id); ok && !k.Sent && err == nil && now.Sub(info.ModTime()) > Unsent {
			b.Remove(id)
		}
	}
}

// Get returns one attachment and where it lies.
func (b *Box) Get(id string) (Kept, bool) {
	folder, own, _ := place(id)
	k, ok := b.read(id)
	if !ok {
		return Kept{}, false
	}
	out := Kept{File: k.File, Path: filepath.Join(b.dir, folder, k.Stored)}
	if k.Kind == Video {
		out.Stills, _ = filepath.Glob(filepath.Join(b.dir, folder, own+"-[0-9][0-9].jpg"))
		sort.Strings(out.Stills)
	}
	return out, true
}

// Of returns the attachments of a message that is being sent, and from
// then on keeps them as long as their conversation. Each must belong to the
// conversation the message is written in.
func (b *Box) Of(scope string, ids []string) ([]Kept, error) {
	var out []Kept
	for _, id := range ids {
		k, ok := b.Get(id)
		if folder, _, _ := place(id); !ok || folder != group(scope) {
			return nil, refuse("an attachment of this message no longer exists; attach it again")
		}
		out = append(out, k)
	}
	for _, id := range ids {
		if k, ok := b.read(id); ok && !k.Sent {
			k.Sent = true
			_ = b.write(k)
		}
	}
	return out, nil
}

// Dir is the folder that holds the attachments of one conversation.
func (b *Box) Dir(scope string) string { return filepath.Join(b.dir, group(scope)) }

// Remove forgets one attachment.
func (b *Box) Remove(id string) {
	folder, own, ok := place(id)
	if !ok {
		return
	}
	files, _ := filepath.Glob(filepath.Join(b.dir, folder, own+"*"))
	for _, f := range files {
		os.Remove(f)
	}
}

// Forget removes everything attached in one conversation.
func (b *Box) Forget(scope string) { os.RemoveAll(b.Dir(scope)) }
