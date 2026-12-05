// Copyright (c) 2026 Adrian Voss
// SPDX-License-Identifier: MIT

package sheet

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

// zipOf builds a zip of the given parts, in order.
func zipOf(t *testing.T, parts ...string) *zip.Reader {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i+1 < len(parts); i += 2 {
		w, err := zw.Create(parts[i])
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(parts[i+1]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

// XLSX is a small Excel file: two sheets, shared and inline strings, a
// date, a boolean, a formula's result, an error, a gap of rows and columns.
func XLSX(t *testing.T) *zip.Reader {
	return zipOf(t,
		"[Content_Types].xml", `<Types/>`,
		"xl/workbook.xml", `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><workbookPr/><sheets>
			<sheet name="Budget" sheetId="1" r:id="rId1"/><sheet name="Notes" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="/xl/worksheets/other.xml"/></Relationships>`,
		"xl/sharedStrings.xml", `<sst><si><t>Item</t></si><si><r><t>Co</t></r><r><t xml:space="preserve">st, "net"</t></r><rPh><t>x</t></rPh></si><si><t>Rent</t></si></sst>`,
		"xl/styles.xml", `<styleSheet><numFmts><numFmt numFmtId="164" formatCode="&quot;due &quot;dd/mm/yyyy"/><numFmt numFmtId="165" formatCode="0.00&quot; d&quot;"/></numFmts>
			<cellStyleXfs><xf numFmtId="14"/></cellStyleXfs><cellXfs><xf numFmtId="0"/><xf numFmtId="164"/><xf numFmtId="165"/><xf numFmtId="22"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml", `<worksheet><sheetData>
			<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="D1" t="inlineStr"><is><t>Due</t></is></c></row>
			<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><f>SUM(1,2)</f><v>1200.5</v></c><c r="C2" s="2"><v>3</v></c><c r="D2" s="1"><v>45658</v></c><c r="E2" t="b"><v>1</v></c></row>
			<row r="3"><c r="A3"/></row>
			<row r="5"><c r="A5" t="e"><v>#REF!</v></c><c r="B5" s="3"><v>45658.5</v></c></row>
			<row r="9"><c r="A9"/></row>
			</sheetData></worksheet>`,
		"xl/worksheets/other.xml", `<worksheet><sheetData><row><c t="str"><v>ok</v></c></row></sheetData></worksheet>`,
	)
}

func TestAnExcelFileBecomesCSV(t *testing.T) {
	b, ok, err := Read(XLSX(t), 1<<20)
	if !ok || err != nil {
		t.Fatalf("ok %v, err %v", ok, err)
	}
	if len(b.Sheets) != 2 || b.Sheets[0].Name != "Budget" || b.Sheets[1].Name != "Notes" || b.Cut {
		t.Fatalf("sheets: %+v", b)
	}
	want := "Item,\"Cost, \"\"net\"\"\",,Due\nRent,1200.5,3,2025-01-01,TRUE\n\n\n#REF!,2025-01-01 12:00:00\n"
	if got := string(b.Sheets[0].CSV); got != want {
		t.Errorf("sheet 1:\n%q\nwant\n%q", got, want)
	}
	if got := string(b.Sheets[1].CSV); got != "ok\n" {
		t.Errorf("sheet 2: %q", got)
	}
	text := string(b.Text())
	if !strings.Contains(text, "=== Sheet: Budget ===\nItem,") || !strings.Contains(text, "=== Sheet: Notes ===\nok\n") {
		t.Errorf("text:\n%s", text)
	}
}

func TestAnExcelFileIsCutAtTheLimit(t *testing.T) {
	b, _, err := Read(XLSX(t), 20)
	if err != nil || !b.Cut {
		t.Fatalf("not cut: %+v %v", b, err)
	}
	total := 0
	for _, s := range b.Sheets {
		total += len(s.CSV)
	}
	if total > 20 || !strings.Contains(string(b.Text()), "The rest was cut") {
		t.Errorf("%d bytes kept:\n%s", total, b.Text())
	}
}

func TestAnOpenDocumentSheetBecomesCSV(t *testing.T) {
	zr := zipOf(t,
		"mimetype", "application/vnd.oasis.opendocument.spreadsheet",
		"content.xml", `<office:document-content xmlns:office="o" xmlns:table="t" xmlns:text="x"><office:body><office:spreadsheet>
			<table:table table:name="Plan">
			<table:table-row><table:table-cell office:value-type="string"><text:p>Step</text:p></table:table-cell><table:table-cell table:number-columns-repeated="2"/><table:table-cell office:value-type="float" office:value="3"><text:p>3.00</text:p></table:table-cell></table:table-row>
			<table:table-row><table:table-cell><text:p>two</text:p><text:p>lines<text:s text:c="2"/>here</text:p></table:table-cell><table:table-cell table:number-columns-repeated="3"><text:p>x</text:p></table:table-cell><table:table-cell table:number-columns-repeated="16000"/></table:table-row>
			<table:table-row table:number-rows-repeated="2"><table:table-cell/></table:table-row>
			<table:table-row><table:table-cell office:value-type="date" office:date-value="2025-01-01"/></table:table-row>
			<table:table-row table:number-rows-repeated="1048570"><table:table-cell table:number-columns-repeated="1024"/></table:table-row>
			</table:table>
			<table:table table:name="Empty"/>
			</office:spreadsheet></office:body></office:document-content>`)
	b, ok, err := Read(zr, 1<<20)
	if !ok || err != nil || len(b.Sheets) != 2 || b.Sheets[0].Name != "Plan" {
		t.Fatalf("%+v %v %v", b, ok, err)
	}
	want := "Step,,,3.00\n\"two\nlines  here\",x,x,x\n\n\n2025-01-01\n"
	if got := string(b.Sheets[0].CSV); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	if len(b.Sheets[1].CSV) != 0 {
		t.Errorf("empty sheet: %q", b.Sheets[1].CSV)
	}
}

func TestOtherFilesAreNotSpreadsheets(t *testing.T) {
	if _, ok, _ := Read(zipOf(t, "notes/a.md", "# hi", "mimetype", "application/epub+zip"), 1<<20); ok {
		t.Error("a zip of notes is read as a spreadsheet")
	}
	if !Old([]byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1rest")) || Old([]byte("PK\x03\x04")) {
		t.Error("old Office files are not told apart")
	}
	if _, ok, err := Read(zipOf(t, "xl/workbook.xml", "<workbook><sheets/></workbook>"), 1<<20); !ok || err == nil {
		t.Errorf("a workbook without sheets: %v %v", ok, err)
	}
}

func TestDateFormats(t *testing.T) {
	for code, want := range map[string]byte{"yyyy-mm-dd": 'd', "dd/mm/yyyy hh:mm": 'b', "h:mm:ss": 't', "0.00": 0, `0.00" days"`: 0, "[Red]0.0": 0, "[h]:mm": 't', `#,##0\d`: 0} {
		if got := dateFormat(code); got != want {
			t.Errorf("%s: %c, want %c", code, got, want)
		}
	}
}
