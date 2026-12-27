package main

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestDeck(t *testing.T) {
	if len(deck) < 500 {
		t.Errorf("deck has %d cards; want at least 500", len(deck))
	}

	easyCounts := make(map[string]int, len(deck))
	seenHard := make(map[string]int, len(deck))

	for i, c := range deck {
		if strings.TrimSpace(c.Easy) == "" || strings.TrimSpace(c.Hard) == "" {
			t.Errorf("card %d (%+v): blank Easy or Hard", i, c)
			continue
		}
		if hasStraySpaces(c.Easy) {
			t.Errorf("card %d (%q / %q): Easy has stray spaces", i, c.Easy, c.Hard)
		}
		if hasStraySpaces(c.Hard) {
			t.Errorf("card %d (%q / %q): Hard has stray spaces", i, c.Easy, c.Hard)
		}
		if len(strings.Fields(c.Easy)) != 1 {
			t.Errorf("card %d (%q / %q): Easy must be 1 word", i, c.Easy, c.Hard)
		}
		if n := len(strings.Fields(c.Hard)); n < 1 || n > 3 {
			t.Errorf("card %d (%q / %q): Hard has %d words; want 1-3", i, c.Easy, c.Hard, n)
		}
		if utf8.RuneCountInString(c.Hard) > 24 {
			t.Errorf("card %d (%q / %q): Hard is %d chars; want at most 24", i, c.Easy, c.Hard, utf8.RuneCountInString(c.Hard))
		}
		if !isTitleCase(c.Easy) {
			t.Errorf("card %d (%q / %q): Easy is not Title Case", i, c.Easy, c.Hard)
		}
		if !isTitleCase(c.Hard) {
			t.Errorf("card %d (%q / %q): Hard is not Title Case", i, c.Easy, c.Hard)
		}

		easyLow := strings.ToLower(c.Easy)
		hardLow := strings.ToLower(c.Hard)

		if !strings.Contains(hardLow, easyLow) {
			t.Errorf("card %d (%q / %q): Hard does not contain Easy", i, c.Easy, c.Hard)
		}
		if isSameOrPlural(easyLow, hardLow) {
			t.Errorf("card %d (%q / %q): Hard is same as Easy or merely its plural", i, c.Easy, c.Hard)
		}

		easyCounts[easyLow]++
		if easyCounts[easyLow] > 2 {
			t.Errorf("card %d (%q / %q): Easy %q used %d times (max 2)", i, c.Easy, c.Hard, c.Easy, easyCounts[easyLow])
		}

		if prev, ok := seenHard[hardLow]; ok {
			t.Errorf("card %d (%q / %q): duplicate Hard (already at card %d)", i, c.Easy, c.Hard, prev)
		}
		seenHard[hardLow] = i
	}
}

func hasStraySpaces(s string) bool {
	if s != strings.TrimSpace(s) {
		return true
	}
	if strings.Contains(s, "  ") {
		return true
	}
	for _, r := range s {
		if unicode.IsSpace(r) && r != ' ' {
			return true
		}
	}
	return false
}

func isSameOrPlural(easy, hard string) bool {
	if hard == easy {
		return true
	}
	if hard == easy+"s" || hard == easy+"es" {
		return true
	}
	if strings.HasSuffix(easy, "y") && hard == strings.TrimSuffix(easy, "y")+"ies" {
		return true
	}
	if strings.HasSuffix(easy, "f") && hard == strings.TrimSuffix(easy, "f")+"ves" {
		return true
	}
	if strings.HasSuffix(easy, "fe") && hard == strings.TrimSuffix(easy, "fe")+"ves" {
		return true
	}
	return false
}

var minorTitleWords = map[string]bool{
	"a": true, "an": true, "and": true, "at": true, "by": true,
	"for": true, "in": true, "of": true, "on": true, "or": true,
	"the": true, "to": true, "with": true,
}

func isTitleCase(s string) bool {
	words := strings.Fields(s)
	for i, w := range words {
		r, _ := utf8.DecodeRuneInString(w)
		if i > 0 && minorTitleWords[w] {
			continue
		}
		if !unicode.IsUpper(r) {
			return false
		}
	}
	return true
}
