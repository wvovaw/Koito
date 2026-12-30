package duplicates

import (
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type TitleKeys struct {
	Raw  string
	N1   string
	N2   string
	N3   string
	Base string
}

func NormalizeTitle(raw string) TitleKeys {
	keys := TitleKeys{Raw: raw}
	keys.N1 = normalizeN1(raw)
	keys.N2 = normalizeN2(keys.N1)
	keys.N3 = normalizeN3(keys.N2)
	base := stripBracketSegments(raw)
	base = stripEditionSuffixes(base)
	baseN1 := normalizeN1(base)
	baseN2 := normalizeN2(baseN1)
	baseN3 := normalizeN3(baseN2)
	if baseN3 == "" {
		baseN3 = keys.N3
	}
	keys.Base = baseN3
	return keys
}

func normalizeN1(raw string) string {
	s := norm.NFKC.String(raw)
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if r == 'ё' {
			b.WriteRune('е')
			continue
		}
		if unicode.Is(unicode.Latin, r) {
			for _, dr := range norm.NFD.String(string(r)) {
				if unicode.Is(unicode.Mn, dr) {
					continue
				}
				b.WriteRune(dr)
			}
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func normalizeN2(n1 string) string {
	var b strings.Builder
	lastSpace := true
	for _, r := range n1 {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastSpace = false
		case r == '…' || unicode.IsSpace(r):
			if !lastSpace {
				b.WriteRune(' ')
				lastSpace = true
			}
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return n1
	}
	return out
}

var cyrillicToLatin = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "j", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "ju", 'я': "ja",
	'і': "i", 'ї': "ji", 'є': "je", 'ґ': "g", 'ў': "u",
	'ђ': "dj", 'ћ': "c", 'љ': "lj", 'њ': "nj", 'џ': "dz",
}

func normalizeN3(n2 string) string {
	var b strings.Builder
	for _, r := range n2 {
		switch r {
		case '\'', '’', 'ʼ', '`':
			continue
		}
		if mapped, ok := cyrillicToLatin[r]; ok {
			b.WriteString(mapped)
			continue
		}
		b.WriteRune(r)
	}
	s := b.String()
	s = strings.ReplaceAll(s, "kh", "h")
	s = strings.ReplaceAll(s, "ts", "c")
	s = strings.ReplaceAll(s, "y", "j")
	return strings.Join(strings.Fields(s), " ")
}

func bracketClose(r rune) (rune, bool) {
	switch r {
	case '(':
		return ')', true
	case '[':
		return ']', true
	case '{':
		return '}', true
	}
	return 0, false
}

func stripBracketSegments(raw string) string {
	runes := []rune(raw)
	var out []rune
	for i := 0; i < len(runes); {
		closeR, ok := bracketClose(runes[i])
		if !ok {
			out = append(out, runes[i])
			i++
			continue
		}
		depth := 1
		j := i + 1
		for ; j < len(runes); j++ {
			if runes[j] == runes[i] {
				depth++
			}
			if runes[j] == closeR {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if j >= len(runes) {
			out = append(out, runes[i])
			i++
			continue
		}
		content := string(runes[i+1 : j])
		if isProtectedEdition(content) {
			out = append(out, ' ')
			out = append(out, []rune(content)...)
			out = append(out, ' ')
		} else {
			out = append(out, ' ')
		}
		i = j + 1
	}
	return string(out)
}

func stripEditionSuffixes(s string) string {
	separators := []string{" - ", " – ", " — "}
	for {
		best := -1
		bestLen := 0
		for _, sep := range separators {
			if idx := strings.LastIndex(s, sep); idx > best {
				best = idx
				bestLen = len(sep)
			}
		}
		if best < 0 {
			return s
		}
		suffix := strings.TrimSpace(s[best+bestLen:])
		if suffix == "" || isProtectedEdition(suffix) || !hasEditionMarker(suffix) {
			return s
		}
		s = strings.TrimSpace(s[:best])
	}
}

func tokenize(s string) []string {
	var tokens []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			tokens = append(tokens, b.String())
			b.Reset()
		}
	}
	for _, r := range normalizeN1(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}

func isProtectedEdition(text string) bool {
	for _, token := range tokenize(text) {
		switch token {
		case "live", "unplugged", "acoustic", "instrumental":
			return true
		}
		if strings.HasPrefix(token, "инструментал") || strings.HasPrefix(token, "акустик") {
			return true
		}
	}
	return false
}

var editionMarkers = map[string]struct{}{
	"deluxe": {}, "remaster": {}, "remastered": {}, "edition": {}, "version": {},
	"bonus": {}, "anniversary": {}, "collector": {}, "collectors": {}, "expanded": {},
	"feat": {}, "featuring": {}, "pt": {}, "part": {}, "часть": {}, "части": {},
	"издание": {}, "переиздание": {},
}

func hasEditionMarker(text string) bool {
	for _, token := range tokenize(text) {
		if _, ok := editionMarkers[token]; ok {
			return true
		}
	}
	return false
}

func HasEditionMarker(raw string) bool {
	return hasEditionMarker(raw)
}

var fuzzyTokenAliases = map[string]string{
	"часть": "part", "части": "part", "pt": "part", "part": "part",
}

var fuzzyDropTokens = map[string]struct{}{
	"deluxe": {}, "remaster": {}, "remastered": {}, "edition": {}, "version": {},
	"bonus": {}, "anniversary": {}, "collector": {}, "collectors": {}, "expanded": {},
	"feat": {}, "featuring": {}, "tracks": {},
}

func fuzzyTokenKey(base string) string {
	var tokens []string
	for _, token := range strings.Fields(base) {
		if alias, ok := fuzzyTokenAliases[token]; ok {
			token = alias
		}
		if _, drop := fuzzyDropTokens[token]; drop {
			continue
		}
		tokens = append(tokens, token)
	}
	sort.Strings(tokens)
	return strings.Join(tokens, " ")
}

func fuzzySimilarity(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	ar := []rune(a)
	br := []rune(b)
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for i := 1; i <= len(ar); i++ {
		for j := 1; j <= len(br); j++ {
			if ar[i-1] == br[j-1] {
				cur[j] = prev[j-1] + 1
				continue
			}
			if prev[j] > cur[j-1] {
				cur[j] = prev[j]
			} else {
				cur[j] = cur[j-1]
			}
		}
		prev, cur = cur, prev
		for j := range cur {
			cur[j] = 0
		}
	}
	lcs := prev[len(br)]
	return 2 * float64(lcs) / float64(len(ar)+len(br))
}
