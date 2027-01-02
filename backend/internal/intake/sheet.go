package intake

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/platform/sheet"
)

const (
	maxFile = 5 << 20
	maxRows = 3000
	// A month of bills has to be one file, with several rows for each unit.
	maxBillRows = 30000
	maxColumns  = 40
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

// table holds the rows of a file and collects what is wrong with them.
type table struct {
	rows []row
	*Report
	// excel says that dates may be numbers of days.
	excel bool
}

// read takes the rows of an Excel or CSV file apart. What is wrong with the file as a whole is an error.
func read(body []byte, columns []column, most int) (*table, error) {
	lines, excel, err := sheet.Lines(body)
	if err != nil {
		return nil, err
	}
	s := &table{Report: &Report{Problems: []Problem{}}, excel: excel}
	return s, s.fill(lines, columns, most)
}

func (s *table) fill(lines [][]string, columns []column, most int) error {
	start := slices.IndexFunc(lines, func(l []string) bool {
		return slices.ContainsFunc(l, func(c string) bool { return sheet.Clean(c) != "" })
	})
	if start < 0 {
		return sheet.Unreadable("This file is empty.")
	}
	if len(lines[start]) > maxColumns {
		return sheet.Unreadable("This file has too many columns. Start from the empty table on this page.")
	}
	byHeading := map[string]string{}
	for _, c := range columns {
		for _, other := range inOthers()[c.name] {
			byHeading[sheet.Heading(other)] = c.name
		}
		for _, a := range c.also {
			byHeading[sheet.Heading(a)] = c.name
		}
	}
	for _, c := range columns {
		byHeading[sheet.Heading(c.name)] = c.name
	}
	names, used := make([]string, len(lines[start])), map[string]bool{}
	for i, text := range lines[start] {
		if text = sheet.Clean(text); text == "" {
			continue
		}
		name, ok := byHeading[sheet.Heading(text)]
		switch {
		case !ok:
			s.wrong(start+1, sheet.Short(text), "This column is not known. Rename it like in the empty table, or delete it.")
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
			if cell = sheet.Clean(cell); cell == "" {
				continue
			}
			if j >= len(names) || names[j] == "" {
				if j >= len(names) || sheet.Clean(lines[start][j]) == "" {
					s.wrong(r.number, "", "“"+sheet.Short(cell)+"” stands in a column without a heading.")
				}
				continue
			}
			if s.excel {
				cell = sheet.Plain(cell)
			}
			r.cells[names[j]] = cell
		}
		if len(r.cells) > 0 {
			s.rows = append(s.rows, r)
		}
	}
	s.Rows = len(s.rows)
	if s.Rows == 0 && s.ProblemCount == 0 {
		return sheet.Unreadable("This file holds no rows below the headings.")
	}
	if s.Rows > most {
		return sheet.Unreadable(fmt.Sprintf("This file has %d rows. Split it into files of at most %d.", s.Rows, most))
	}
	return nil
}

// text reads a cell with at most limit characters.
func (s *table) text(r row, name string, limit int, required bool) string {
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

func (s *table) optional(r row, name string, limit int) *string {
	if value := s.text(r, name, limit, false); value != "" {
		return &value
	}
	return nil
}

func (s *table) yes(r row, name string) bool {
	value := strings.ToLower(r.cells[name])
	if word, ok := english(value, "yes", "no"); ok {
		value = word
	}
	switch value {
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
func (s *table) number(r row, name string) (hundredths int64, ok bool) {
	return s.decimal(r, name, 2)
}

// decimal reads a number with so many decimals at most, as a whole number of its smallest parts.
func (s *table) decimal(r row, name string, places int) (parts int64, ok bool) {
	scale := math.Pow10(places)
	value := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(r.cells[name], "₹"), "Rs."))
	if value == "" {
		return 0, false
	}
	if at := strings.LastIndexByte(value, ','); at >= 0 && !strings.Contains(value[at:], ".") && len(value)-at != 4 {
		s.wrong(r.number, name, "Write this number with a point for decimals, like 1250.50.")
		return 0, false
	}
	n, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", ""), 64)
	rounded := math.Round(n * scale)
	switch {
	case err != nil || math.IsNaN(n) || math.IsInf(n, 0):
		s.wrong(r.number, name, "“"+sheet.Short(value)+"” is not a number.")
	case math.Abs(rounded) > 1e14:
		s.wrong(r.number, name, "This number is too large.")
	case math.Abs(n*scale-rounded) > 0.001:
		s.wrong(r.number, name, map[int]string{2: "Use at most two decimals.", 3: "Use at most three decimals."}[places])
	default:
		return int64(rounded), true
	}
	return 0, false
}

// since reads a first day. An empty cell gives another one.
func (s *table) since(r row, otherwise, latest time.Time) pgtype.Date {
	if r.cells["Since"] == "" {
		return pgtype.Date{Time: otherwise, Valid: true}
	}
	if day := s.day(r, "Since", latest); day.Valid {
		return day
	}
	return pgtype.Date{Time: otherwise, Valid: true}
}

// day reads a day that is not after the latest, written with the day first or as 2026-12-31. A two-digit year could
// mean anything.
func (s *table) day(r row, name string, latest time.Time) pgtype.Date {
	value := r.cells[name]
	day, ok := sheet.Day(value, s.excel)
	switch {
	case value == "":
		s.wrong(r.number, name, "Fill this in.")
	case !ok:
		s.wrong(r.number, name, "Write the day like 31/12/2020 or 2020-12-31.")
	case day.After(latest):
		s.wrong(r.number, name, "This day is in the future.")
	default:
		return pgtype.Date{Time: day, Valid: true}
	}
	return pgtype.Date{}
}

// choice reads one of some words. An empty cell gives the first.
func (s *table) choice(r row, name string, words []string, same map[string]string) string {
	value := strings.ToLower(r.cells[name])
	if value == "" {
		return words[0]
	}
	if other, ok := same[value]; ok {
		value = other
	} else if word, ok := english(value, words...); ok {
		value = word
	}
	if !slices.Contains(words, value) {
		s.wrong(r.number, name, "“"+sheet.Short(value)+"” is not known. Write one of: "+strings.Join(words, ", ")+".")
		return ""
	}
	return value
}
