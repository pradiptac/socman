// Package sheet takes apart the tables that people upload: Excel workbooks and CSV files. What they mean is for
// the module that asked for them.
package sheet

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

const (
	// maxUnpacked keeps a small file from growing into a huge one.
	maxUnpacked = 40 << 20
	// maxLine is where reading stops, however empty the rows are.
	maxLine = 20_000
)

// Unreadable reports what is wrong with a file as a whole.
func Unreadable(message string) error {
	return apperr.Invalid(apperr.Detail{Field: "file", Message: message})
}

// parsing keeps the memory within bounds: unpacking takes more than the file itself.
var parsing = make(chan struct{}, 3)

// Lines returns the cells of the first table of a file. Excel tells that dates may be numbers of days.
func Lines(body []byte) (lines [][]string, excel bool, err error) {
	parsing <- struct{}{}
	defer func() { <-parsing }()
	excel = bytes.HasPrefix(body, []byte("PK\x03\x04"))
	switch {
	case excel:
		lines, err = readExcel(body)
	case bytes.HasPrefix(body, []byte("\xD0\xCF\x11\xE0")):
		return nil, false, Unreadable("This is an old or protected Excel file. Save it as .xlsx without a password, and try again.")
	default:
		lines, err = readCSV(body)
	}
	return lines, excel, err
}

// maxCells is how many cells a line may have. A workbook of some KB can name a cell far to the right in every
// line, which would take gigabytes.
const maxCells = 200

// narrow drops the empty cells at the end of a line, with the memory they take.
func narrow(cells []string) ([]string, error) {
	n := len(cells)
	for n > 0 && strings.TrimSpace(cells[n-1]) == "" {
		n--
	}
	if n > maxCells {
		return nil, Unreadable("This file has too many columns. Keep only those that are needed.")
	}
	if n == len(cells) {
		return cells, nil
	}
	return slices.Clone(cells[:n]), nil
}

func readExcel(body []byte) (lines [][]string, err error) {
	broken := Unreadable("This file cannot be read. Save it again as an Excel workbook (.xlsx) and try again.")
	defer func() {
		// The library has stumbled over damaged files before. One upload must not cost more than itself.
		if recover() != nil {
			lines, err = nil, broken
		}
	}()
	f, err := excelize.OpenReader(bytes.NewReader(body), excelize.Options{RawCellValue: true, UnzipSizeLimit: maxUnpacked, UnzipXMLSizeLimit: maxUnpacked})
	if err != nil {
		return nil, broken
	}
	defer func() { _ = f.Close() }()
	names := f.GetSheetList()
	if len(names) == 0 {
		return nil, broken
	}
	rows, err := f.Rows(names[0])
	if err != nil {
		return nil, broken
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if len(lines) >= maxLine {
			return nil, Unreadable("This file has too many lines. Delete the empty ones at the end, or split it.")
		}
		cells, err := rows.Columns()
		if err != nil {
			return nil, broken
		}
		if cells, err = narrow(cells); err != nil {
			return nil, err
		}
		lines = append(lines, cells)
	}
	return lines, nil
}

func readCSV(body []byte) ([][]string, error) {
	body = bytes.TrimPrefix(body, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return nil, Unreadable("Choose an Excel workbook (.xlsx), or a CSV file saved as “CSV UTF-8”.")
	}
	r := csv.NewReader(bytes.NewReader(body))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	// The mark that parts the cells is the one that a line near the top has most of. An address above the
	// headings may hold others.
	most := 0
	for i, line := range bytes.SplitN(body, []byte("\n"), 62) {
		for _, mark := range []rune{',', ';', '\t'} {
			if n := bytes.Count(line, []byte(string(mark))); n > most && i < 60 {
				most, r.Comma = n, mark
			}
		}
	}
	var lines [][]string
	for {
		cells, err := r.Read()
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return nil, Unreadable("This file cannot be read as CSV. Save it as an Excel workbook (.xlsx) and try again.")
		}
		if cells, err = narrow(cells); err != nil {
			return nil, err
		}
		// The reader skips empty lines, but people count them.
		at, _ := r.FieldPos(0)
		if at > maxLine {
			return nil, Unreadable("This file has too many lines. Delete the empty ones at the end, or split it.")
		}
		for len(lines) < at-1 {
			lines = append(lines, nil)
		}
		lines = append(lines, cells)
	}
}

// Clean makes one line of a cell, without the odd characters that come along when text is copied.
func Clean(cell string) string {
	return strings.Join(strings.FieldsFunc(cell, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\u200B' || r == '\uFEFF' }), " ")
}

// Heading compares names without regard to case, stars, dots and spaces.
func Heading(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '%' {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// Short cuts a text so that a message can repeat it.
func Short(text string) string {
	if r := []rune(text); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return text
}

var scientific = regexp.MustCompile(`^-?\d(\.\d+)?E[+-]?\d+$`)

// Plain writes a long number, such as a phone number, out in full. Excel may store it as 9.8E+9.
func Plain(cell string) string {
	if scientific.MatchString(cell) {
		if n, err := strconv.ParseFloat(cell, 64); err == nil && math.Abs(n) < 1e15 {
			return strconv.FormatFloat(n, 'f', -1, 64)
		}
	}
	return cell
}

var dateForms = []string{"2006-01-02", "2/1/2006", "2-1-2006", "2.1.2006", "2 Jan 2006", "2 January 2006", "2-Jan-2006"}

// Day reads a day, written with the day first or as 2026-12-31. More forms are tried after the usual ones.
func Day(value string, excel bool, more ...string) (time.Time, bool) {
	var day time.Time
	if n, err := strconv.ParseFloat(value, 64); err == nil && excel && n >= 1 && n < 200_000 {
		day, _ = excelize.ExcelDateToTime(math.Floor(n), false)
	}
	for _, form := range append(dateForms[:len(dateForms):len(dateForms)], more...) {
		if d, err := time.Parse(form, value); err == nil && day.IsZero() {
			day = d
		}
	}
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC), day.Year() >= 1900
}
