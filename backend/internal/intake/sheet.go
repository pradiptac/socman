package intake

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/xuri/excelize/v2"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

const (
	maxFile    = 5 << 20
	maxRows    = 3000
	maxColumns = 40
	// maxUnpacked keeps a small file from growing into a huge one.
	maxUnpacked = 40 << 20
	// maxLine is where reading stops, however empty the rows are.
	maxLine = 20_000
)

// column is one heading that a file may have, in any order.
type column struct {
	name string
	// also lists other headings for the same thing.
	also     []string
	required bool
}

// row is one line of the file, by the names of the columns.
type row struct {
	number int
	cells  map[string]string
}

// sheet holds the rows of a file and collects what is wrong with them.
type sheet struct {
	rows []row
	*Report
	// excel says that dates may be numbers of days.
	excel bool
}

func unreadable(message string) error {
	return apperr.Invalid(apperr.Detail{Field: "file", Message: message})
}

// parsing keeps the memory within bounds: unpacking takes more than the file itself.
var parsing = make(chan struct{}, 3)

// read takes the rows of an Excel or CSV file apart. What is wrong with the file as a whole is an error.
func read(body []byte, columns []column) (*sheet, error) {
	parsing <- struct{}{}
	defer func() { <-parsing }()
	var lines [][]string
	var err error
	excel := bytes.HasPrefix(body, []byte("PK\x03\x04"))
	switch {
	case excel:
		lines, err = readExcel(body)
	case bytes.HasPrefix(body, []byte("\xD0\xCF\x11\xE0")):
		return nil, unreadable("This is an old or protected Excel file. Save it as .xlsx without a password, and try again.")
	default:
		lines, err = readCSV(body)
	}
	if err != nil {
		return nil, err
	}
	s := &sheet{Report: &Report{Problems: []Problem{}}, excel: excel}
	return s, s.fill(lines, columns)
}

func readExcel(body []byte) (lines [][]string, err error) {
	broken := unreadable("This file cannot be read. Save it again as an Excel workbook (.xlsx) and try again.")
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
			return nil, unreadable("This file has too many lines. Delete the empty ones at the end, or split it.")
		}
		cells, err := rows.Columns()
		if err != nil {
			return nil, broken
		}
		lines = append(lines, cells)
	}
	return lines, nil
}

func readCSV(body []byte) ([][]string, error) {
	body = bytes.TrimPrefix(body, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return nil, unreadable("Choose an Excel workbook (.xlsx), or a CSV file saved as “CSV UTF-8”.")
	}
	first, _, _ := bytes.Cut(bytes.TrimLeft(body, "\r\n"), []byte("\n"))
	r := csv.NewReader(bytes.NewReader(body))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	for _, mark := range []rune{';', '\t'} {
		if bytes.Count(first, []byte(string(mark))) > bytes.Count(first, []byte(string(r.Comma))) {
			r.Comma = mark
		}
	}
	var lines [][]string
	for {
		cells, err := r.Read()
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return nil, unreadable("This file cannot be read as CSV. Save it as an Excel workbook (.xlsx) and try again.")
		}
		// The reader skips empty lines, but people count them.
		at, _ := r.FieldPos(0)
		if at > maxLine {
			return nil, unreadable("This file has too many lines. Delete the empty ones at the end, or split it.")
		}
		for len(lines) < at-1 {
			lines = append(lines, nil)
		}
		lines = append(lines, cells)
	}
}

