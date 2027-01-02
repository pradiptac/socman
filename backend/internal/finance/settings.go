package finance

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// UPI is how a payer's phone knows whom to pay, how much and for what. The money goes from the payer's bank to
// the society's, and nothing here learns that it did.
type UPI struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Link opens a payment application, also as a QR code.
	Link string `json:"link"`
}

// Look is how the society wants its bills.
type Look struct {
	Colour  *string `json:"colour"`
	Footer  *string `json:"footer"`
	HasLogo bool    `json:"has_logo"`
}

// logoOf says whose logo stands on a receipt: that of the book, or of the society. A club never has the one of the society.
func logoOf(b dbgen.FinanceBook) string {
	switch {
	case b.LogoFileID != nil:
		return "book"
	case b.ClubID != nil:
		return "none"
	default:
		return "society"
	}
}

func lookOf(b dbgen.FinanceBook) Look { return Look{b.BillColour, b.BillFooter, b.LogoFileID != nil} }

// inLink writes a space as %20: payment applications show a plus sign as it is.
func inLink(text string) string { return strings.ReplaceAll(url.QueryEscape(text), "+", "%20") }

func payWithUPI(b dbgen.FinanceBook, i dbgen.FinanceInvoice, unit string) *UPI {
	if b.UpiID == nil || b.UpiName == nil || i.Status != published || i.OpenMinor <= 0 {
		return nil
	}
	note := fmt.Sprintf("Bill %s %s", *i.Label, unit)
	return &UPI{*b.UpiID, *b.UpiName, "upi://pay?pa=" + *b.UpiID + "&pn=" + inLink(*b.UpiName) +
		"&am=" + accounting.Decimal(i.OpenMinor, accounting.Decimals(b.Currency)) + "&cu=" + b.Currency + "&tn=" + inLink(note)}
}

// BillSettings is what a society decides about its bills.
type BillSettings struct {
	UPIID   *string `json:"upi_id"`
	UPIName *string `json:"upi_name"`
	// AutoBillDay is the day of the month on which the bills are prepared. Null leaves that to the office.
	AutoBillDay *int16 `json:"auto_bill_day"`
	// What a household pays when it moves in or out. Null means nothing.
	MoveInMinor   *int64     `json:"move_in_minor"`
	MoveOutMinor  *int64     `json:"move_out_minor"`
	MoveAccountID *uuid.UUID `json:"move_account_id"`
	Colour        *string    `json:"colour"`
	Footer        *string    `json:"footer"`
	// Prefix stands before the number of every bill that goes out from now on, such as LV/. Older ones keep theirs.
	Prefix  string `json:"prefix"`
	Version int32  `json:"version"`
}

type CurrentBillSettings struct {
	BillSettings
	HasLogo bool `json:"has_logo"`
}

func (s *Service) BillSettings(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out CurrentBillSettings, err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.BookManage, func(_ *dbgen.Queries, b dbgen.FinanceBook) error {
		if b.ClubID != nil {
			return apperr.NotFound("book")
		}
		out = CurrentBillSettings{BillSettings{
			b.UpiID, b.UpiName, b.AutoBillDay, b.MoveInMinor, b.MoveOutMinor, b.MoveAccountID, b.BillColour, b.BillFooter, b.BillPrefix, b.Version,
		}, b.LogoFileID != nil}
		return nil
	})
	return out, err
}

var (
	upiID  = regexp.MustCompile(`^[A-Za-z0-9._-]{2,255}@[A-Za-z][A-Za-z0-9.-]{1,63}$`)
	colour = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	// A digit at the end would run into the number.
	prefix = regexp.MustCompile(`^([A-Z0-9][A-Z0-9/-]{0,10})?[A-Z/-]$`)
)

