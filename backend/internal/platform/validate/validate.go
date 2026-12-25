// Package validate collects field errors so that a form can show all of them at once.
package validate

import (
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

var (
	codePattern         = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$`)
	currencyPattern     = regexp.MustCompile(`^[A-Z]{3}$`)
	jurisdictionPattern = regexp.MustCompile(`^[A-Z]{2}(-[A-Z0-9]{1,3})?$`)
)

// Clean trims a text that may be left out, and turns an empty one into nil.
func Clean(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}

// Plate gives a registration number one spelling: capital letters and digits.
func Plate(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, s)
}

type Validator struct{ details []apperr.Detail }

func (v *Validator) Check(ok bool, field, message string) {
	if !ok {
		v.details = append(v.details, apperr.Detail{Field: field, Message: message})
	}
}

func (v *Validator) Text(field, value string, limit int) {
	n := utf8.RuneCountInString(value)
	v.Check(strings.TrimSpace(value) != "", field, "This is required.")
	v.Check(n <= limit, field, "This is too long.")
}

// Optional checks the length of a text that may be left out.
func (v *Validator) Optional(field string, value *string, limit int) {
	v.Check(value == nil || utf8.RuneCountInString(*value) <= limit, field, "This is too long.")
}

// Date needs a day that a register of people and property can hold.
func (v *Validator) Date(field string, d pgtype.Date) {
	v.Check(d.Valid, field, "Choose a date.")
	v.Check(!d.Valid || plausible(d), field, "Choose a date between 1900 and 2200.")
}

// Period checks a first day and an optional end, which is the first day no longer included.
func (v *Validator) Period(fromField string, from pgtype.Date, untilField string, until pgtype.Date) {
	v.Date(fromField, from)
	if until.Valid {
		v.Date(untilField, until)
		v.Check(!from.Valid || until.Time.After(from.Time), untilField, "Choose a date after the start.")
	}
}

func plausible(d pgtype.Date) bool {
	return d.InfinityModifier == pgtype.Finite && d.Time.Year() >= 1900 && d.Time.Year() <= 2200
}

func (v *Validator) Email(field, value string) {
	addr, err := mail.ParseAddress(value)
	v.Check(err == nil && addr.Address == value && len(value) <= 254, field, "Enter a valid email address.")
}

func (v *Validator) Code(field, value string) {
	v.Check(codePattern.MatchString(value), field, "Use 3 to 50 lowercase letters, numbers or hyphens.")
}

func (v *Validator) Currency(field, value string) {
	v.Check(currencyPattern.MatchString(value), field, "Use a three-letter currency code, such as INR.")
}

func (v *Validator) Jurisdiction(field, value string) {
	v.Check(jurisdictionPattern.MatchString(value), field, "Use a country or region code, such as IN-KA.")
}

func (v *Validator) Timezone(field, value string) {
	_, err := time.LoadLocation(value)
	v.Check(err == nil && value != "" && value != "Local", field, "Use a timezone name, such as Asia/Kolkata.")
}

func (v *Validator) OneOf(field, value string, allowed ...string) {
	v.Check(slices.Contains(allowed, value), field, "Choose one of: "+strings.Join(allowed, ", ")+".")
}

// Err returns nil when every check passed.
func (v *Validator) Err() error {
	if len(v.details) == 0 {
		return nil
	}
	return apperr.Invalid(v.details...)
}
