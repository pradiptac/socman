// Package manners looks at what people write to each other: that they agreed to the house rules, and that it has none
// of the words that nobody wants to read. See ADR-0062.
package manners

import (
	"context"
	_ "embed"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// Rules is the version of the house rules. The web has their text in features/house-rules. With a new version
// everyone is asked again.
const Rules = 1

//go:embed words.txt
var list string

var unwanted = func() map[string]bool {
	out := map[string]bool{}
	for line := range strings.Lines(list) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out[plain(line)] = true
		}
	}
	return out
}()

// Text is one thing that somebody wrote, and the field it came from.
type Text struct{ Field, Words string }

// Check refuses words from our list and from that of the society. Residents have to agree to the rules first. For
// the office, which writes in the name of the society, resident is uuid.Nil.
func Check(ctx context.Context, q *dbgen.Queries, societyID, resident uuid.UUID, texts ...Text) error {
	if resident != uuid.Nil {
		agreed, err := q.RulesAccepted(ctx, dbgen.RulesAcceptedParams{SocietyID: societyID, UserID: resident, Version: Rules})
		if err != nil {
			return err
		}
		if !agreed {
			return apperr.Conflict("RULES_NOT_ACCEPTED", "Read the house rules and agree to them first. Then you can write to others.")
		}
	}
	set, err := q.GetCommunitySettings(ctx, societyID)
	if err != nil && !database.IsNoRows(err) {
		return err
	}
	own := map[string]bool{}
	for _, w := range set.OwnWords {
		own[plain(w)] = true
	}
	for _, t := range texts {
		if word := find(t.Words, own); word != "" {
			return apperr.Invalid(apperr.Detail{Field: t.Field, Message: "This word is not allowed here: " + word})
		}
	}
	return nil
}

func find(text string, own map[string]bool) string {
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return !inside(r) }) {
		p := plain(word)
		for _, w := range []string{p, shorten(p, 1), shorten(p, 2)} {
			if unwanted[w] || own[w] {
				return word
			}
		}
	}
	return ""
}

// One is whether something is a single word, as the list of a society has to be.
func One(word string) bool {
	return word != "" && strings.IndexFunc(word, func(r rune) bool { return !inside(r) }) < 0
}

func inside(r rune) bool {
	return unicode.In(r, unicode.L, unicode.M, unicode.Nd) || r == '@' || r == '$' || r == '\u200c' || r == '\u200d'
}

var disguised = strings.NewReplacer("@", "a", "$", "s", "0", "o", "1", "i", "3", "e", "\u200c", "", "\u200d", "")

func plain(word string) string {
	return disguised.Replace(strings.ToLower(norm.NFKC.String(word)))
}

// shorten leaves at most a few of three or more equal letters in a row.
func shorten(word string, keep int) string {
	runes, out := []rune(word), strings.Builder{}
	for i := 0; i < len(runes); {
		j := i
		for j < len(runes) && runes[j] == runes[i] {
			j++
		}
		n := j - i
		if n > 2 {
			n = keep
		}
		out.WriteString(strings.Repeat(string(runes[i]), n))
		i = j
	}
	return out.String()
}
