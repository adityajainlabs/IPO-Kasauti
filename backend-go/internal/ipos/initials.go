package ipos

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	formerlyRe = regexp.MustCompile(`(?i)\((formerly|erstwhile|earlier)[^)]*\)?`)
	// nameSuffixes: internal/ipsync/ids.go (NameKey) jaisi list.
	nameSuffixes = map[string]bool{"limited": true, "ltd": true, "private": true, "pvt": true}
)

// Initials: logo na ho to app yeh dikhaye. "Gujarat Vidyut Limited" -> "GV". "(formerly ...)" aur
// aakhir ke Limited/Ltd/Private/Pvt hata kar pehle do shabdon ke pehle akshar; ek hi shabd ho to
// uske pehle do. Kuch na bache to "?".
func Initials(name string) string {
	name = formerlyRe.ReplaceAllString(name, " ")
	var words [][]rune
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r) && r != '.' }) {
		if w = strings.Trim(w, "."); w != "" {
			words = append(words, []rune(w))
		}
	}
	for len(words) > 1 && nameSuffixes[strings.ToLower(string(words[len(words)-1]))] {
		words = words[:len(words)-1]
	}
	var out []rune
	switch {
	case len(words) == 0:
		return "?"
	case len(words) == 1:
		out = words[0][:min(2, len(words[0]))]
	default:
		out = []rune{words[0][0], words[1][0]}
	}
	return strings.ToUpper(string(out))
}