// clean makes one line of a cell, without the odd characters that come along when text is copied.
func clean(cell string) string {
	return strings.Join(strings.FieldsFunc(cell, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\u200B' || r == '\uFEFF' }), " ")
}

// heading compares names without regard to case, stars, dots and spaces.
func heading(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '%' {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

var scientific = regexp.MustCompile(`^-?\d(\.\d+)?E[+-]?\d+$`)

func (s *sheet) fill(lines [][]string, columns []column) error {
	start := slices.IndexFunc(lines, func(l []string) bool {
		return slices.ContainsFunc(l, func(c string) bool { return clean(c) != "" })
	})
	if start < 0 {
		return unreadable("This file is empty.")
	}
	if len(lines[start]) > maxColumns {
		return unreadable("This file has too many columns. Start from the empty table on this page.")
	}
	byHeading := map[string]string{}
	for _, c := range columns {
		byHeading[heading(c.name)] = c.name
		for _, a := range c.also {
			byHeading[heading(a)] = c.name
		}
	}
	names, used := make([]string, len(lines[start])), map[string]bool{}
	for i, text := range lines[start] {
		if text = clean(text); text == "" {
			continue
		}
		name, ok := byHeading[heading(text)]
		switch {
		case !ok:
			s.wrong(start+1, short(text), "This column is not known. Rename it like in the empty table, or delete it.")
		case used[name]:
			s.wrong(start+1, name, "This column is there twice.")
		default:
			names[i], used[name] = name, true
		}
	}
	for _, c := range columns {
		if c.required && !used[c.name] {
			s.wrong(start+1, c.name, "This column is missing.")
		}
	}
	for i, line := range lines[start+1:] {
		r := row{number: start + 2 + i, cells: map[string]string{}}
		for j, cell := range line {
			if cell = clean(cell); cell == "" {
				continue
			}
			if j >= len(names) || names[j] == "" {
				if j >= len(names) || clean(lines[start][j]) == "" {
					s.wrong(r.number, "", "“"+short(cell)+"” stands in a column without a heading.")
				}
				continue
			}
			if s.excel && scientific.MatchString(cell) {
				// Excel may store a long number, such as a phone number, in this form.
				if n, err := strconv.ParseFloat(cell, 64); err == nil && math.Abs(n) < 1e15 {
					cell = strconv.FormatFloat(n, 'f', -1, 64)
				}
			}
			r.cells[names[j]] = cell
		}
		if len(r.cells) > 0 {
			s.rows = append(s.rows, r)
		}
	}
	s.Rows = len(s.rows)
	if s.Rows == 0 && s.ProblemCount == 0 {
		return unreadable("This file holds no rows below the headings.")
	}
	if s.Rows > maxRows {
		return unreadable(fmt.Sprintf("This file has %d rows. Split it into files of at most %d.", s.Rows, maxRows))
	}
	return nil
}

func short(text string) string {
	if r := []rune(text); len(r) > 40 {
		return string(r[:40]) + "…"
	}
	return text
}

// text reads a cell with at most limit characters.
func (s *sheet) text(r row, name string, limit int, required bool) string {
	value := r.cells[name]
	switch {
	case value == "" && required:
		s.wrong(r.number, name, "Fill this in.")
	case utf8.RuneCountInString(value) > limit:
		s.wrong(r.number, name, fmt.Sprintf("This is too long. Use at most %d characters.", limit))
		return ""
	}
	return value
}

func (s *sheet) optional(r row, name string, limit int) *string {
	if value := s.text(r, name, limit, false); value != "" {
		return &value
	}
	return nil
}

func (s *sheet) yes(r row, name string) bool {
	switch strings.ToLower(r.cells[name]) {
	case "yes", "y", "1", "true", "x":
		return true
	case "no", "n", "0", "false", "", "-":
		return false
	default:
		s.wrong(r.number, name, "Write yes or no.")
		return false
	}
}

// number reads an amount with at most two decimals. A comma may group thousands, as in 1,25,000.50.
func (s *sheet) number(r row, name string) (hundredths int64, ok bool) {
	value := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(r.cells[name], "₹"), "Rs."))
	if value == "" {
		return 0, false
	}
	if at := strings.LastIndexByte(value, ','); at >= 0 && !strings.Contains(value[at:], ".") && len(value)-at != 4 {
		s.wrong(r.number, name, "Write this number with a point for decimals, like 1250.50.")
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", ""), 64)
	rounded := math.Round(n * 100)
	switch {
	case err != nil || math.IsNaN(n) || math.IsInf(n, 0):
		s.wrong(r.number, name, "“"+short(value)+"” is not a number.")
	case math.Abs(rounded) > 1e14:
		s.wrong(r.number, name, "This number is too large.")
	case math.Abs(n*100-rounded) > 0.001:
		s.wrong(r.number, name, "Use at most two decimals.")
	default:
		return int64(rounded), true
	}
	return 0, false
}

var dateForms = []string{"2006-01-02", "2/1/2006", "2-1-2006", "2.1.2006", "2 Jan 2006", "2 January 2006", "2-Jan-2006"}

// since reads a first day, written with the day first or as 2026-12-31. A two-digit year could mean anything.
func (s *sheet) since(r row, otherwise, latest time.Time) pgtype.Date {
	value := r.cells["Since"]
	if value == "" {
		return pgtype.Date{Time: otherwise, Valid: true}
	}
	var day time.Time
	if n, err := strconv.ParseFloat(value, 64); err == nil && s.excel && n >= 1 && n < 200_000 {
		day, _ = excelize.ExcelDateToTime(math.Floor(n), false)
	}
	for _, form := range dateForms {
		if d, err := time.Parse(form, value); err == nil && day.IsZero() {
			day = d
		}
	}
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	switch {
	case day.Year() < 1900:
		s.wrong(r.number, "Since", "Write the day like 31/12/2020 or 2020-12-31.")
	case day.After(latest):
		s.wrong(r.number, "Since", "This day is in the future.")
	default:
		return pgtype.Date{Time: day, Valid: true}
	}
	return pgtype.Date{Time: otherwise, Valid: true}
}

// choice reads one of some words. An empty cell gives the first.
func (s *sheet) choice(r row, name string, words []string, same map[string]string) string {
	value := strings.ToLower(r.cells[name])
	if value == "" {
		return words[0]
	}
	if other, ok := same[value]; ok {
		value = other
	}
	if !slices.Contains(words, value) {
		s.wrong(r.number, name, "“"+short(value)+"” is not known. Write one of: "+strings.Join(words, ", ")+".")
		return ""
	}
	return value
}
