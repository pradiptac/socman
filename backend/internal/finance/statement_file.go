package finance

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/sheet"
)

// Every bank names the columns of its statements in its own way, and most write the name of the account and
// the address above them. So the file is searched for a row of headings, and the columns are known by these names.
var statementColumns = map[string][]string{
	"day":         {"transactiondate", "txndate", "trandate", "date", "postdate", "postingdate", "valuedate", "valuedt"},
	"description": {"narration", "description", "particulars", "transactiondescription", "transactionremarks", "transactionparticulars", "transactiondetails", "details", "remarks"},
	"reference": {
		"chqrefno", "chqrefnumber", "refnochequeno", "refnochqno", "referenceno", "referencenumber", "reference", "refno", "utrno", "utr",
		"chequeno", "chequenumber", "chqno", "instrumentid", "instrumentno", "transactionid", "tranid",
	},
	"out": {"withdrawalamt", "withdrawalamount", "withdrawals", "withdrawal", "debitamount", "debitamt", "debits", "debit", "paidout", "withdrawaldr", "dr"},
	"in":  {"depositamt", "depositamount", "deposits", "deposit", "creditamount", "creditamt", "credits", "credit", "paidin", "depositcr", "cr"},
	"any": {"transactionamount", "amount", "txnamount"},
	"way": {"drcr", "crdr", "debitcredit", "transactiontype", "type"},
}

const (
	maxStatement      = 5 << 20
	maxStatementLines = 5000
	// headingWithin is how many lines may stand above the headings.
	headingWithin = 60
)

// bankLine is what the bank says about one movement.
type bankLine struct {
	Position    int     `json:"position"`
	HappenedOn  string  `json:"happened_on"`
	Description string  `json:"description"`
	Reference   *string `json:"reference"`
	// AmountMinor is above zero for money that came in.
	AmountMinor int64 `json:"amount_minor"`
	Occurrence  int   `json:"occurrence"`

	day time.Time
}

// headings finds the row that names the columns, and where each of them is.
func headings(lines [][]string) (at int, columns map[string]int) {
	for i, line := range lines[:min(len(lines), headingWithin)] {
		found := map[string]int{}
		for kind, names := range statementColumns {
			best := len(names)
			for j, cell := range line {
				name := sheet.Heading(cell)
				for _, name := range []string{name, strings.TrimSuffix(name, "inr"), strings.TrimSuffix(name, "rs")} {
					if k := slices.Index(names, name); k >= 0 && k < best {
						best, found[kind] = k, j
					}
				}
			}
		}
		has := func(kind string) bool { _, ok := found[kind]; return ok }
		if has("day") && has("description") && (has("in") && has("out") || has("any")) {
			return i, found
		}
	}
	return -1, nil
}

var statementDays = []string{
	"2/1/06", "2-1-06", "2.1.06", "2-Jan-06", "2 Jan 06", "2/Jan/2006", "2/1/2006 15:04:05", "2-1-2006 15:04:05", "2/1/2006 15:04", "2-1-2006 15:04",
	"2006-01-02 15:04:05", "2 Jan 2006 15:04:05", "2-Jan-2006 15:04:05", "2/1/2006 3:04:05 PM", "2006-01-02T15:04:05Z07:00",
}

// amount reads a number as banks write it, such as 1,25,000.00 or 500.00 Cr. An empty cell is zero.
func amount(cell string, digits int) (minor int64, side string, ok bool) {
	text := strings.ToLower(strings.NewReplacer(",", "", " ", "", "₹", "", "inr", "", "INR", "", "Rs.", "").Replace(cell))
	for _, s := range []string{"cr", "dr"} {
		for _, end := range []string{s + ".", "(" + s + ")", s} {
			if rest, cut := strings.CutSuffix(text, end); cut {
				text, side = rest, s
				break
			}
		}
	}
	if text == "" || text == "-" {
		return 0, side, true
	}
	if strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")") {
		text = "-" + text[1:len(text)-1]
	}
	n, err := strconv.ParseFloat(text, 64)
	units := n * math.Pow10(digits)
	if err != nil || math.IsNaN(n) || math.Abs(units) > accounting.MaxAmount || math.Abs(units-math.Round(units)) > 0.001 {
		return 0, side, false
	}
	return int64(math.Round(units)), side, true
}

// ways tells what the bank calls money that came in and money that went out. Some write D for a debit, others
// for a deposit, so what stands for the other direction decides. Known is false for a column that says something
// else, such as NEFT or UPI.
func ways(lines [][]string, column int) (in, out []string, known bool) {
	in, out = []string{"cr", "c", "credit", "deposit", "dep"}, []string{"dr", "debit", "withdrawal", "wdl", "w"}
	for _, line := range lines {
		if column >= len(line) {
			continue
		}
		way := sheet.Heading(line[column])
		switch way {
		case "c", "cr", "credit":
			return in, append(out, "d"), true
		case "w", "wdl", "withdrawal":
			return append(in, "d"), out, true
		}
		known = known || slices.Contains(in, way) || slices.Contains(out, way)
	}
	return in, out, known
}

