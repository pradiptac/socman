package intake

import (
	"slices"
	"testing"

	"github.com/pradiptac/socman/backend/internal/platform/sheet"
)

// A table in another language is read like the English one, and no two headings of it mean the same.
func TestTablesInOtherLanguages(t *testing.T) {
	for _, columns := range [][]column{unitColumns, peopleColumns, vehicleColumns, dueColumns, billColumns, paymentColumns, readingColumns} {
		seen := map[string]string{}
		for _, c := range columns {
			others := inOthers()[c.name]
			if len(others) == 0 {
				t.Errorf("%s has no other name", c.name)
			}
			for _, name := range slices.Concat(others, []string{c.name}, c.also) {
				key := sheet.Heading(name)
				if was, there := seen[key]; there && was != c.name {
					t.Errorf("%q means %s and %s", name, was, c.name)
				}
				seen[key] = c.name
			}
		}
	}
	s, err := read([]byte("यूनिट,मालिक,Phone\nA-101,हाँ,1\nA-102,नहीं,2\n"), testColumns, 10)
	if err != nil || s.ProblemCount > 0 || !s.yes(s.rows[0], "Owner") || s.yes(s.rows[1], "Owner") || s.rows[1].cells["Unit"] != "A-102" {
		t.Errorf("read %+v, %v", s, err)
	}
	r := row{number: 2, cells: map[string]string{"Kind": "मोटरसाइकिल"}}
	if got := s.choice(r, "Kind", []string{"car", "motorcycle"}, nil); got != "motorcycle" {
		t.Errorf("got %q", got)
	}
}
