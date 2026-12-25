// Package validate collects field errors so that a form can show all of them at once.
package validate

import (
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

var (
	codePattern         = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$`)
	currencyPattern     = regexp.MustCompile(`^[A-Z]{3}$`)
	jurisdictionPattern = regexp.MustCompile(`^[A-Z]{2}(-[A-Z0-9]{1,3})?$`)
)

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
