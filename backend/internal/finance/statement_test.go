package finance

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/dbgen"
)

var may = time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC)

func TestReadStatement(t *testing.T) {
	const want = "2026-05-02 -1250 Fee X1|2026-05-03 12500000 RENT -|"
	for name, file := range map[string]string{
		"two columns":        "Date,Narration,Chq/Ref No,Withdrawal Amt (INR),Deposit Amt (INR),Balance\n02/05/26,Fee,X1,12.50,,1\n03/05/26,RENT,0000,,\"1,25,000.00\",2\n",
		"headings below":     "HDFC\nMr X,,,\n\nTransaction Date;Description;Ref No./Cheque No.;Debit;Credit;Balance\n2-May-2026;Fee;'X1;12.50;0.00;1\n3 May 2026;RENT;-;;125000;2\n",
		"one amount and way": "Txn Date,Transaction Remarks,Reference No,Amount,Dr/Cr\n2026-05-02,Fee,X1,12.50,DR\n2026-05-03,RENT,,125000.00,CR\n",
		"way in the amount":  "Date,Particulars,Reference,Amount\n02-05-2026,Fee,X1,12.50 Dr\n03-05-2026,RENT,,\"1,25,000.00 (Cr)\"\n",
		"below zero":         "Date,Particulars,Reference,Amount\n02-05-2026,Fee,X1,-12.50\n03-05-2026,RENT,,125000\n",
		"on two pages":       "Date,Narration,Reference,Debit,Credit\n02/05/2026,Fee,X1,12.50,\nPage 1 of 2,,,,\nDate,Narration,Reference,Debit,Credit\n03/05/2026,RENT,,,125000\n",
		"W and D":            "Date,Narration,Reference,Amount,Type\n02/05/2026,Fee,X1,12.50,W\n03/05/2026,RENT,,125000,D\n",
		"D and C":            "Date,Narration,Reference,Amount,Type\n02/05/2026,Fee,X1,12.50,D\n03/05/2026,RENT,,125000,C\n",
		"another type":       "Date,Narration,Reference,Amount,Type\n02/05/2026,Fee,X1,-12.50,CHARGE\n03/05/2026,RENT,,125000,NEFT\n",
		"with a summary":     "Date,Narration,Reference,Debit,Credit\n02/05/2026,Fee,X1,12.50,\n03/05/2026,RENT,,,125000\nStatement summary,,,,\nOpening,Debits,Credits,Count,Closing\n\"1,00,000.00\",12.50,125000.00,2,224987.50\n",
		"with other lines":   "Date,Narration,Reference,Debit,Credit\n,Opening balance,,,\n***,***,***,***,***\n02/05/2026,Fee,X1,12.50,\n,more words about the fee,,,\n03/05/2026,RENT,,,125000\nTotal,,,12.50,125000\nThis is a computer generated statement,,,,\n",
	} {
		lines, err := readStatement([]byte(file), "INR", may)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		got := ""
		for _, l := range lines {
			ref := "-"
			if l.Reference != nil {
				ref = *l.Reference
			}
			got += l.HappenedOn + " " + accounting.Decimal(l.AmountMinor, 0) + " " + l.Description + " " + ref + "|"
		}
		if got != want {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, want)
		}
	}
}

func TestReadStatementFromExcel(t *testing.T) {
	f := excelize.NewFile()
	for cell, value := range map[string]any{
		"A1": "City Bank", "A3": "Value Date", "B3": "Description", "C3": "Withdrawals", "D3": "Deposits",
		"A4": time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC), "B4": "Fee", "C4": 12.5, "A5": "03/05/2026", "B5": "RENT", "D5": 125000,
	} {
		if err := f.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	lines, err := readStatement(b.Bytes(), "INR", may)
	if err != nil || len(lines) != 2 || lines[0].HappenedOn != "2026-05-02" || lines[0].AmountMinor != -1250 || lines[1].AmountMinor != 12500000 {
		t.Fatalf("%v: %+v", err, lines)
	}
}

