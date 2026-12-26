package accounting

import "testing"

func TestCellIsNoFormula(t *testing.T) {
	for text, want := range map[string]string{
		"":                 "",
		"Guards in May":    "Guards in May",
		`=HYPERLINK("x")`:  `'=HYPERLINK("x")`,
		"+91 1":            "'+91 1",
		"-1":               "'-1",
		"@SUM(A1)":         "'@SUM(A1)",
		"\t=1":             "'\t=1",
		"Lift = 2 persons": "Lift = 2 persons",
	} {
		if got := Cell(text); got != want {
			t.Errorf("Cell(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestDecimal(t *testing.T) {
	for _, c := range []struct {
		minor    int64
		currency string
		want     string
	}{{0, "INR", "0.00"}, {5, "INR", "0.05"}, {123456, "INR", "1234.56"}, {1500, "JPY", "1500"}, {1500, "KWD", "1.500"}} {
		if got := Decimal(c.minor, Decimals(c.currency)); got != c.want {
			t.Errorf("%d %s = %q, want %q", c.minor, c.currency, got, c.want)
		}
	}
}
