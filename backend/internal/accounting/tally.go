package accounting

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// A file that Tally imports: first the accounts, which it calls ledgers, and then the entries as vouchers. Every
// voucher carries the ID of its entry, so that Tally can recognise one that it has already. See ADR-0051.
type tallyFile struct {
	XMLName  xml.Name       `xml:"ENVELOPE"`
	Request  string         `xml:"HEADER>TALLYREQUEST"`
	Report   string         `xml:"BODY>IMPORTDATA>REQUESTDESC>REPORTNAME"`
	Messages []tallyMessage `xml:"BODY>IMPORTDATA>REQUESTDATA>TALLYMESSAGE"`
}

type tallyMessage struct {
	UDF     string        `xml:"xmlns:UDF,attr"`
	Ledger  *tallyLedger  `xml:"LEDGER"`
	Voucher *tallyVoucher `xml:"VOUCHER"`
}

type tallyLedger struct {
	Name   string `xml:"NAME,attr"`
	Action string `xml:"ACTION,attr"`
	Named  string `xml:"NAME.LIST>NAME"`
	Parent string `xml:"PARENT"`
}

type tallyVoucher struct {
	RemoteID  string       `xml:"REMOTEID,attr"`
	Type      string       `xml:"VCHTYPE,attr"`
	Action    string       `xml:"ACTION,attr"`
	Date      string       `xml:"DATE"`
	GUID      string       `xml:"GUID"`
	Narration string       `xml:"NARRATION"`
	TypeName  string       `xml:"VOUCHERTYPENAME"`
	Number    int32        `xml:"VOUCHERNUMBER"`
	Lines     []tallyEntry `xml:"ALLLEDGERENTRIES.LIST"`
}

type tallyEntry struct {
	Ledger string `xml:"LEDGERNAME"`
	// Debits are "deemed positive" and written below zero. That is how Tally has it.
	Debit  string `xml:"ISDEEMEDPOSITIVE"`
	Amount string `xml:"AMOUNT"`
}

const tallyUDF = "TallyUDF"

// tallyGroup is the group of Tally that an account goes into. The accountant can move it there.
func tallyGroup(a dbgen.ExportEntriesRow) string {
	purpose := deref(a.Purpose)
	switch {
	case deref(a.MoneyKind) == "cash":
		return "Cash-in-Hand"
	case a.MoneyKind != nil:
		return "Bank Accounts"
	case purpose == Dues || purpose == Payers:
		return "Sundry Debtors"
	case purpose == Vendors:
		return "Sundry Creditors"
	case purpose == FixedDeposits:
		return "Deposits (Asset)"
	}
	return map[string]string{
		Asset: "Current Assets", Liability: "Current Liabilities", Equity: "Capital Account", Income: "Direct Incomes", Expense: "Indirect Expenses",
	}[a.AccountType]
}

// tallyType tells receipts, payments and moves between bank accounts from everything else, as Tally does.
func tallyType(lines []dbgen.ExportEntriesRow) string {
	in, out, other := false, false, false
	for _, l := range lines {
		in = in || l.MoneyKind != nil && l.DebitMinor > 0
		out = out || l.MoneyKind != nil && l.CreditMinor > 0
		other = other || l.MoneyKind == nil
	}
	switch {
	case in && out && !other:
		return "Contra"
	case in && !out:
		return "Receipt"
	case out && !in:
		return "Payment"
	}
	return "Journal"
}

func tally(rows []dbgen.ExportEntriesRow, currency string) ([]byte, int, error) {
	file := tallyFile{Request: "Import Data", Report: "Vouchers"}
	known := map[string]bool{}
	for _, r := range rows {
		if !known[r.AccountName] {
			known[r.AccountName] = true
			file.Messages = append(file.Messages, tallyMessage{UDF: tallyUDF, Ledger: &tallyLedger{r.AccountName, "Create", r.AccountName, tallyGroup(r)}})
		}
	}
	digits, entries := Decimals(currency), 0
	for from := 0; from < len(rows); {
		until := from
		for until < len(rows) && rows[until].ID == rows[from].ID {
			until++
		}
		e, lines := rows[from], rows[from:until]
		kind := tallyType(lines)
		v := &tallyVoucher{
			RemoteID: e.ID.String(), Type: kind, Action: "Create", Date: e.PostedOn.Time.Format("20060102"), GUID: e.ID.String(),
			Narration: e.Narration, TypeName: kind, Number: e.Number,
		}
		for _, l := range lines {
			entry := tallyEntry{l.AccountName, "No", Decimal(l.CreditMinor, digits)}
			if l.DebitMinor > 0 {
				entry.Debit, entry.Amount = "Yes", Decimal(-l.DebitMinor, digits)
			}
			v.Lines = append(v.Lines, entry)
		}
		file.Messages = append(file.Messages, tallyMessage{UDF: tallyUDF, Voucher: v})
		from, entries = until, entries+1
	}
	out, err := xml.MarshalIndent(file, "", " ")
	return append([]byte(xml.Header), out...), entries, err
}

func (s *Service) exportTally(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		days := span(r)
		file, err := s.Tally(r.Context(), authorization.FromContext(r.Context()), id, days)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tally-%s-%s.xml"`,
			days.From.Time.Format(time.DateOnly), days.Until.Time.Format(time.DateOnly)))
		_, _ = w.Write(file) //nolint:gosec // A download, and no page. If the client is gone, there is no one left to tell.
		return nil
	}
}

func (s *Service) Tally(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, days Span) (file []byte, err error) {
	err = InBook(ctx, s.db, p, bookID, authorization.ReportExport, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if err := days.check(true); err != nil {
			return err
		}
		rows, err := q.ExportEntries(ctx, dbgen.ExportEntriesParams{BookID: bookID, FromDay: days.From, UntilDay: days.Until})
		if err != nil {
			return err
		}
		var entries int
		if file, entries, err = tally(rows, b.Currency); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.report.export", "book", b.ID, b.Name, map[string]any{"from": days.From, "until": days.Until, "entries": entries, "for": "tally"})
	})
	return file, err
}
