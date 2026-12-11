package main

import (
	"archive/zip"
	"bufio"
	"fmt"
	kflate "github.com/klauspost/compress/flate"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The CSV files use a comma. Excel set to a region that writes 0,5 (most of
// Europe) expects a semicolon and opens them with every row in column A. So each
// round also gets round.xlsx: the same tables, one sheet each, which opens the
// same way everywhere. Written with the standard library only.

// xlsxMaxRows is the number of rows of an Excel sheet, header included.
const xlsxMaxRows = 1 << 20

type sheet struct {
	name string // sheet name, also the CSV file name without ".csv"
	rows [][]string
}

// Cell styles of styles.xml.
const (
	styleNormal = 0
	styleHeader = 1 // bold
	styleInt    = 2 // number format "0": no 4.3E+11 for long ids
)

// A number is written as a number only when Excel keeps it exactly (15 digits)
// and it has no leading zero; anything else stays text.
var plainNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

func cellNumber(s string) (isNum, longInt bool) {
	if !plainNumber.MatchString(s) {
		return false, false
	}
	digits := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits > 15 {
		return false, false
	}
	return true, !strings.Contains(s, ".") && digits > 11
}

// zipTime makes the file the same for the same tables.
var zipTime = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

func writeXLSX(path string, sheets []sheet) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 1<<20)
	if err := encodeXLSX(bw, sheets); err != nil {
		f.Close()
		return err
	}
	if err := bw.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// xlsxLevel is the compression of the xlsx files: the fast deflate of
// klauspost/compress, already used to read the replays.
const xlsxLevel = 3

func encodeXLSX(w io.Writer, sheets []sheet) error {
	z := zip.NewWriter(w)
	z.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return kflate.NewWriter(out, xlsxLevel)
	})
	add := func(name string, write func(io.Writer) error) error {
		fw, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: zipTime})
		if err != nil {
			return err
		}
		return write(fw)
	}
	text := func(s string) func(io.Writer) error {
		return func(w io.Writer) error { _, err := io.WriteString(w, s); return err }
	}

	var types, rels, list, names strings.Builder
	for i, s := range sheets {
		n := i + 1
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, n, n)
		fmt.Fprintf(&list, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlText(s.name), n, n)
		if len(s.rows) > 0 && len(s.rows[0]) > 0 {
			fmt.Fprintf(&names, `<definedName name="_xlnm._FilterDatabase" localSheetId="%d" hidden="1">'%s'!$A$1:$%s$%d</definedName>`,
				i, strings.ReplaceAll(xmlText(s.name), "'", "''"), column(len(s.rows[0])-1), len(s.rows))
		}
	}
	stylesID := len(sheets) + 1

	files := []struct {
		name  string
		write func(io.Writer) error
	}{
		{"[Content_Types].xml", text(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			types.String() + `</Types>`)},
		{"_rels/.rels", text(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`)},
		{"xl/workbook.xml", text(xmlHeader + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets>` + list.String() + `</sheets>` + definedNames(names.String()) + `</workbook>`)},
		{"xl/_rels/workbook.xml.rels", text(xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			rels.String() +
			fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, stylesID) +
			`</Relationships>`)},
		{"xl/styles.xml", text(xmlHeader + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
			`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
			`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
			`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
			`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
			`<cellXfs count="3"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
			`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>` +
			`<xf numFmtId="1" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs>` +
			`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
			`</styleSheet>`)},
	}
	for i, s := range sheets {
		s := s
		files = append(files, struct {
			name  string
			write func(io.Writer) error
		}{fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), func(w io.Writer) error { return writeSheet(w, s.rows) }})
	}
	for _, f := range files {
		if err := add(f.name, f.write); err != nil {
			return err
		}
	}
	return z.Close()
}

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

func definedNames(s string) string {
	if s == "" {
		return ""
	}
	return "<definedNames>" + s + "</definedNames>"
}

