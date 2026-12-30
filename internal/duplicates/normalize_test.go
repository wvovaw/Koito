package duplicates_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/duplicates"
)

func TestNormalizeTitle(t *testing.T) {
	t.Run("case whitespace yo and punctuation", func(t *testing.T) {
		keys := duplicates.NormalizeTitle("  Ёжик   — Ёж,  ")
		assert.Equal(t, "ежик — еж,", keys.N1)
		assert.Equal(t, "ежик еж", keys.N2)
		assert.Equal(t, "ezhik ezh", keys.N3)
	})

	t.Run("diacritics are removed from latin", func(t *testing.T) {
		assert.Equal(t, "rio", duplicates.NormalizeTitle("Río").N1)
		assert.Equal(t, "cafe", duplicates.NormalizeTitle("Café").N1)
	})

	t.Run("cyrillic yo maps to e and does not match cursive letter", func(t *testing.T) {
		assert.Equal(t, "буду твоим песиком", duplicates.NormalizeTitle("Буду твоим пёсиком").N2)
		assert.Equal(t, "budu tvoim pesikom", duplicates.NormalizeTitle("Буду твоим пёсиком").N3)
		assert.Equal(t, "budu tvoim pesikom", duplicates.NormalizeTitle("Budu tvoim pesikom").N3)
	})

	t.Run("transliteration canonicalizes variants", func(t *testing.T) {
		assert.Equal(t, "vse hotjat menja pocelovat", duplicates.NormalizeTitle("Все хотят меня поцеловать").N3)
		assert.Equal(t, "vse hotjat menja pocelovat", duplicates.NormalizeTitle("Vse khotjat menja potselovat'").N3)
		assert.Equal(t, "tipichnaja vecherinka s bassejnom", duplicates.NormalizeTitle("Типичная вечеринка с бассейном").N3)
		assert.Equal(t, "tipichnaja vecherinka s bassejnom", duplicates.NormalizeTitle("Tipichnaja vecherinka s basseynom").N3)
		assert.Equal(t, "pornhab krismas klab", duplicates.NormalizeTitle("Порнхаб Крисмас клаб").N3)
		assert.Equal(t, "pornhab krismas klab", duplicates.NormalizeTitle("PORNKHAB KRISMAS KLAB").N3)
	})

	t.Run("apostrophes soft and hard signs disappear", func(t *testing.T) {
		assert.Equal(t, "8 sposobov kak brosit", duplicates.NormalizeTitle("8 sposobov kak brosit'...").N3)
		assert.Equal(t, "8 sposobov kak brosit", duplicates.NormalizeTitle("8 способов как бросить...").N3)
		assert.Equal(t, "schuka jod", duplicates.NormalizeTitle("Щука, Йод, Ъ").N3)
	})

	t.Run("punctuation is removed", func(t *testing.T) {
		assert.Equal(t, "ctrlzzz", duplicates.NormalizeTitle("CTRL+Zzz").N2)
		assert.Equal(t, "habibati", duplicates.NormalizeTitle("#HABIBATI").N2)
		assert.Equal(t, "магниты", duplicates.NormalizeTitle("Маг-ни-ты").N2)
		assert.Equal(t, "dg", duplicates.NormalizeTitle("D&G").N2)
	})

	t.Run("base strips edition tails", func(t *testing.T) {
		plain := duplicates.NormalizeTitle("The Downward Spiral")
		deluxe := duplicates.NormalizeTitle("The Downward Spiral (Deluxe Edition)")
		require.Equal(t, plain.N3, deluxe.Base)
		assert.NotEqual(t, deluxe.N3, deluxe.Base)
		assert.Equal(t, "the downward spiral", deluxe.Base)

		remaster := duplicates.NormalizeTitle("Morningrise - 2023 Abbey Road Remaster")
		assert.Equal(t, duplicates.NormalizeTitle("Morningrise").N3, remaster.Base)

		partRu := duplicates.NormalizeTitle("ОЧЕНЬ СТРАШНАЯ МОЛЛИ 3 (Часть 1)")
		partEn := duplicates.NormalizeTitle("OCHEN' STRASHNAJA MOLLI 3 (Pt. 1)")
		require.NotEmpty(t, partRu.Base)
		assert.Equal(t, partRu.Base, partEn.Base)
		assert.Equal(t, "ochen strashnaja molli 3", partRu.Base)

		bonus := duplicates.NormalizeTitle("Album [Collector's Edition]")
		assert.Equal(t, duplicates.NormalizeTitle("Album").N3, bonus.Base)
	})

	t.Run("base keeps live instrumental and acoustic", func(t *testing.T) {
		plain := duplicates.NormalizeTitle("Концерт")
		live := duplicates.NormalizeTitle("Концерт (Live)")
		instrumental := duplicates.NormalizeTitle("Концерт (Инструментал)")
		acoustic := duplicates.NormalizeTitle("Концерт (Акустика)")
		assert.NotEqual(t, plain.Base, live.Base)
		assert.NotEqual(t, plain.Base, instrumental.Base)
		assert.NotEqual(t, plain.Base, acoustic.Base)
		assert.Contains(t, live.Base, "live")
		assert.Contains(t, instrumental.Base, "instrumental")
		assert.Contains(t, acoustic.Base, "akustik")
	})

	t.Run("empty and symbolic titles are guarded", func(t *testing.T) {
		empty := duplicates.NormalizeTitle("   ")
		assert.Empty(t, empty.N1)
		assert.Empty(t, empty.N2)
		assert.Empty(t, empty.N3)
		assert.Empty(t, empty.Base)

		quotes := duplicates.NormalizeTitle("'''")
		assert.NotEmpty(t, quotes.N1)
		assert.NotEmpty(t, quotes.N2)
		assert.Empty(t, quotes.N3)

		symbols := duplicates.NormalizeTitle("[]}[[}}}[]")
		other := duplicates.NormalizeTitle("⿻⿻…")
		assert.NotEmpty(t, symbols.N2)
		assert.NotEmpty(t, other.N2)
		assert.NotEqual(t, symbols.N2, other.N2)
		assert.NotEqual(t, symbols.N3, other.N3)
		assert.NotEqual(t, symbols.Base, other.Base)
	})
}
