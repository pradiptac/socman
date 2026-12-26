// Package language holds the languages of the product.
package language

import "slices"

// English is what everything is written in first.
const English = "en"

// All are the languages that people can choose. The database checks the same list.
var All = []string{English, "hi", "kn", "mr"}

// Known reports whether people can choose a language.
func Known(code string) bool { return slices.Contains(All, code) }

// Pick returns what a person chose, or else the language of the society, or else English.
func Pick(own *string, society string) string {
	switch {
	case own != nil && Known(*own):
		return *own
	case Known(society):
		return society
	default:
		return English
	}
}
