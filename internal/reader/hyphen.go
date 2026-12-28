package reader

// SplitHyphen chooses a hyphenation point for a word. Only ASCII letters are
// eligible: the word must be at least 8 letters, and both head and tail must
// be at least 3 letters. A break is allowed after a vowel before a consonant,
// and between two consonants unless the pair is an inseparable digraph. Breaks
// between two vowels and before a vowel are not allowed. The longest allowed
// head whose display width fits maxHead wins.
func SplitHyphen(word string, maxHead int) (head, tail string, ok bool) {
	if len(word) < 8 {
		return "", "", false
	}
	for i := range len(word) {
		if !isHyphenLetter(word[i]) {
			return "", "", false
		}
	}
	for i := min(maxHead, len(word)-3); i >= 3; i-- {
		if canBreakBetween(word[i-1], word[i]) {
			return word[:i], word[i:], true
		}
	}
	return "", "", false
}

func isHyphenLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func hyphenLower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func isHyphenVowel(c byte) bool {
	switch c {
	case 'a', 'e', 'i', 'o', 'u', 'y':
		return true
	}
	return false
}

func isInseparableDigraph(a, b byte) bool {
	switch string([]byte{a, b}) {
	case "th", "ch", "sh", "ph", "wh", "gh", "ck", "ng", "qu":
		return true
	}
	return false
}

func canBreakBetween(a, b byte) bool {
	left, right := hyphenLower(a), hyphenLower(b)
	if isInseparableDigraph(left, right) {
		return false
	}
	if isHyphenVowel(left) {
		return !isHyphenVowel(right)
	}
	if isHyphenVowel(right) {
		return false
	}
	return true
}
