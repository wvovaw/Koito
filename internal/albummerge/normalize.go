package albummerge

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
	baseRaw, _, _ := parseEditionTitle(raw)
	baseN1 := normalizeN1(baseRaw)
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
	var prepared strings.Builder
	for _, r := range s {
		if r == 'ё' {
			prepared.WriteRune('е')
			continue
		}
		prepared.WriteRune(r)
	}
	var out []rune
	for _, r := range norm.NFKD.String(prepared.String()) {
		if unicode.Is(unicode.Mn, r) {
			if r == '\u0306' && len(out) > 0 && out[len(out)-1] == 'и' {
				out[len(out)-1] = 'й'
				continue
			}
			if r == '\u3099' || r == '\u309A' {
				out = append(out, r)
				continue
			}
			continue
		}
		out = append(out, r)
	}
	return strings.Join(strings.Fields(norm.NFC.String(string(out))), " ")
}

func normalizeN2(n1 string) string {
	var b strings.Builder
	lastSpace := true
	for _, r := range n1 {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastSpace = false
		case r == '…' || r == '.' || unicode.IsSpace(r):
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
	'ф': "f", 'х': "h", 'ц': "c", 'ч': "ch", 'ш': "sh", 'щ': "sch",
	'ъ': "", 'ы': "j", 'ь': "", 'э': "e", 'ю': "ju", 'я': "ja",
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

func parseEditionTitle(raw string) (string, string, string) {
	runes := []rune(raw)
	var base []rune
	var signatureTokens []string
	var meaningfulTokens []string
	for i := 0; i < len(runes); {
		closeR, ok := bracketClose(runes[i])
		if !ok {
			base = append(base, runes[i])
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
			base = append(base, runes[i])
			i++
			continue
		}
		content := string(runes[i+1 : j])
		tokens := canonicalEditionTokens(content)
		if isProtectedEdition(content) {
			meaningfulTokens = append(meaningfulTokens, editionSignatureTokens(tokens)...)
			base = append(base, ' ')
			base = append(base, []rune(content)...)
			base = append(base, ' ')
			i = j + 1
			continue
		}
		strip := hasStripMarker(tokens)
		hasPart := hasPartMarker(tokens)
		hasMeaningful := hasMeaningfulMarker(tokens)
		if strip || hasPart {
			signatureTokens = append(signatureTokens, editionSignatureTokens(tokens)...)
		}
		if hasPart || hasMeaningful {
			meaningfulTokens = append(meaningfulTokens, editionSignatureTokens(tokens)...)
		}
		if strip {
			base = append(base, ' ')
		} else {
			base = append(base, runes[i:j+1]...)
		}
		i = j + 1
	}

	baseString := string(base)
	separators := []string{" - ", " – ", " — "}
	for {
		best := -1
		bestLen := 0
		for _, sep := range separators {
			if idx := strings.LastIndex(baseString, sep); idx > best {
				best = idx
				bestLen = len(sep)
			}
		}
		if best < 0 {
			break
		}
		suffix := strings.TrimSpace(baseString[best+bestLen:])
		if suffix == "" {
			break
		}
		tokens := canonicalEditionTokens(suffix)
		if isProtectedEdition(suffix) {
			meaningfulTokens = append(meaningfulTokens, editionSignatureTokens(tokens)...)
			break
		}
		if !hasStripMarker(tokens) {
			if hasPartMarker(tokens) {
				signatureTokens = append(signatureTokens, editionSignatureTokens(tokens)...)
			}
			if hasPartMarker(tokens) || hasMeaningfulMarker(tokens) {
				meaningfulTokens = append(meaningfulTokens, editionSignatureTokens(tokens)...)
			}
			break
		}
		signatureTokens = append(signatureTokens, editionSignatureTokens(tokens)...)
		if hasPartMarker(tokens) || hasMeaningfulMarker(tokens) {
			meaningfulTokens = append(meaningfulTokens, editionSignatureTokens(tokens)...)
		}
		baseString = strings.TrimSpace(baseString[:best])
	}

	return baseString, sortedUniqueTokens(signatureTokens), sortedUniqueTokens(meaningfulTokens)
}

func sortedUniqueTokens(tokens []string) string {
	sort.Strings(tokens)
	unique := tokens[:0]
	for _, token := range tokens {
		if len(unique) > 0 && unique[len(unique)-1] == token {
			continue
		}
		unique = append(unique, token)
	}
	return strings.Join(unique, " ")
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

var protectedEditionMarkers = map[string]struct{}{
	"live": {}, "unplugged": {}, "acoustic": {}, "instrumental": {},
}

func isProtectedEdition(text string) bool {
	for _, token := range canonicalEditionTokens(text) {
		if _, ok := protectedEditionMarkers[token]; ok {
			return true
		}
	}
	return false
}

var partEditionTokens = map[string]struct{}{
	"часть": {}, "части": {}, "частью": {}, "частей": {},
	"частям": {}, "частями": {}, "частях": {},
	"chast": {}, "chasti": {}, "chastej": {},
	"part": {}, "parts": {}, "pt": {}, "pts": {},
}

func canonicalEditionToken(token string) string {
	if _, ok := partEditionTokens[token]; ok {
		return "part"
	}
	switch {
	case strings.HasPrefix(token, "инструментал"):
		return "instrumental"
	case strings.HasPrefix(token, "акустик") || strings.HasPrefix(token, "акустич"):
		return "acoustic"
	case strings.HasPrefix(token, "ремикс") || strings.HasPrefix(token, "remix"):
		return "remix"
	case strings.HasPrefix(token, "демо") || token == "demo" || token == "demos":
		return "demo"
	case strings.HasPrefix(token, "интро") || token == "intro" || token == "intros":
		return "intro"
	case strings.HasPrefix(token, "лайв") || token == "live":
		return "live"
	case strings.HasPrefix(token, "жив") && inSet(token, "живой", "живая", "живое", "живые", "живого", "живую", "живых", "живым", "живом", "живём"):
		return "live"
	case strings.HasPrefix(token, "анплагд") || token == "unplugged":
		return "unplugged"
	case strings.HasPrefix(token, "ремастер") || token == "remaster" || token == "remastered" || token == "remasters":
		return "remaster"
	case strings.HasPrefix(token, "делюкс") || token == "deluxe":
		return "deluxe"
	case strings.HasPrefix(token, "издани") || strings.HasPrefix(token, "переиздани") || token == "edition" || token == "editions":
		return "edition"
	case strings.HasPrefix(token, "верси") || token == "version" || token == "versions":
		return "version"
	case strings.HasPrefix(token, "бонус") || token == "bonus" || token == "bonuses":
		return "bonus"
	case strings.HasPrefix(token, "коллекцион") || token == "collector" || token == "collectors":
		return "collector"
	case token == "featuring" || token == "feat":
		return "feat"
	case token == "anniversary":
		return "anniversary"
	case token == "expanded":
		return "expanded"
	}
	return token
}

func inSet(token string, values ...string) bool {
	for _, value := range values {
		if token == value {
			return true
		}
	}
	return false
}

func canonicalEditionTokens(text string) []string {
	raw := tokenize(text)
	tokens := make([]string, 0, len(raw))
	for _, token := range raw {
		tokens = append(tokens, canonicalEditionToken(token))
	}
	return tokens
}

var stripEditionMarkers = map[string]struct{}{
	"deluxe": {}, "remaster": {}, "edition": {}, "version": {}, "bonus": {},
	"anniversary": {}, "collector": {}, "expanded": {}, "feat": {},
}

func hasStripMarker(tokens []string) bool {
	for _, token := range tokens {
		if _, ok := stripEditionMarkers[token]; ok {
			return true
		}
	}
	return false
}

func hasPartMarker(tokens []string) bool {
	for _, token := range tokens {
		if token == "part" {
			return true
		}
	}
	return false
}

var meaningfulEditionMarkers = map[string]struct{}{
	"remix": {}, "demo": {}, "intro": {}, "part": {}, "live": {},
	"unplugged": {}, "acoustic": {}, "instrumental": {},
}

func hasMeaningfulMarker(tokens []string) bool {
	for _, token := range tokens {
		if _, ok := meaningfulEditionMarkers[token]; ok {
			return true
		}
	}
	return false
}

var editionSignatureDrops = map[string]struct{}{
	"edition": {}, "version": {},
}

func editionSignatureTokens(tokens []string) []string {
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if _, drop := editionSignatureDrops[token]; drop {
			continue
		}
		out = append(out, token)
	}
	return out
}

func editionSignature(raw string) string {
	_, signature, _ := parseEditionTitle(raw)
	return signature
}

func meaningfulEditionSignature(raw string) string {
	_, _, meaningful := parseEditionTitle(raw)
	return meaningful
}

var fuzzyTokenAliases = map[string]string{
	"chast": "part", "chasti": "part", "chastej": "part", "pt": "part",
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
	matched := matchingRuneCount(ar, 0, len(ar), br, 0, len(br))
	return 2 * float64(matched) / float64(len(ar)+len(br))
}

type runeSpan struct {
	aStart int
	aEnd   int
	bStart int
	bEnd   int
}

func matchingRuneCount(a []rune, aStart, aEnd int, b []rune, bStart, bEnd int) int {
	total := 0
	stack := []runeSpan{{aStart: aStart, aEnd: aEnd, bStart: bStart, bEnd: bEnd}}
	for len(stack) > 0 {
		span := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		bestI, bestJ, bestLen := span.aStart, span.bStart, 0
		prev := make([]int, span.bEnd-span.bStart+1)
		for i := span.aStart; i < span.aEnd; i++ {
			cur := make([]int, len(prev))
			for j := span.bStart; j < span.bEnd; j++ {
				if a[i] == b[j] {
					length := prev[j-span.bStart] + 1
					cur[j-span.bStart+1] = length
					if length > bestLen {
						bestLen = length
						bestI = i - length + 1
						bestJ = j - length + 1
					}
				}
			}
			prev = cur
		}
		if bestLen == 0 {
			continue
		}
		total += bestLen
		if bestI > span.aStart && bestJ > span.bStart {
			stack = append(stack, runeSpan{aStart: span.aStart, aEnd: bestI, bStart: span.bStart, bEnd: bestJ})
		}
		rightA := bestI + bestLen
		rightB := bestJ + bestLen
		if rightA < span.aEnd && rightB < span.bEnd {
			stack = append(stack, runeSpan{aStart: rightA, aEnd: span.aEnd, bStart: rightB, bEnd: span.bEnd})
		}
	}
	return total
}
