package reader

import (
	"strings"
	"testing"
)

func TestFindMatchesFindsEveryOccurrenceInOrder(t *testing.T) {
	content := &BookContent{Chapters: []Chapter{
		{Lines: []string{"The mirror shows the Mirror twice.", "Nothing here."}},
		{Lines: []string{"MIRROR again"}},
	}}
	matches := FindMatches(content, "mirror")
	if len(matches) != 3 {
		t.Fatalf("found %d matches, want 3: %+v", len(matches), matches)
	}
	want := []Match{
		{Chapter: 0, Line: 0, Start: 4, End: 10},
		{Chapter: 0, Line: 0, Start: 21, End: 27},
		{Chapter: 1, Line: 0, Start: 0, End: 6},
	}
	for i, match := range matches {
		if match != want[i] {
			t.Errorf("match %d = %+v, want %+v", i, match, want[i])
		}
	}
}

func TestFindMatchesKeepsByteOffsetsWithAccents(t *testing.T) {
	line := "İstanbul café — café"
	content := &BookContent{Chapters: []Chapter{{Lines: []string{line}}}}
	matches := FindMatches(content, "CAFÉ")
	if len(matches) != 2 {
		t.Fatalf("found %d matches, want 2: %+v", len(matches), matches)
	}
	for _, match := range matches {
		if got := line[match.Start:match.End]; got != "café" {
			t.Errorf("match at %d..%d is %q, want café", match.Start, match.End, got)
		}
	}
}

func TestFindMatchesDoesNotOverlapAndIgnoresEmptyQueries(t *testing.T) {
	content := &BookContent{Chapters: []Chapter{{Lines: []string{"aaaa"}}}}
	if got := FindMatches(content, "aa"); len(got) != 2 {
		t.Errorf("overlapping query gave %+v, want 2 matches", got)
	}
	if got := FindMatches(content, "   "); len(got) != 0 {
		t.Errorf("blank query gave %+v, want none", got)
	}
	if got := FindMatches(content, "zzz"); len(got) != 0 {
		t.Errorf("missing query gave %+v, want none", got)
	}
	if got := FindMatches(nil, "a"); len(got) != 0 {
		t.Errorf("nil content gave %+v, want none", got)
	}
}

func TestFindMatchesTrimsTheQuery(t *testing.T) {
	content := &BookContent{Chapters: []Chapter{{Lines: []string{"Find the word here."}}}}
	matches := FindMatches(content, "  word  ")
	if len(matches) != 1 || strings.ToLower(content.Chapters[0].Lines[0][matches[0].Start:matches[0].End]) != "word" {
		t.Fatalf("trimmed query gave %+v, want the word match", matches)
	}
}
