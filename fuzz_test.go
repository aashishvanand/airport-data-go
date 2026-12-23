//go:build !airportdata_lite

package airportdata

import (
	"errors"
	"testing"
	"unicode/utf8"
)

var fuzzSeeds = []string{
	"", " ", "zürich", "Tromsø", "sa josee", "john john kenedy", "München", "東京", "İzmir",
	"a\u0301", "\xff\xfe", "ß", "--x--", "NYC", "charles de gaule", "aaaa aaaa aaaa aaaa",
}

func FuzzNormalizeText(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := normalizeText(s)
		previous := byte(' ')
		for i := 0; i < len(got); i++ {
			c := got[i]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == ' ' && previous != ' ') {
				t.Fatalf("normalizeText(%q) = %q: unexpected byte at %d", s, got, i)
			}
			previous = c
		}
		if got != "" && previous == ' ' {
			t.Fatalf("normalizeText(%q) = %q ends in a space", s, got)
		}
		if again := normalizeText(got); again != got {
			t.Fatalf("normalizeText is not idempotent: %q -> %q -> %q", s, got, again)
		}
	})
}

func FuzzSearch(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s, 5)
	}
	f.Fuzz(func(t *testing.T, query string, limit int) {
		results, err := Search(query, &SearchOptions{Limit: limit})
		valid := utf8.RuneCountInString(query) <= 100 && len(normalizeText(query)) >= 2 && limit >= 0 && limit <= 100
		if valid != (err == nil) {
			t.Fatalf("Search(%q, %d) error = %v, valid = %v", query, limit, err, valid)
		}
		if err != nil {
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Search(%q, %d) error %v is not ErrInvalidInput", query, limit, err)
			}
			return
		}
		if limit == 0 {
			limit = 10
		}
		if len(results) > limit {
			t.Fatalf("Search(%q, %d) returned %d results", query, limit, len(results))
		}
		for i := 1; i < len(results); i++ {
			if results[i].Score > results[i-1].Score {
				t.Fatalf("Search(%q, %d) is not sorted at %d", query, limit, i)
			}
		}
	})
}
