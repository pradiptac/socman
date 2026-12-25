package accounting

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Ways in which money moves.
var methods = []string{"transfer", "upi", "cheque", "cash", "other"}

const cheque = "cheque"

// MoneyMoved checks what a payment, an expense, a refund and money of a club have in common.
func MoneyMoved(v *validate.Validator, method string, reference *string, amount int64) *string {
	reference = validate.Clean(reference)
	v.OneOf("method", method, methods...)
	v.Optional("reference", reference, 80)
	v.Check(method != cheque || reference != nil, "reference", "Enter the number of the cheque.")
	v.Check(amount > 0, "amount_minor", "Enter more than zero.")
	v.Check(amount <= MaxAmount, "amount_minor", "This is too much.")
	return reference
}

// NotInFuture checks the day on which money moved.
func NotInFuture(v *validate.Validator, field string, day, today pgtype.Date) {
	v.Date(field, day)
	v.Check(!day.Time.After(today.Time), field, "Choose a day that is not in the future.")
}