// writeSheet writes one worksheet: header in bold and frozen, a filter on the
// header, columns as wide as their content.
func writeSheet(w io.Writer, rows [][]string) error {
	ncol := 0
	for _, r := range rows {
		ncol = max(ncol, len(r))
	}
	widths := make([]int, ncol)
	for _, r := range rows {
		for j, v := range r {
			widths[j] = max(widths[j], min(utf8.RuneCountInString(v), 50))
		}
	}

	var b strings.Builder
	b.WriteString(xmlHeader + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	if len(rows) > 1 {
		b.WriteString(`<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`)
	}
	if ncol > 0 {
		b.WriteString("<cols>")
		for j, wd := range widths {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, j+1, j+1, wd+3)
		}
		b.WriteString("</cols>")
	}
	b.WriteString("<sheetData>")
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	b.Reset()
	// The rows are written through one buffer, without a string per cell.
	cols := make([]string, ncol)
	for j := range cols {
		cols[j] = column(j)
	}
	buf := make([]byte, 0, 1<<17)
	for i, r := range rows {
		if len(buf) > 1<<16 {
			if _, err := w.Write(buf); err != nil {
				return err
			}
			buf = buf[:0]
		}
		buf = append(buf, `<row r="`...)
		buf = strconv.AppendInt(buf, int64(i+1), 10)
		buf = append(buf, `">`...)
		for j, v := range r {
			if v == "" {
				continue
			}
			buf = append(buf, `<c r="`...)
			buf = append(buf, cols[j]...)
			buf = strconv.AppendInt(buf, int64(i+1), 10)
			buf = append(buf, '"')
			if i == 0 {
				buf = append(buf, ` t="inlineStr" s="`...)
				buf = strconv.AppendInt(buf, styleHeader, 10)
				buf = append(buf, `"><is><t xml:space="preserve">`...)
				buf = appendXMLText(buf, v)
				buf = append(buf, `</t></is></c>`...)
				continue
			}
			if isNum, long := cellNumber(v); isNum {
				style := styleNormal
				if long {
					style = styleInt
				}
				buf = append(buf, ` s="`...)
				buf = strconv.AppendInt(buf, int64(style), 10)
				buf = append(buf, `"><v>`...)
				buf = append(buf, v...)
				buf = append(buf, `</v></c>`...)
				continue
			}
			if v == "true" || v == "false" {
				bit := byte('0')
				if v == "true" {
					bit = '1'
				}
				buf = append(buf, ` t="b"><v>`...)
				buf = append(buf, bit)
				buf = append(buf, `</v></c>`...)
				continue
			}
			buf = append(buf, ` t="inlineStr"><is><t xml:space="preserve">`...)
			buf = appendXMLText(buf, v)
			buf = append(buf, `</t></is></c>`...)
		}
		buf = append(buf, `</row>`...)
	}
	if _, err := w.Write(buf); err != nil {
		return err
	}
	b.WriteString("</sheetData>")
	if len(rows) > 0 && ncol > 0 {
		fmt.Fprintf(&b, `<autoFilter ref="A1:%s%d"/>`, column(ncol-1), len(rows))
	}
	b.WriteString("</worksheet>")
	_, err := io.WriteString(w, b.String())
	return err
}

// column turns 0, 1, … 26 into A, B, … AA.
func column(j int) string {
	s := ""
	for j++; j > 0; j = (j - 1) / 26 {
		s = string(rune('A'+(j-1)%26)) + s
	}
	return s
}

// xmlText escapes s for XML and drops the characters XML 1.0 cannot hold.
// appendXMLText appends xmlText(s) to b.
func appendXMLText(b []byte, s string) []byte {
	clean := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; c == '&' || c == '<' || c == '>' || c == '"' || c < 0x20 || c >= 0x80 {
			clean = false
			break
		}
	}
	if clean {
		return append(b, s...)
	}
	return append(b, xmlText(s)...)
}

func xmlText(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch {
		case c == '&':
			b.WriteString("&amp;")
		case c == '<':
			b.WriteString("&lt;")
		case c == '>':
			b.WriteString("&gt;")
		case c == '"':
			b.WriteString("&quot;")
		case c == '\t' || c == '\n' || c == '\r':
			b.WriteRune(c)
		case c < 0x20 || c == 0xFFFE || c == 0xFFFF || c == utf8.RuneError:
			// not allowed in XML
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}
