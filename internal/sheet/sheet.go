// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

// Package sheet turns a spreadsheet (Excel .xlsx or OpenDocument .ods)
// into CSV text an agent can read with its file tools. It runs on this
// machine alone, reads every part of the file through a limit, and keeps
// what each cell shows: the value, never the formula or the formatting.
package sheet

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	maxPart  = 64 << 20  // bytes unpacked of one part of the file
	maxRead  = 256 << 20 // bytes unpacked of all parts together
	maxCols  = 16384     // columns of one sheet, as in Excel
	maxRows  = 1 << 20   // rows of one sheet, as in Excel
	maxBooks = 200       // sheets of one file
)

// ErrOld is the answer to an Excel file of the old kind (.xls), which is
// not read here.
var ErrOld = errors.New("an old Excel file (.xls) cannot be read here; save it as .xlsx or .csv")

// ErrDamaged means the file says it is a spreadsheet but could not be read.
var ErrDamaged = errors.New("the spreadsheet could not be read; it may be damaged")

// Sheet is one sheet of a file as CSV.
type Sheet struct {
	Name string
	CSV  []byte
}

// Book is what a file holds. Cut says the text was cut at the limit.
type Book struct {
	Sheets []Sheet
	Cut    bool
}

// Old says whether a file's first bytes are those of an old Office file
// (.xls, .doc and their kin).
func Old(head []byte) bool { return bytes.HasPrefix(head, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")) }

// Is says whether an opened zip is a spreadsheet this package reads.
func Is(zr *zip.Reader) bool {
	for _, f := range zr.File {
		switch f.Name {
		case "xl/workbook.xml":
			return true
		case "mimetype":
			return odsMime(f)
		}
	}
	return false
}

func odsMime(f *zip.File) bool {
	rc, err := f.Open()
	if err != nil {
		return false
	}
	defer rc.Close()
	b, _ := io.ReadAll(io.LimitReader(rc, 100))
	return strings.HasPrefix(string(b), "application/vnd.oasis.opendocument.spreadsheet")
}

// Read turns a spreadsheet into CSV, limit bytes of text at most in all.
// ok is false when the zip is not a spreadsheet.
func Read(zr *zip.Reader, limit int64) (b Book, ok bool, err error) {
	if !Is(zr) {
		return Book{}, false, nil
	}
	out := &writer{left: limit, read: maxRead}
	if find(zr, "xl/workbook.xml") != nil {
		err = readXLSX(zr, out)
	} else {
		err = readODS(zr, out)
	}
	if err != nil {
		return Book{}, true, ErrDamaged
	}
	if len(out.sheets) == 0 {
		return Book{}, true, errors.New("the spreadsheet has no sheets")
	}
	return Book{Sheets: out.sheets, Cut: out.cut}, true, nil
}

// Text puts every sheet of a book into one text, each under its name.
func (b Book) Text() []byte {
	if len(b.Sheets) == 1 && !b.Cut {
		return b.Sheets[0].CSV
	}
	var t bytes.Buffer
	for i, s := range b.Sheets {
		if i > 0 {
			t.WriteString("\n")
		}
		t.WriteString("=== Sheet: " + s.Name + " ===\n")
		t.Write(s.CSV)
	}
	if b.Cut {
		t.WriteString("\n=== The rest was cut: the spreadsheet is larger than can be kept as text ===\n")
	}
	return t.Bytes()
}

// writer collects the sheets as CSV and stops at the limit.
type writer struct {
	sheets []Sheet
	buf    bytes.Buffer
	csv    *csv.Writer
	left   int64
	cut    bool
	blank  int   // empty rows not written yet: only written when a row follows
	read   int64 // bytes that may still be unpacked
}

// budget is a reader that stops when the file's whole budget is spent.
type budget struct {
	r io.Reader
	w *writer
}

func (b budget) Read(p []byte) (int, error) {
	if b.w.read <= 0 {
		b.w.cut = true
		return 0, errors.New("too much to unpack")
	}
	if int64(len(p)) > b.w.read {
		p = p[:b.w.read]
	}
	n, err := b.r.Read(p)
	b.w.read -= int64(n)
	return n, err
}

func (w *writer) begin(name string) bool {
	w.end()
	if w.cut || len(w.sheets) >= maxBooks {
		w.cut = true
		return false
	}
	if strings.TrimSpace(name) == "" {
		name = "Sheet" + strconv.Itoa(len(w.sheets)+1)
	}
	w.sheets = append(w.sheets, Sheet{Name: name})
	w.buf.Reset()
	w.csv = csv.NewWriter(&w.buf)
	w.blank = 0
	return true
}

// row writes one row; trailing empty cells are dropped, and an empty row
// only counts when a row with something in it follows.
func (w *writer) row(cells []string) bool {
	if w.csv == nil || w.cut {
		return false
	}
	for len(cells) > 0 && cells[len(cells)-1] == "" {
		cells = cells[:len(cells)-1]
	}
	if len(cells) == 0 {
		w.blank++
		return true
	}
	w.csv.Flush()
	for ; w.blank > 0 && int64(w.buf.Len()) <= w.left; w.blank-- {
		w.buf.WriteByte('\n')
	}
	w.csv.Write(cells)
	w.csv.Flush()
	if int64(w.buf.Len()) > w.left {
		w.cut = true
		w.end()
		return false
	}
	return true
}

func (w *writer) end() {
	if w.csv == nil {
		return
	}
	w.csv.Flush()
	data := bytes.Clone(w.buf.Bytes())
	if int64(len(data)) > w.left { // cut at the last whole line within the limit
		data = data[:w.left]
		if i := bytes.LastIndexByte(data, '\n'); i >= 0 {
			data = data[:i+1]
		} else {
			data = nil
		}
	}
	w.left -= int64(len(data))
	w.sheets[len(w.sheets)-1].CSV = data
	w.csv = nil
}

func find(zr *zip.Reader, name string) *zip.File {
	for _, f := range zr.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// open returns a decoder of one part, limited in size; nil when the part
// is not there.
func open(zr *zip.Reader, name string, w *writer) (*xml.Decoder, func(), error) {
	f := find(zr, name)
	if f == nil {
		return nil, func() {}, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, func() {}, err
	}
	d := xml.NewDecoder(budget{io.LimitReader(rc, maxPart), w})
	d.Strict = false
	return d, func() { rc.Close() }, nil
}

func attr(e xml.StartElement, local string) string {
	for _, a := range e.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// --- Excel ---

type xlsx struct {
	strings []string
	dates   []byte // per cell style: 0 a number, 'd' a date, 't' a time, 'b' both
	base    time.Time
}

func readXLSX(zr *zip.Reader, w *writer) error {
	x := &xlsx{base: time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)}
	type entry struct{ name, rel string }
	var books []entry
	d, done, err := open(zr, "xl/workbook.xml", w)
	if err != nil || d == nil {
		done()
		return errors.New("no workbook")
	}
	for {
		t, err := d.Token()
		if err != nil {
			break
		}
		if e, ok := t.(xml.StartElement); ok {
			switch e.Name.Local {
			case "workbookPr":
				if v := attr(e, "date1904"); v == "1" || v == "true" {
					x.base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
				}
			case "sheet":
				books = append(books, entry{attr(e, "name"), attr(e, "id")})
			}
		}
	}
	done()
	targets := rels(zr, w)
	x.readStrings(zr, w)
	x.readStyles(zr, w)
	for i, b := range books {
		part := targets[b.rel]
		if part == "" {
			part = "xl/worksheets/sheet" + strconv.Itoa(i+1) + ".xml"
		}
		if !w.begin(b.name) {
			break
		}
		if err := x.readSheet(zr, part, w); err != nil {
			return err
		}
	}
	w.end()
	return nil
}

// rels maps the workbook's relation ids to the parts they name.
func rels(zr *zip.Reader, w *writer) map[string]string {
	out := map[string]string{}
	d, done, err := open(zr, "xl/_rels/workbook.xml.rels", w)
	defer done()
	if err != nil || d == nil {
		return out
	}
	for {
		t, err := d.Token()
		if err != nil {
			return out
		}
		if e, ok := t.(xml.StartElement); ok && e.Name.Local == "Relationship" {
			target := attr(e, "Target")
			if strings.HasPrefix(target, "/") {
				target = strings.TrimPrefix(target, "/")
			} else {
				target = "xl/" + target
			}
			out[attr(e, "Id")] = path.Clean(target)
		}
	}
}

func (x *xlsx) readStrings(zr *zip.Reader, w *writer) {
	d, done, err := open(zr, "xl/sharedStrings.xml", w)
	defer done()
	if err != nil || d == nil {
		return
	}
	var cur strings.Builder
	inT, skip := false, 0
	for {
		t, err := d.Token()
		if err != nil {
			return
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "si":
				cur.Reset()
			case "t":
				inT = true
			case "rPh", "phoneticPr": // how a word is read aloud, not what the cell shows
				skip++
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "si":
				x.strings = append(x.strings, cur.String())
			case "t":
				inT = false
			case "rPh", "phoneticPr":
				skip--
			}
		case xml.CharData:
			if inT && skip == 0 {
				cur.Write(e)
			}
		}
	}
}

// builtinDates are Excel's own number formats that show a date or a time.
var builtinDates = map[int]byte{14: 'd', 15: 'd', 16: 'd', 17: 'd', 18: 't', 19: 't', 20: 't', 21: 't', 22: 'b', 45: 't', 46: 't', 47: 't'}

func (x *xlsx) readStyles(zr *zip.Reader, w *writer) {
	d, done, err := open(zr, "xl/styles.xml", w)
	defer done()
	if err != nil || d == nil {
		return
	}
	custom := map[int]byte{}
	inXfs := false
	for {
		t, err := d.Token()
		if err != nil {
			return
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "numFmt":
				if id, err := strconv.Atoi(attr(e, "numFmtId")); err == nil {
					custom[id] = dateFormat(attr(e, "formatCode"))
				}
			case "cellXfs":
				inXfs = true
			case "xf":
				if inXfs {
					id, _ := strconv.Atoi(attr(e, "numFmtId"))
					kind, ok := custom[id]
					if !ok {
						kind = builtinDates[id]
					}
					x.dates = append(x.dates, kind)
				}
			}
		case xml.EndElement:
			if e.Name.Local == "cellXfs" {
				inXfs = false
			}
		}
	}
}

// dateFormat says whether a number format shows a date, a time or both.
func dateFormat(code string) byte {
	var plain strings.Builder
	quoted, bracket := false, false
	var inside strings.Builder // [h], [mm], [ss]: elapsed time; [Red], [$-409]: not
	for i := 0; i < len(code); i++ {
		c := code[i]
		switch {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '\\' || c == '_' || c == '*':
			i++
		case c == '[':
			bracket = true
			inside.Reset()
		case c == ']':
			bracket = false
			if in := strings.ToLower(inside.String()); in != "" && strings.Trim(in, "hms") == "" {
				plain.WriteString(in)
			}
		case bracket:
			inside.WriteByte(c)
		default:
			plain.WriteByte(c | 0x20)
		}
	}
	p, _, _ := strings.Cut(plain.String(), ";") // the format of positive numbers
	date := strings.ContainsAny(p, "dy")
	clock := strings.ContainsAny(p, "hs")
	switch {
	case date && clock:
		return 'b'
	case date:
		return 'd'
	case clock:
		return 't'
	}
	return 0
}

// cellRef reads "AB12" as column 27 and row 12, both counted from one.
func cellRef(ref string) (col, row int) {
	i := 0
	for ; i < len(ref) && ref[i] >= 'A' && ref[i] <= 'Z'; i++ {
		col = col*26 + int(ref[i]-'A'+1)
		if col > maxCols {
			return maxCols + 1, 0
		}
	}
	row, _ = strconv.Atoi(ref[i:])
	return col, row
}

func (x *xlsx) readSheet(zr *zip.Reader, part string, w *writer) error {
	d, done, err := open(zr, part, w)
	defer done()
	if err != nil {
		return err
	}
	if d == nil {
		return nil
	}
	var cells []string
	row, col := 0, 0
	var kind, style string
	var value, inline strings.Builder
	inV, inIs, inT := false, false, false
	for {
		t, err := d.Token()
		if err != nil {
			return nil
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "row":
				r, _ := strconv.Atoi(attr(e, "r"))
				if r <= row {
					r = row + 1
				}
				if r > maxRows {
					return nil
				}
				for ; row+1 < r; row++ { // rows with nothing in them
					w.row(nil)
				}
				row, col, cells = r, 0, cells[:0]
			case "c":
				c, _ := cellRef(attr(e, "r"))
				if c <= col {
					c = col + 1
				}
				col, kind, style = c, attr(e, "t"), attr(e, "s")
				value.Reset()
				inline.Reset()
			case "v":
				inV = true
			case "is":
				inIs = true
			case "t":
				inT = inIs
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "v":
				inV = false
			case "is":
				inIs = false
			case "t":
				inT = false
			case "c":
				if col > maxCols {
					continue
				}
				for len(cells) < col {
					cells = append(cells, "")
				}
				cells[col-1] = x.shown(kind, style, value.String(), inline.String())
			case "row":
				if !w.row(cells) {
					return nil
				}
			}
		case xml.CharData:
			switch {
			case inV:
				value.Write(e)
			case inT:
				inline.Write(e)
			}
		}
	}
}