func (in *BillSettings) check(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) error {
	in.UPIID, in.UPIName, in.Footer = validate.Clean(in.UPIID), validate.Clean(in.UPIName), validate.Clean(in.Footer)
	if in.Colour = validate.Clean(in.Colour); in.Colour != nil {
		in.Colour = ptr(strings.ToLower(*in.Colour))
	}
	in.Prefix = strings.ToUpper(strings.TrimSpace(in.Prefix))
	var v validate.Validator
	v.Check(in.Prefix == "" || prefix.MatchString(in.Prefix) && in.Prefix[0] != '/' && in.Prefix[0] != '-', "prefix", "Use up to 12 letters, digits, / and -. Start with a letter or digit, and end with a letter, / or -.")
	v.Check(in.UPIID == nil || upiID.MatchString(*in.UPIID), "upi_id", "Enter the UPI address of the society, like society@bank.")
	v.Check(in.UPIID == nil || b.Currency == "INR", "upi_id", "UPI works only for bills in rupees.")
	v.Check((in.UPIID == nil) == (in.UPIName == nil), "upi_name", "Enter the UPI address and the name that the bank has for it.")
	v.Optional("upi_name", in.UPIName, 99)
	v.Check(in.AutoBillDay == nil || *in.AutoBillDay >= 1 && *in.AutoBillDay <= 28, "auto_bill_day", "Choose a day from 1 to 28.")
	v.Check(in.MoveInMinor == nil || *in.MoveInMinor > 0 && *in.MoveInMinor <= accounting.MaxAmount, "move_in_minor", "Enter more than zero.")
	v.Check(in.MoveOutMinor == nil || *in.MoveOutMinor > 0 && *in.MoveOutMinor <= accounting.MaxAmount, "move_out_minor", "Enter more than zero.")
	if in.MoveInMinor == nil && in.MoveOutMinor == nil {
		in.MoveAccountID = nil
	} else {
		v.Check(in.MoveAccountID != nil, "move_account_id", "Choose which income this is.")
	}
	v.Check(in.Colour == nil || colour.MatchString(*in.Colour), "colour", "Choose a colour.")
	v.Optional("footer", in.Footer, 500)
	if err := v.Err(); err != nil {
		return err
	}
	if in.MoveAccountID == nil {
		return nil
	}
	return postable(ctx, q, b.ID, *in.MoveAccountID, "move_account_id", accounting.Income)
}

func same[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func (s *Service) SetBillSettings(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in BillSettings) error {
	return accounting.ChangeBook(ctx, s.db, p, bookID, authorization.BookManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if b.ClubID != nil {
			return apperr.NotFound("book")
		}
		if err := in.check(ctx, q, b); err != nil {
			return err
		}
		row := dbgen.UpdateBillSettingsParams{
			UpiID: in.UPIID, UpiName: in.UPIName, AutoBillDay: in.AutoBillDay, AutoBillBy: b.AutoBillBy, AutoBilledMonth: b.AutoBilledMonth,
			MoveInMinor: in.MoveInMinor, MoveOutMinor: in.MoveOutMinor, MoveAccountID: in.MoveAccountID, BillColour: in.Colour, BillFooter: in.Footer, BillPrefix: in.Prefix,
			ID: bookID, Version: in.Version,
		}
		if in.AutoBillDay == nil {
			row.AutoBillBy = nil
		} else if !same(in.AutoBillDay, b.AutoBillDay) {
			today, err := accounting.Today(ctx, q, b.SocietyID)
			if err != nil {
				return err
			}
			row.AutoBillBy = &p.UserID
			if day := today.Time; int(*in.AutoBillDay) < day.Day() { // Its day is over, so it starts next month.
				row.AutoBilledMonth = accounting.Day(day.AddDate(0, 0, 1-day.Day()))
			}
		}
		if err := accounting.One(q.UpdateBillSettings(ctx, row)); err != nil {
			return err
		}
		moved := !same(in.UPIID, b.UpiID)
		if moved {
			// Whoever changes this address could send the money of everybody elsewhere.
			if err := accounting.TellDeciders(ctx, q, p, b, notification.Announcement{
				Title: "The UPI address on the bills was changed. Check that it is the society's own", Path: "/book-settings", SubjectType: "book", SubjectID: bookID,
			}); err != nil {
				return err
			}
		}
		return accounting.Record(ctx, q, p, b, "finance.bill_settings.update", "book", bookID, b.Name, map[string]any{
			"upi_id_changed": moved, "upi_id": in.UPIID, "auto_bill_day": in.AutoBillDay, "move_in_minor": in.MoveInMinor, "move_out_minor": in.MoveOutMinor, "prefix": in.Prefix,
		})
	})
}

func (s *Service) putLogo(rec endpoint.Record) httpx.HandlerFunc {
	load := func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.FinanceBook, error) {
		b, err := accounting.Load(ctx, q, p, id, authorization.BookManage, "book")
		if err == nil && b.ClubID != nil {
			err = apperr.NotFound("book")
		}
		return b, err
	}
	return s.shelf.AttachPhoto(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		b, err := load(ctx, q, p, id)
		return b.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		b, err := load(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := q.SetBookLogo(ctx, dbgen.SetBookLogoParams{FileID: &fileID, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.bill_settings.set_logo", "book", id, b.Name, map[string]any{"file_id": fileID})
	})
}

func (s *Service) RemoveLogo(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return accounting.ChangeBook(ctx, s.db, p, id, authorization.BookManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if b.LogoFileID == nil {
			return apperr.NotFound("logo")
		}
		if err := q.SetBookLogo(ctx, dbgen.SetBookLogoParams{ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.bill_settings.remove_logo", "book", id, b.Name, nil)
	})
}

// getLogo is for everyone who may get a bill of this book.
func (s *Service) getLogo(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		b, err := readable(ctx, q, p, id)
		return b.LogoFileID, err
	})
}
