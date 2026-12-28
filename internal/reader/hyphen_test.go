package reader

import "testing"

func TestSplitHyphenExamples(t *testing.T) {
	cases := []struct {
		word    string
		maxHead int
		head    string
		tail    string
		ok      bool
	}{
		{"photograph", 5, "photo", "graph", true},
		{"Photograph", 5, "Photo", "graph", true},
		{"photograph", 4, "pho", "tograph", true},
		{"photograph", 6, "photog", "raph", true},
		{"photograph", 2, "", "", false},
		{"lettered", 5, "lette", "red", true},
		{"lettered", 3, "let", "tered", true},
		{"paper", 3, "", "", false},
		{"withhold", 3, "", "", false},
		{"withhold", 4, "with", "hold", true},
		{"beautiful", 3, "", "", false},
		{"beautiful", 4, "beau", "tiful", true},
		{"polysemy", 3, "", "", false},
		{"paperings", -1, "", "", false},
		{"paper1ng", 4, "", "", false},
		{"páperings", 4, "", "", false},
		{"pa-pering", 4, "", "", false},
		{"paper ing", 4, "", "", false},
	}
	for _, tc := range cases {
		head, tail, ok := SplitHyphen(tc.word, tc.maxHead)
		if ok != tc.ok || head != tc.head || tail != tc.tail {
			t.Errorf("SplitHyphen(%q, %d) = (%q, %q, %v), want (%q, %q, %v)",
				tc.word, tc.maxHead, head, tail, ok, tc.head, tc.tail, tc.ok)
		}
	}
}

func TestSplitHyphenNeverBreaksDigraphs(t *testing.T) {
	for _, digraph := range []string{"th", "ch", "sh", "ph", "wh", "gh", "ck", "ng", "qu"} {
		word := "ba" + digraph + "ered"
		if len(word) != 8 {
			t.Fatalf("test word %q has %d letters, want 8", word, len(word))
		}
		if head, tail, ok := SplitHyphen(word, 3); ok {
			t.Errorf("SplitHyphen(%q, 3) = (%q, %q, true), want no split inside %q", word, head, tail, digraph)
		}
	}
}

func TestSplitHyphenProperties(t *testing.T) {
	words := []string{
		"photograph", "lettered", "beautiful", "withhold", "hyphenation",
		"bickered", "bangered", "bathered", "baquered", "polysemy",
		"running", "stopped", "paper", "papers", "a", "abcdefgh",
	}
	for _, word := range words {
		for maxHead := -1; maxHead <= len(word)+2; maxHead++ {
			head, tail, ok := SplitHyphen(word, maxHead)
			if !ok {
				if head != "" || tail != "" {
					t.Errorf("SplitHyphen(%q, %d) failed with non-empty parts %q %q", word, maxHead, head, tail)
				}
				continue
			}
			if head+tail != word {
				t.Errorf("SplitHyphen(%q, %d) = %q + %q, does not rejoin", word, maxHead, head, tail)
			}
			if len(head) < 3 || len(tail) < 3 {
				t.Errorf("SplitHyphen(%q, %d) = %q + %q, part shorter than 3 letters", word, maxHead, head, tail)
			}
			if maxHead >= 0 && len(head) > maxHead {
				t.Errorf("SplitHyphen(%q, %d) = %q + %q, head exceeds maxHead", word, maxHead, head, tail)
			}
			if tail == "" || !isAllHyphenLetters(head) || !isAllHyphenLetters(tail) {
				t.Errorf("SplitHyphen(%q, %d) = %q + %q, contains non-letters", word, maxHead, head, tail)
			}
			againHead, againTail, againOK := SplitHyphen(word, maxHead)
			if againOK != ok || againHead != head || againTail != tail {
				t.Errorf("SplitHyphen(%q, %d) is not deterministic", word, maxHead)
			}
			// Any longer allowed head that fits maxHead must not exist.
			for longer := len(head) + 1; longer <= min(maxHead, len(word)-3); longer++ {
				if canBreakBetween(word[longer-1], word[longer]) {
					t.Errorf("SplitHyphen(%q, %d) chose head %q but longer head %q is allowed", word, maxHead, head, word[:longer])
				}
			}
		}
	}
}

func isAllHyphenLetters(s string) bool {
	for i := range len(s) {
		if !isHyphenLetter(s[i]) {
			return false
		}
	}
	return true
}
