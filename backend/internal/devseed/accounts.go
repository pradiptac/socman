package devseed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// office is someone in Lakeview, as after signing in.
func office(ctx context.Context, q *dbgen.Queries, email string) (*authorization.Principal, error) {
	u, err := q.GetUserByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	societies, err := q.ListUserContexts(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	p := &authorization.Principal{UserID: u.ID, DisplayName: u.DisplayName, Context: authorization.ContextSociety, MFAEnrolled: true, MFAVerifiedAt: &now}
	for _, c := range societies {
		if c.SocietyID != nil && c.SocietyName == "Lakeview Residency" {
			p.TenantID, p.SocietyID = *c.TenantID, *c.SocietyID
		}
	}
	return p, authorization.LoadGrants(ctx, q, p)
}

// ownLimit is up to which amount one person enters something in Lakeview without a second one.
const ownLimit = 100_000

// accounts opens the books of Lakeview and works in them for three months. It goes through the services, so
// that everything is posted the way it is in real use.
func accounts(ctx context.Context, db *database.DB) error {
	var tara, anita, oscar *authorization.Principal
	units := map[string]uuid.UUID{}
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		if tara, err = office(ctx, q, "treasurer@example.com"); err != nil {
			return err
		}
		if anita, err = office(ctx, q, "accountant@example.com"); err != nil {
			return err
		}
		if oscar, err = office(ctx, q, "owner@example.com"); err != nil {
			return err
		}
		rows, err := q.ListUnitsToBill(ctx, dbgen.ListUnitsToBillParams{Day: on(2026, time.January, 1), SocietyID: tara.SocietyID})
		for _, u := range rows {
			units[u.Code] = u.ID
		}
		return err
	}); err != nil {
		return err
	}
	books, bills := accounting.NewService(db), finance.NewService(db, nil)
	s := &seeder{ctx: ctx}

	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return err
	}
	y, m, d := time.Now().In(loc).Date()
	today, this := time.Date(y, m, d, 0, 0, 0, 0, time.UTC), time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	first := this.AddDate(0, -2, 0)
	year := time.Date(first.Year(), time.April, 1, 0, 0, 0, 0, time.UTC)
	if first.Before(year) {
		year = year.AddDate(-1, 0, 0)
	}
	date := func(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }
	// Nothing happens in the future, not even on the first days of a month.
	past := func(t time.Time) pgtype.Date {
		if t.After(today) {
			t = today
		}
		return date(t)
	}

	book, err := books.OpenBook(ctx, tara, tara.SocietyID, accounting.NewBook{
		LegalEntity:  accounting.LegalEntity{Name: "Lakeview Residency Owners Association", RegistrationNumber: ptr("BLR/2016/0423")},
		YearStartsOn: date(year),
	})
	if did(s, book, err); s.err != nil {
		return s.err
	}
	if !today.AddDate(0, 2, 0).Before(year.AddDate(1, 0, 0)) {
		did(s, book, books.AddYear(ctx, tara, book))
	}
	did(s, book, books.UpdateBook(ctx, tara, book, accounting.BookChange{
		Rules: accounting.Rules{
			PaymentDetails: ptr("Transfer to Lakeview Residency Owners Association, City Bank, account 0000 0000 4321.\nPut your unit in the reference."),
			DueDays:        9, OwnEntryLimitMinor: ownLimit, LateFeeKind: accounting.NoLateFee,
		},
		LegalEntity: accounting.LegalEntity{Name: "Lakeview Residency Owners Association", RegistrationNumber: ptr("BLR/2016/0423")}, Version: 1,
	}))
	bank, err := books.AddMoneyAccount(ctx, anita, book, accounting.NewMoneyAccount{Name: "City Bank", Kind: "bank", BankName: ptr("City Bank, Lake Road"), Ending: ptr("4321")})
	did(s, bank, err)
	chart, err := books.Accounts(ctx, anita, book)
	if did(s, chart, err); s.err != nil {
		return s.err
	}
	account := map[string]uuid.UUID{}
	for _, a := range chart {
		account[a.Name] = a.ID
	}
	entry := func(day time.Time, narration, debit, credit string, amount int64, post bool) {
		id, err := books.AddJournal(ctx, anita, book, accounting.NewJournal{
			PostedOn: past(day), Narration: narration, Lines: []accounting.Line{{AccountID: account[debit], DebitMinor: amount}, {AccountID: account[credit], CreditMinor: amount}},
		}, "")
		if did(s, id, err); post && s.err == nil {
			s.err = books.PostJournal(ctx, tara, id, accounting.Seen{Version: 1})
		}
	}
	entry(first, "Balance of the bank when the books were opened", "City Bank", "Opening balances", 41_850_000, true)
	entry(first, "Cash when the books were opened", "Cash in hand", "Opening balances", 1_200_000, true)

	charge := func(name, method string, amount int64, own ...finance.UnitAmount) {
		in := finance.NewCharge{Name: name, AccountID: account["Maintenance charges"], Method: method, AmountMinor: &amount, Units: own, FirstMonth: date(first)}
		id, err := bills.AddCharge(ctx, anita, book, in, "")
		did(s, id, err)
	}
	charge("Maintenance", "per_sq_ft", 325)
	charge("Water", "per_unit", 25_000)
	charge("Second parking space", "by_unit", 0, finance.UnitAmount{UnitID: units["A-101"], AmountMinor: 50_000}, finance.UnitAmount{UnitID: units["A-103"], AmountMinor: 50_000})
	send := func(in finance.NewRun, approve bool) {
		if s.err != nil {
			return
		}
		id, err := bills.PrepareRun(ctx, anita, book, in, "")
		if did(s, id, err); s.err != nil {
			return
		}
		if did(s, id, bills.SubmitRun(ctx, anita, id)); approve && s.err == nil {
			s.err = bills.ApproveRun(ctx, tara, id)
		}
	}
	send(finance.NewRun{Title: "Dues from before", IssueOn: date(first), Extra: []finance.Extra{{
		Description: "Unpaid when the books were opened", AccountID: account["Opening balances"],
		Units: []finance.UnitAmount{{UnitID: units["A-201"], AmountMinor: 642_000}, {UnitID: units["A-101"], AmountMinor: 180_000}},
	}}}, true)
	for month := range 3 {
		start := first.AddDate(0, month, 0)
		send(finance.NewRun{Month: date(start), IssueOn: date(start)}, true)
	}

	pay := func(unit, payer, method string, reference *string, day time.Time, amount int64) uuid.UUID {
		if s.err != nil {
			return uuid.Nil
		}
		id, err := bills.RecordPayment(ctx, anita, book, finance.NewPayment{
			UnitID: units[unit], Payer: payer, MoneyAccountID: bank, Method: method, Reference: reference, ReceivedOn: past(day), AmountMinor: amount,
		}, "")
		return did(s, id, err)
	}
	const flat = 888*325 + 25_000 // 82.5 square metres
	pay("A-101", "Omana Owner", "transfer", ptr("NEFT 88201"), first.AddDate(0, 0, 5), 180_000+flat+50_000)
	pay("A-101", "Oscar Owner", "upi", ptr("4471 2208 9013"), first.AddDate(0, 1, 8), 200_000)
	pay("A-103", "Prem President", "transfer", ptr("NEFT 88240"), first.AddDate(0, 0, 7), flat+50_000)
	pay("A-103", "Prem President", "transfer", ptr("NEFT 90117"), first.AddDate(0, 1, 6), flat+50_000)
	for month := range 2 {
		pay("A-102", "Tara Treasurer", "cheque", ptr(fmt.Sprintf("00451%d", month)), first.AddDate(0, month, 4), flat)
	}
	ahead := pay("B-201", "Hema Host", "transfer", ptr("NEFT 87110"), first.AddDate(0, 0, 3), 2_000_000)

	spend := func(day time.Time, payee, what, on, method string, amount int64) {
		if s.err != nil {
			return
		}
		id, err := bills.RecordExpense(ctx, anita, book, finance.NewExpense{
			PaidOn: past(day), Payee: payee, Description: what, AccountID: account[on], MoneyAccountID: bank, Method: method, AmountMinor: amount,
		}, "")
		if did(s, id, err); s.err == nil && amount > ownLimit {
			s.err = bills.ApproveExpense(ctx, tara, id)
		}
	}
	for month := range 2 {
		start := first.AddDate(0, month, 0)
		name := start.Format("January")
		spend(start.AddDate(0, 0, 27), "Safe Hands Security", "Guards in "+name, "Security", "transfer", 4_800_000)
		spend(start.AddDate(0, 0, 27), "Shine Services", "Cleaning in "+name, "Cleaning", "transfer", 1_650_000)
		spend(start.AddDate(0, 0, 18), "City Power", "Shared electricity in "+name, "Electricity and water", "transfer", 1_824_000+int64(month)*73_500)
		spend(start.AddDate(0, 0, 28), "City Bank", "Account fee", "Bank charges", "other", 11_800)
	}
	spend(first.AddDate(0, 1, 12), "Swift Lift Services", "New door roller for the lift in Aster", "Repairs and maintenance", "transfer", 740_000)

	did(s, book, bills.SetBillSettings(ctx, tara, book, finance.BillSettings{
		UPIID: ptr("lakeview.owners@citybank"), UPIName: ptr("Lakeview Residency Owners Association"), Colour: ptr("#0f5f8f"),
		Footer: ptr("Questions about this bill? Write to the office before it is due."), Version: 2,
	}))
	gas, err := bills.AddMeter(ctx, anita, book, finance.NewMeter{Name: "Gas", Measure: "m³"})
	did(s, gas, err)
	for month, used := range []int64{0, 11_400} {
		var in finance.NewReadings
		in.ReadOn = date(first.AddDate(0, month, 0))
		for i, unit := range []string{"A-101", "A-102", "A-103"} {
			in.Readings = append(in.Readings, finance.NewReading{UnitID: units[unit], Milli: int64(i+3)*104_250 + used})
		}
		if s.err == nil {
			s.err = bills.AddReadings(ctx, anita, gas, in)
		}
	}
	if s.err == nil {
		id, err := bills.TakeDeposit(ctx, anita, book, finance.NewDeposit{
			UnitID: units["A-102"], Purpose: "New kitchen", Payer: "Tara Treasurer", MoneyAccountID: bank, Method: "transfer",
			Reference: ptr("NEFT 89310"), ReceivedOn: past(first.AddDate(0, 0, 20)), AmountMinor: 2_500_000,
		}, "")
		did(s, id, err)
	}
	if s.err == nil {
		id, err := bills.ReportPayment(ctx, oscar, book, finance.NewClaim{
			UnitID: units["A-101"], Method: "upi", Reference: "5310 4482 7719", PaidOn: past(this.AddDate(0, 0, 1)), AmountMinor: 100_000,
		}, "")
		did(s, id, err)
	}

	// Something waits for each of them.
	entry(today, "Interest that the bank paid", "City Bank", "Interest from the bank", 312_400, false)
	send(finance.NewRun{Title: "Party in the clubhouse", IssueOn: date(today), Extra: []finance.Extra{{
		Description: "Use of the clubhouse for a party", AccountID: account["Other income"], Units: []finance.UnitAmount{{UnitID: units["B-201"], AmountMinor: 350_000}},
	}}}, false)
	if s.err != nil {
		return s.err
	}
	id, err := bills.RequestCorrection(ctx, anita, book, finance.NewCorrection{
		Kind: "refund", SubjectID: ahead, Reason: "Hema paid ahead by mistake and asked for part of it back.", AmountMinor: 500_000,
		MoneyAccountID: &bank, Method: ptr("transfer"),
	}, "")
	did(s, id, err)
	return s.err
}