func TestStatementsThatAreRefused(t *testing.T) {
	head := "Date,Narration,Debit,Credit\n"
	for name, file := range map[string]string{
		"no headings":      "a,b\n1,2\n",
		"no movements":     head,
		"an odd amount":    head + "02/05/2026,x,1.234,\n",
		"no amount":        head + "02/05/2026,x,abc,\n",
		"no day":           head + "32/05/2026,x,1,\n",
		"below other text": head + "02/05/2026,x,1,\nMr X,,,\n03/05/2026,x,1,\n",
		"a damaged line":   head + "02/05/2026,x,1,\n32/05/2026,x,abc,\n03/05/2026,x,1,\n",
		"no direction":     "Date,Narration,Amount\n02/05/2026,x,1\n",
		"unknown way":      "Date,Narration,Amount,Type\n02/05/2026,x,1,CR\n03/05/2026,x,1,XYZ\n",
		"only D":           "Date,Narration,Amount,Type\n02/05/2026,x,1,D\n",
		"both ways":        head + "02/05/2026,x,1,1\n",
		"in the future":    head + "02/06/2026,x,1,\n",
		"month before day": head + "05/19/2026,x,1,\n",
		"a picture":        "\x89PNG\x00\x00",
		"too long":         head + strings.Repeat("02/05/2026,x,1,\n", maxStatementLines+1),
	} {
		if lines, err := readStatement([]byte(file), "INR", may); err == nil {
			t.Errorf("%s was accepted: %d lines", name, len(lines))
		}
	}
}

func TestEqualLinesAreCounted(t *testing.T) {
	lines, err := readStatement([]byte("Date,Narration,Debit,Credit\n02/05/2026,Fee,1,\n02/05/2026,fee,1,\n02/05/2026,Fee,2,\n"), "INR", may)
	if err != nil || lines[0].Occurrence != 1 || lines[1].Occurrence != 2 || lines[2].Occurrence != 1 {
		t.Errorf("%v: %+v", err, lines)
	}
}

func TestMentions(t *testing.T) {
	for text, want := range map[string]bool{
		"NEFT A-101 MAY": true, "a-101": true, "A-1011": false, "BA-101": false, "A-1010 and A-101": true, "A101": false, "": false,
	} {
		if mentions(text, "A-101") != want {
			t.Errorf("%q: %t", text, !want)
		}
	}
	if mentions("anything", "") {
		t.Error("a unit without a code is everywhere")
	}
}

func TestLikely(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 5, d, 0, 0, 0, 0, time.UTC) }
	line := StatementLine{HappenedOn: accounting.Day(day(10)), Description: "UPI/441722100/B-7", AmountMinor: 5000}
	entry := func(minor int64, d int, reference string) dbgen.ListUnmatchedEntriesRow {
		return dbgen.ListUnmatchedEntriesRow{ID: uuid.New(), ChangeMinor: minor, PostedOn: accounting.Day(day(d)), Reference: &reference}
	}
	kinds := func(s []Suggestion) (out string) {
		for _, x := range s {
			out += x.Kind + " " + strings.Join(x.Because, "+") + "|"
		}
		return out
	}
	unit := uuid.New()
	claims := []dbgen.ListOpenClaimsRow{{ID: uuid.New(), UnitID: unit, UnitCode: "B-7", Reference: "4417 22100", AmountMinor: 4900, PaidOn: accounting.Day(day(9))}}
	bills := []dbgen.ListOpenBillsOfBookRow{{ID: uuid.New(), UnitID: unit, UnitCode: "B-7", OpenMinor: 5000}, {ID: uuid.New(), UnitID: uuid.New(), UnitCode: "B-70", OpenMinor: 5000}, {ID: uuid.New(), UnitID: uuid.New(), UnitCode: "B-8", OpenMinor: 1}}
	for name, tc := range map[string]struct {
		entries []dbgen.ListUnmatchedEntriesRow
		claims  []dbgen.ListOpenClaimsRow
		want    string
	}{
		"a report":                {nil, claims, "claim reference+unit+day|bill amount|"},
		"the unit":                {nil, nil, "bill amount+unit|bill amount|"},
		"it is there already":     {[]dbgen.ListUnmatchedEntriesRow{entry(5000, 9, "441722100")}, nil, "entry reference+amount+day|bill amount+unit|bill amount|"},
		"too long ago":            {[]dbgen.ListUnmatchedEntriesRow{entry(5000, 30, "441722100")}, nil, "bill amount+unit|bill amount|"},
		"another amount or way":   {[]dbgen.ListUnmatchedEntriesRow{entry(-5000, 10, "x"), entry(4999, 10, "x")}, nil, "bill amount+unit|bill amount|"},
		"a reference of 2 digits": {[]dbgen.ListUnmatchedEntriesRow{entry(5000, 5, "44")}, nil, "bill amount+unit|entry amount|bill amount|"},
	} {
		if got := kinds(likely(line, tc.entries, tc.claims, bills)); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
	line.AmountMinor = -5000
	if got := likely(line, nil, nil, bills); len(got) != 0 {
		t.Errorf("money that went out pays a bill: %+v", got)
	}
}
