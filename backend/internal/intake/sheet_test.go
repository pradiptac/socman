package intake

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

var testColumns = []column{{name: "Unit", also: []string{"Flat"}, required: true}, {name: "To pay"}, {name: "Since"}, {name: "Phone"}, {name: "Owner"}}

func TestReadCSV(t *testing.T) {
	for name, file := range map[string]string{
		"commas":           "Unit,To pay,Since\nA-1,\"1,25,000.50\",31/12/2020\n",
		"semicolons, BOM":  "\uFEFFFlat;TO PAY *;since\r\nA-1;125000.5;2020-12-31\r\n",
		"tabs, empty rows": "\n\nunit\tto pay\tsince\n\nA-1\t ₹125000.50\t31-Dec-2020\n\n",
	} {
		s, err := read([]byte(file), testColumns, maxRows)
		if err != nil || s.ProblemCount > 0 || len(s.rows) != 1 {
			t.Fatalf("%s: %v %+v", name, err, s)
		}
		r := s.rows[0]
		if n, ok := s.number(r, "To pay"); !ok || n != 12_500_050 {
			t.Errorf("%s: read %d", name, n)
		}
		if d := s.since(r, time.Time{}, time.Now()); d.Time.Format(time.DateOnly) != "2020-12-31" {
			t.Errorf("%s: read %v", name, d)
		}
		if want := map[string]int{"commas": 2, "semicolons, BOM": 2, "tabs, empty rows": 5}[name]; r.number != want {
			t.Errorf("%s: row %d, want %d", name, r.number, want)
		}
	}
}

func TestReadExcel(t *testing.T) {
	f := excelize.NewFile()
	for cell, value := range map[string]any{
		"A2": "Unit", "B2": "Since", "C2": "Phone", "D2": "To pay",
		"A3": 101, "B3": time.Date(2021, 4, 1, 0, 0, 0, 0, time.UTC), "C3": 9876543210, "D3": 1250.1,
	} {
		if err := f.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	s, err := read(b.Bytes(), testColumns, maxRows)
	if err != nil || s.ProblemCount > 0 || len(s.rows) != 1 {
		t.Fatalf("%v %+v", err, s)
	}
	r := s.rows[0]
	amount, _ := s.number(r, "To pay")
	if r.number != 3 || r.cells["Unit"] != "101" || r.cells["Phone"] != "9876543210" || amount != 125_010 ||
		s.since(r, time.Time{}, time.Now()).Time.Format(time.DateOnly) != "2021-04-01" {
		t.Errorf("read %+v, amount %d, problems %v", r, amount, s.Problems)
	}
}

func TestWholeFileRefused(t *testing.T) {
	for name, file := range map[string]string{
		"empty":           "",
		"only headings":   "Unit,Phone\n",
		"old Excel":       "\xD0\xCF\x11\xE0abc",
		"not a workbook":  "PK\x03\x04abc",
		"a picture":       "\x89PNG\x00\x00",
		"other encoding":  "Unit\nCaf\xe9\n",
		"too many rows":   "Unit\n" + strings.Repeat("A\n", maxRows+1),
		"many empty rows": "Unit\n" + strings.Repeat("\n", 20_000) + "A\n",
		"many columns":    strings.Repeat("Unit,", maxColumns+1),
	} {
		if _, err := read([]byte(file), testColumns, maxRows); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestMistakes(t *testing.T) {
	s, err := read([]byte("Flat,Flat,Colour\nA-1,A-2,red\nA-3,,,x\n"), testColumns, maxRows)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range s.Problems {
		got = append(got, p.Column+": "+p.Message)
	}
	if want := "Unit: This column is there twice.|Colour: This column is not known. Rename it like in the empty table, or delete it.|: “x” stands in a column without a heading."; strings.Join(got, "|") != want {
		t.Errorf("got %v", got)
	}

	s, _ = read([]byte("Unit,To pay,Since,Owner\nA,twelve,01/13/2020,maybe\nB,\"12,50\",1/1/2999,no\nC,1.005,01/02/20,\nD,-5,,yes\n"), testColumns, maxRows)
	for _, r := range s.rows {
		s.number(r, "To pay")
		s.since(r, time.Time{}, time.Now())
		s.yes(r, "Owner")
	}
	if s.ProblemCount != 7 {
		t.Errorf("found %d: %+v", s.ProblemCount, s.Problems)
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte("Unit,To pay\nA,1\n"))
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(_ *testing.T, body []byte) {
		if s, err := read(body, testColumns, maxRows); err == nil {
			for _, r := range s.rows {
				s.number(r, "To pay")
				s.since(r, time.Time{}, time.Now())
			}
		}
	})
}