// shown is what a cell shows: its text, its number, or its date.
func (x *xlsx) shown(kind, style, v, inline string) string {
	switch kind {
	case "s":
		if i, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && i >= 0 && i < len(x.strings) {
			return x.strings[i]
		}
		return ""
	case "inlineStr":
		return inline
	case "b":
		if strings.TrimSpace(v) == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "str", "e":
		return v
	}
	if s, err := strconv.Atoi(style); err == nil && s >= 0 && s < len(x.dates) && x.dates[s] != 0 {
		if n, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && n >= 0 && n < 2958466 {
			return when(x.base, n, x.dates[s])
		}
	}
	return v
}

// when writes a date serial as a date, a time or both.
func when(base time.Time, n float64, kind byte) string {
	days := math.Floor(n)
	secs := math.Round((n - days) * 86400)
	t := base.AddDate(0, 0, int(days)).Add(time.Duration(secs) * time.Second)
	switch kind {
	case 'd':
		return t.Format("2006-01-02")
	case 't':
		return t.Format("15:04:05")
	}
	return t.Format("2006-01-02 15:04:05")
}

// --- OpenDocument ---

func readODS(zr *zip.Reader, w *writer) error {
	d, done, err := open(zr, "content.xml", w)
	defer done()
	if err != nil || d == nil {
		return errors.New("no content")
	}
	var cells []string
	blankCols := 0
	var text strings.Builder
	var value string
	depth, paras, inP := 0, 0, 0 // tables inside tables are not read; paragraphs of one cell
	inCell, inTable := false, false
	rowRepeat, colRepeat := 1, 1
	rows := 0
	for {
		t, err := d.Token()
		if err != nil {
			w.end()
			return nil
		}
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "table":
				if depth++; depth == 1 {
					inTable = w.begin(attr(e, "name"))
					rows = 0
				}
			case "table-row":
				rowRepeat = repeat(attr(e, "number-rows-repeated"), maxRows)
				cells, blankCols = cells[:0], 0
			case "table-cell", "covered-table-cell":
				colRepeat = repeat(attr(e, "number-columns-repeated"), maxCols)
				inCell, paras = true, 0
				text.Reset()
				value = attr(e, "value")
				for _, a := range []string{"date-value", "time-value", "boolean-value", "string-value"} {
					if v := attr(e, a); v != "" {
						value = v
					}
				}
			case "p", "h":
				if inCell {
					if paras > 0 && inP == 0 {
						text.WriteString("\n")
					}
					paras++
					inP++
				}
			case "s":
				if inCell {
					text.WriteString(strings.Repeat(" ", repeat(attr(e, "c"), 1000)))
				}
			case "tab":
				if inCell {
					text.WriteString("\t")
				}
			case "line-break":
				if inCell {
					text.WriteString("\n")
				}
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "table":
				if depth--; depth == 0 {
					inTable = false
				}
			case "p", "h":
				if inP > 0 {
					inP--
				}
			case "table-cell", "covered-table-cell":
				inCell = false
				if depth != 1 || !inTable {
					continue
				}
				v := text.String()
				if v == "" {
					v = value
				}
				if v == "" { // empty cells only count when a cell with something follows
					blankCols += colRepeat
					continue
				}
				for ; blankCols > 0 && len(cells) < maxCols; blankCols-- {
					cells = append(cells, "")
				}
				blankCols = 0
				for i := 0; i < colRepeat && len(cells) < maxCols; i++ {
					cells = append(cells, v)
				}
			case "table-row":
				if depth != 1 || !inTable {
					continue
				}
				for i := 0; i < rowRepeat && rows < maxRows; i++ {
					rows++
					if !w.row(cells) {
						inTable = false
						break
					}
					if len(cells) == 0 { // a run of empty rows counts once per row, cheaply
						w.blank += min(rowRepeat, maxRows-rows+1) - 1
						rows += min(rowRepeat, maxRows-rows+1) - 1
						break
					}
				}
			}
		case xml.CharData:
			if inCell && inP > 0 {
				text.Write(e)
			}
		}
	}
}

func repeat(s string, most int) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 1
	}
	return min(n, most)
}
