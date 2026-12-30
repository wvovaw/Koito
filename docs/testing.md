# Тесты в Go

Развёрнутые примеры к правилам тестирования из [`CODING_STANDARDS.md`](../CODING_STANDARDS.md): сначала прочитай суть правил там, здесь — как это выглядит в коде.

## Проверки без «простыни» из `if`

Не собирайте проверки полей в один длинный `if` с цепочкой `||`/`&&` и ручным `t.Fatalf`: в таком условии невозможно понять, какое поле не совпало, а сообщение об ошибке печатает весь объект. Используйте отдельные `require`/`assert` проверки по полям (или `require.Len`/`require.Equal` для срезов и структур) — при падении сразу видно ожидаемое и фактическое значение.

Плохо:

```go
if len(artists) != 1 {
    t.Fatalf("unexpected artists: %+v", artists)
}
artist := artists[0]
if artist.ID != "0383dadf-2a4e-4d10-a46a-e9e041da8eb3" || artist.Name != "Queen" ||
    artist.Disambiguation != "British rock band" || artist.CountryCode() != "GB" ||
    artist.Area.Name != "United Kingdom" || artist.Type != "Group" ||
    artist.LifeSpan != (MusicBrainzLifeSpan{Begin: "1970", End: "1991", Ended: true}) ||
    artist.Score != 100 || len(artist.Aliases) != 2 ||
    artist.Aliases[0].Name != "Queen" || artist.Aliases[1].Name != "クイーン" {
    t.Fatalf("unexpected artist: %+v", artist)
}
```

Хорошо:

```go
require.Len(t, artists, 1)
artist := artists[0]
require.Equal(t, "0383dadf-2a4e-4d10-a46a-e9e041da8eb3", artist.ID)
require.Equal(t, "Queen", artist.Name)
require.Equal(t, "British rock band", artist.Disambiguation)
require.Equal(t, "GB", artist.CountryCode())
require.Equal(t, "United Kingdom", artist.Area.Name)
require.Equal(t, "Group", artist.Type)
require.Equal(t, MusicBrainzLifeSpan{Begin: "1970", End: "1991", Ended: true}, artist.LifeSpan)
require.Equal(t, 100, artist.Score)
require.Equal(t, []MusicBrainzArtistAlias{
    {Name: "Queen", Primary: true},
    {Name: "クイーン", Primary: true},
}, artist.Aliases)
```

## Удалённая функциональность

Если функциональность удалена, удаляй и тест, который её проверял. Не заменяй его проверкой отсутствия (`queryBy...`, `not.toBeInTheDocument()` и т.п.): такая проверка фиксирует деталь реализации и мешает будущим изменениям, не подтверждая пользу.
