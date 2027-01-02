package intake

import (
	_ "embed"
	"encoding/json"
	"sync"

	"github.com/pradiptac/socman/backend/internal/platform/sheet"
)

// The headings and fixed words of the empty tables in other languages, by language. The screen that makes those tables
// has the same file, and a test there compares them.
//
//go:embed words.json
var wordsFile []byte

// inOthers lists how other languages write a heading or a fixed word, such as "yes".
var inOthers = sync.OnceValue(func() map[string][]string {
	var all map[string]map[string]string
	if err := json.Unmarshal(wordsFile, &all); err != nil {
		panic(err) // It is part of the program, and a test reads it.
	}
	out := map[string][]string{}
	for _, words := range all {
		for english, word := range words {
			out[english] = append(out[english], word)
		}
	}
	return out
})

// english finds which of the words is meant, in whatever language it is written.
func english(value string, words ...string) (string, bool) {
	value = sheet.Heading(value)
	for _, w := range words {
		for _, other := range inOthers()[w] {
			if sheet.Heading(other) == value {
				return w, true
			}
		}
	}
	return "", false
}
