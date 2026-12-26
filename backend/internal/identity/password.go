package identity

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

func badPassword(message string) error {
	return apperr.Invalid(apperr.Detail{Field: "password", Message: message})
}

// checkPassword follows the advice that length counts, and rules about signs and capitals do not.
func checkPassword(password string) error {
	switch n := utf8.RuneCountInString(password); {
	case n < minPassword:
		return badPassword("Use at least 12 characters.")
	case n > maxPassword:
		return badPassword("Use at most 128 characters.")
	case patterned(password):
		return badPassword("This password is easy to guess, because it repeats or follows a row of keys. A few unrelated words work well.")
	}
	return nil
}

var rows = []string{"abcdefghijklmnopqrstuvwxyz", "01234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm"}

// patterned finds passwords made of few characters, or of steps along the alphabet or the keyboard.
func patterned(password string) bool {
	letters := []rune(strings.ToLower(password))
	distinct := map[rune]bool{}
	for _, r := range letters {
		distinct[r] = true
	}
	if len(distinct) < 5 {
		return true
	}
	steps := 0
	for i := 1; i < len(letters); i++ {
		pair, back := string(letters[i-1:i+1]), string([]rune{letters[i], letters[i-1]})
		for _, row := range rows {
			if strings.Contains(row, pair) || strings.Contains(row, back) || letters[i] == letters[i-1] {
				steps++
				break
			}
		}
	}
	return steps*4 >= (len(letters)-1)*3
}

// guessable finds passwords that hold little apart from the person's name, their address or our name.
func guessable(password, name, email string) bool {
	left := strings.ToLower(password)
	notLetter := func(r rune) bool { return !unicode.IsLetter(r) }
	for _, word := range append(strings.FieldsFunc(strings.ToLower(name+" "+email), notLetter), "communityos", "community", "password") {
		if utf8.RuneCountInString(word) >= 3 {
			left = strings.ReplaceAll(left, word, "")
		}
	}
	return utf8.RuneCountInString(strings.TrimFunc(left, notLetter)) < 6 && left != strings.ToLower(password)
}
