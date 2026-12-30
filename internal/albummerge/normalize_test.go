package albummerge_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/albummerge"
)

func TestNormalizeTitle(t *testing.T) {
	t.Run("case whitespace yo and punctuation", func(t *testing.T) {
		keys := albummerge.NormalizeTitle("  Ёжик   — Ёж,  ")
		assert.Equal(t, "ежик — еж,", keys.N1)
		assert.Equal(t, "ежик еж", keys.N2)
		assert.Equal(t, "ezhik ezh", keys.N3)
	})

	t.Run("diacritics are removed from all scripts", func(t *testing.T) {
		assert.Equal(t, "rio", albummerge.NormalizeTitle("Río").N1)
		assert.Equal(t, "cafe", albummerge.NormalizeTitle("Café").N1)
		assert.Equal(t, "αλφα", albummerge.NormalizeTitle("Άλφα").N1)
		assert.Equal(t, "йод", albummerge.NormalizeTitle("Йод").N1)
		assert.Equal(t, "がくえん", albummerge.NormalizeTitle("がくえん").N1)
	})

	t.Run("ellipsis and dots are both separators", func(t *testing.T) {
		assert.Equal(t, "wait what", albummerge.NormalizeTitle("Wait...what").N2)
		assert.Equal(t, "wait what", albummerge.NormalizeTitle("Wait…what").N2)
	})

	t.Run("cyrillic yo maps to e and does not match cursive letter", func(t *testing.T) {
		assert.Equal(t, "буду твоим песиком", albummerge.NormalizeTitle("Буду твоим пёсиком").N2)
		assert.Equal(t, "budu tvoim pesikom", albummerge.NormalizeTitle("Буду твоим пёсиком").N3)
		assert.Equal(t, "budu tvoim pesikom", albummerge.NormalizeTitle("Budu tvoim pesikom").N3)
	})

	t.Run("transliteration canonicalizes variants", func(t *testing.T) {
		assert.Equal(t, "vse hotjat menja pocelovat", albummerge.NormalizeTitle("Все хотят меня поцеловать").N3)
		assert.Equal(t, "vse hotjat menja pocelovat", albummerge.NormalizeTitle("Vse khotjat menja potselovat'").N3)
		assert.Equal(t, "tipichnaja vecherinka s bassejnom", albummerge.NormalizeTitle("Типичная вечеринка с бассейном").N3)
		assert.Equal(t, "tipichnaja vecherinka s bassejnom", albummerge.NormalizeTitle("Tipichnaja vecherinka s basseynom").N3)
		assert.Equal(t, "pornhab krismas klab", albummerge.NormalizeTitle("Порнхаб Крисмас клаб").N3)
		assert.Equal(t, "pornhab krismas klab", albummerge.NormalizeTitle("PORNKHAB KRISMAS KLAB").N3)
	})

	t.Run("apostrophes soft and hard signs disappear", func(t *testing.T) {
		assert.Equal(t, "8 sposobov kak brosit", albummerge.NormalizeTitle("8 sposobov kak brosit'...").N3)
		assert.Equal(t, "8 sposobov kak brosit", albummerge.NormalizeTitle("8 способов как бросить...").N3)
		assert.Equal(t, "schuka jod", albummerge.NormalizeTitle("Щука, Йод, Ъ").N3)
	})

	t.Run("punctuation is removed", func(t *testing.T) {
		assert.Equal(t, "ctrlzzz", albummerge.NormalizeTitle("CTRL+Zzz").N2)
		assert.Equal(t, "habibati", albummerge.NormalizeTitle("#HABIBATI").N2)
		assert.Equal(t, "магниты", albummerge.NormalizeTitle("Маг-ни-ты").N2)
		assert.Equal(t, "dg", albummerge.NormalizeTitle("D&G").N2)
	})

	t.Run("base strips edition tails", func(t *testing.T) {
		plain := albummerge.NormalizeTitle("The Downward Spiral")
		deluxe := albummerge.NormalizeTitle("The Downward Spiral (Deluxe Edition)")
		require.Equal(t, plain.N3, deluxe.Base)
		assert.NotEqual(t, deluxe.N3, deluxe.Base)
		assert.Equal(t, "the downward spiral", deluxe.Base)

		remaster := albummerge.NormalizeTitle("Morningrise - 2023 Abbey Road Remaster")
		assert.Equal(t, albummerge.NormalizeTitle("Morningrise").N3, remaster.Base)

		partRu := albummerge.NormalizeTitle("ОЧЕНЬ СТРАШНАЯ МОЛЛИ 3 (Часть 1)")
		partEn := albummerge.NormalizeTitle("OCHEN' STRASHNAJA MOLLI 3 (Pt. 1)")
		require.NotEmpty(t, partRu.Base)
		assert.Contains(t, partRu.Base, "chast 1")
		assert.Contains(t, partEn.Base, "pt 1")
		assert.NotEqual(t, partRu.Base, partEn.Base)

		bonus := albummerge.NormalizeTitle("Album [Collector's Edition]")
		assert.Equal(t, albummerge.NormalizeTitle("Album").N3, bonus.Base)
	})

	t.Run("base protects meaningful parentheticals", func(t *testing.T) {
		plain := albummerge.NormalizeTitle("Song").N3
		for _, title := range []string{
			"Song (Remix)",
			"Song (Demo)",
			"Song (Intro)",
			"Song (Pt. 2)",
			"Song (Part 1)",
		} {
			keys := albummerge.NormalizeTitle(title)
			assert.NotEqual(t, plain, keys.Base, title)
		}
	})

	t.Run("base keeps live instrumental and acoustic", func(t *testing.T) {
		plain := albummerge.NormalizeTitle("Концерт")
		live := albummerge.NormalizeTitle("Концерт (Live)")
		instrumental := albummerge.NormalizeTitle("Концерт (Инструментал)")
		acoustic := albummerge.NormalizeTitle("Концерт (Акустика)")
		assert.NotEqual(t, plain.Base, live.Base)
		assert.NotEqual(t, plain.Base, instrumental.Base)
		assert.NotEqual(t, plain.Base, acoustic.Base)
		assert.Contains(t, live.Base, "live")
		assert.Contains(t, instrumental.Base, "instrumental")
		assert.Contains(t, acoustic.Base, "akustik")
	})

	t.Run("empty and symbolic titles are guarded", func(t *testing.T) {
		empty := albummerge.NormalizeTitle("   ")
		assert.Empty(t, empty.N1)
		assert.Empty(t, empty.N2)
		assert.Empty(t, empty.N3)
		assert.Empty(t, empty.Base)

		quotes := albummerge.NormalizeTitle("'''")
		assert.NotEmpty(t, quotes.N1)
		assert.NotEmpty(t, quotes.N2)
		assert.Empty(t, quotes.N3)

		symbols := albummerge.NormalizeTitle("[]}[[}}}[]")
		other := albummerge.NormalizeTitle("⿻⿻…")
		assert.NotEmpty(t, symbols.N2)
		assert.NotEmpty(t, other.N2)
		assert.NotEqual(t, symbols.N2, other.N2)
		assert.NotEqual(t, symbols.N3, other.N3)
		assert.NotEqual(t, symbols.Base, other.Base)
	})
}
