package language

import (
	"embed"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// The dictionaries translate finished English sentences, so that the code which writes them stays as it is.
// A key names what it fills in: "Payment for {a} has arrived". A sentence without an entry stays English.
//
//go:embed words/*.json
var files embed.FS

type pattern struct {
	like  *regexp.Regexp
	names []string
	text  string
	// fixed is how much of the key is no place. The most exact pattern wins.
	fixed int
}

type dictionary struct {
	whole    map[string]string
	patterns []pattern
}

// written is the place of what a person wrote, such as the title of a notice. It is never translated.
const written = "{title}"

var place = regexp.MustCompile(`\{\w+\}`)

var load = sync.OnceValue(func() map[string]dictionary {
	all := map[string]dictionary{}
	for _, code := range All[1:] {
		raw, err := files.ReadFile("words/" + code + ".json")
		if err != nil {
			panic(err) // It is part of the program, and a test reads all of them.
		}
		d := dictionary{}
		if err := json.Unmarshal(raw, &d.whole); err != nil {
			panic(err)
		}
		for key, text := range d.whole {
			names := place.FindAllString(key, -1)
			if len(names) == 0 {
				continue
			}
			parts := place.Split(key, -1)
			for i, p := range parts {
				parts[i] = regexp.QuoteMeta(p)
			}
			d.patterns = append(d.patterns, pattern{
				regexp.MustCompile(`(?s)^` + strings.Join(parts, "(.+?)") + `$`), names, text, len(strings.Join(parts, "")),
			})
			delete(d.whole, key)
		}
		slices.SortFunc(d.patterns, func(a, b pattern) int {
			if a.fixed != b.fixed {
				return b.fixed - a.fixed
			}
			return strings.Compare(a.like.String(), b.like.String())
		})
		all[code] = d
	}
	return all
})

// Say puts a sentence of the product into a language. What people wrote inside it stays as they wrote it.
func Say(code, english string) string {
	d, ok := load()[code]
	if !ok || english == "" {
		return english
	}
	return d.say(english, true)
}

func (d dictionary) say(english string, deeper bool) string {
	if text, ok := d.whole[english]; ok {
		return text
	}
	for _, p := range d.patterns {
		found := p.like.FindStringSubmatch(english)
		if found == nil {
			continue
		}
		pairs := make([]string, 0, 2*len(p.names))
		for i, name := range p.names {
			value := found[i+1]
			// The rest may hold words of ours, such as "maintenance request 12" in "Your maintenance request 12 was cancelled".
			if name != written {
				if value = d.date(value); deeper {
					value = d.say(value, false)
				}
			}
			pairs = append(pairs, name, value)
		}
		return strings.NewReplacer(pairs...).Replace(p.text)
	}
	return english
}

var dates = regexp.MustCompile(`^(?:(\d{1,2}) )?(January|February|March|April|May|June|July|August|September|October|November|December)((?:,? \d{4})?(?:,? \d{2}:\d{2})?)$`)

// date replaces the month in "2 January, 15:04" and "January 2006".
func (d dictionary) date(value string) string {
	found := dates.FindStringSubmatch(value)
	month, ok := "", false
	if found != nil {
		month, ok = d.whole[found[2]]
	}
	if !ok {
		return value
	}
	return strings.TrimSpace(found[1] + " " + month + found[3])
}

// Asked reads the header by which a client says in which language it wants its answers.
func Asked(header string) string {
	for part := range strings.SplitSeq(header, ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		code, _, _ := strings.Cut(strings.ToLower(tag), "-")
		if Known(code) {
			return code
		}
	}
	return English
}