// likeADay is what was meant to be a day, even if there is none like it.
var likeADay = regexp.MustCompile(`^\d{1,4}[-/. ][0-9A-Za-z]{1,9}[-/. ]\d{2,4}\b`)

// readStatement takes the file of a bank apart. One line that cannot be read refuses all of it, because a
// statement with a hole would be worse than none.
func readStatement(body []byte, currency string, today time.Time) ([]bankLine, error) {
	lines, excel, err := sheet.Lines(body)
	if err != nil {
		return nil, err
	}
	at, columns := headings(lines)
	if at < 0 {
		return nil, sheet.Unreadable("The headings of this file are not known. It needs a line with the columns Date, Description, Withdrawal and Deposit.")
	}
	digits := accounting.Decimals(currency)
	var out []bankLine
	var problems []apperr.Detail
	wrong := func(line int, message string) {
		if len(problems) < 10 {
			problems = append(problems, apperr.Detail{Field: "file", Message: fmt.Sprintf("Line %d: %s", line, message)})
		}
	}
	same := map[string]int{}
	var waysIn, waysOut []string
	wayColumn, hasWay := columns["way"]
	if hasWay {
		waysIn, waysOut, hasWay = ways(lines[at+1:], wayColumn)
	}
	// ended says that something stood below the last movement that is none. directed says that the file tells
	// money that came in from money that went out.
	ended, directed := false, columns["in"] != columns["out"]
	for i, line := range lines[at+1:] {
		number := at + 2 + i
		cell := func(kind string) string {
			if j, ok := columns[kind]; ok && j < len(line) {
				return sheet.Clean(line[j])
			}
			return ""
		}
		outMinor, _, okOut := amount(cell("out"), digits)
		inMinor, _, okIn := amount(cell("in"), digits)
		anyMinor, side, okAny := amount(cell("any"), digits)
		readable := okOut && okIn && okAny
		text := cell("day")
		if text == "" {
			continue // The rest of a long description, or a total.
		}
		day, isDay := sheet.Day(text, excel, statementDays...)
		if !isDay {
			moves := !readable || outMinor != 0 || inMinor != 0 || anyMinor != 0
			switch name := sheet.Heading(text); {
			case likeADay.MatchString(text) && moves:
				wrong(number, "“"+sheet.Short(text)+"” is not a day.")
			case len(out) == 0 && strings.ContainsAny(text, "0123456789") && readable && moves:
				wrong(number, "“"+sheet.Short(text)+"” is not a day.")
			case name == sheet.Heading(lines[at][columns["day"]]) || strings.HasPrefix(name, "page"):
				// The headings again on the next page.
			default:
				ended = ended || len(out) > 0 // Such as a summary or the address of the branch.
			}
			continue
		}
		if !readable {
			wrong(number, "The amount cannot be read.")
			continue
		}
		total := abs(inMinor) - abs(outMinor)
		if way := sheet.Heading(cell("way")); anyMinor != 0 {
			total = anyMinor
			switch {
			case side == "dr" || side == "" && slices.Contains(waysOut, way):
				total, directed = -abs(anyMinor), true
			case side == "cr" || slices.Contains(waysIn, way):
				total, directed = abs(anyMinor), true
			case hasWay && anyMinor > 0:
				wrong(number, "It is not clear whether this money came in or went out.")
				continue
			case anyMinor < 0:
				directed = true
			}
		}
		if total == 0 {
			continue // Such as the balance at the start.
		}
		if ended {
			wrong(number, "This movement stands below other text. Delete the lines between the movements, and try again.")
			continue
		}
		if inMinor != 0 && outMinor != 0 {
			wrong(number, "There is a withdrawal and a deposit in the same line.")
			continue
		}
		if day.After(today) {
			wrong(number, "This day is in the future. Check that the day stands before the month.")
			continue
		}
		b := bankLine{Position: len(out) + 1, HappenedOn: day.Format(time.DateOnly), Description: cut(cell("description"), 500), AmountMinor: total, day: day}
		if ref := strings.TrimLeft(cut(sheet.Plain(cell("reference")), 80), "'"); strings.Trim(ref, "0-") != "" {
			b.Reference = &ref
		}
		key := fmt.Sprint(b.HappenedOn, "|", total, "|", strings.ToLower(b.Description), "|", strings.ToLower(orEmpty(b.Reference)))
		same[key]++
		b.Occurrence = same[key]
		out = append(out, b)
	}
	switch {
	case len(problems) > 0:
		return nil, apperr.Invalid(problems...)
	case len(out) == 0:
		return nil, sheet.Unreadable("This file holds no movements below the headings.")
	case !directed:
		return nil, sheet.Unreadable("This file does not say which money came in and which went out. Take one with the columns Withdrawal and Deposit.")
	case len(out) > maxStatementLines:
		return nil, sheet.Unreadable(fmt.Sprintf("This file has more than %d lines. Take a shorter time.", maxStatementLines))
	}
	return out, nil
}

func abs(n int64) int64 { return max(n, -n) }

func cut(text string, limit int) string {
	if r := []rune(text); len(r) > limit {
		return string(r[:limit])
	}
	return text
}

func orEmpty(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}
