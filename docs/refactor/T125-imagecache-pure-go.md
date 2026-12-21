# T125 — интеграция pure-Go `imageproc` в `imagecache`

Формат остаётся WebP (D07): URL `/image/{uuid}/{size}.webp`, `Mime: image/webp`,
путь кэша `image_cache/<prefix>/<uuid>/<size>.webp` и фронт не менялись.
Миграция/перегенерация `source.webp` не требуется.

## Изменения

- `imagecache.Cache` создаёт `imageproc.PureGo{}` и обрабатывает вход через
  `internal/imageproc` (`compressImageWith`), без `bimg`/libvips. `DownloadImage`
  передаёт свой контекст в процессор; `SaveImage`/`GetImage` используют
  `context.Background()` (их публичные сигнатуры не менялись).
- Сохранены лимиты `20 MiB`/`8192px`/`25M` пикселей, центр-кроп, upscale по
  `px <= max(w,h)`, `source` до `1200` (q100) и q85 для именованных размеров,
  EXIF orientation и strip metadata; ошибки по-прежнему оборачиваются в
  `compressImage: ...`, а `GetImage` возвращает `fs.ErrNotExist` на промах кэша.
- Из `imagecache` удалены дублирующие `bimg`-хелперы `imageDimensions` и
  `checkImageDimensions`; проверки лимитов остались в `imageproc` и покрыты
  тестами `imagecache`/`imageproc`.
- `bimg` больше не импортируется Go-кодом (остаётся только в `go.mod` и
  исторических документах/комментарии до T126); CGO-флаги, Makefile, Docker/CI
  не тронуты (T126/T127).

## Тесты и поведение

- `imagecache_characterization_test.go`: `decodeWebP` переведён на
  `golang.org/x/image/webp`; обрезанный JPEG с целым заголовком (тело укорочено)
  теперь ожидаемо возвращает ошибку `compressImage` вместо частичного декода
  libvips; добавлен тест ленивой генерации `128x128.webp` из старого
  `source.webp`, закодированного libvips (`webpFixture`), с проверкой MIME/пути.
- `imagecache_test.go`: удалён тест удалённого `checkImageDimensions`; лимиты
  по-прежнему проверяются через `compressImage` (`exceed limit`) и в
  `internal/imageproc`.
- Существующие проверки MIME/headers (`image/webp` в `GetImage` и в
  `engine/handlers`, `Content-Type: image/webp` на `/image/...`) и
  интеграционный upload→serve остаются зелёными.

## Бенчмарки

Команда: `CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkCompressImage$'
-benchmem -count=3 ./imagecache` (вход — JPEG `1600x1600`, q90, как в T122).
Медианы трёх прогонов:

| Размер | Время | Выход WebP | Go B/op | allocs/op | Baseline T122 |
| --- | ---: | ---: | ---: | ---: | ---: |
| `64x64` | 15.62 ms | 2 114 B | 4 482 403 | 175 | 3.42 ms / 1 834 B |
| `128x128` | 17.23 ms | 4 962 B | 4 626 154 | 224 | 4.36 ms / 4 666 B |
| `300x300` | 20.95 ms | 9 270 B | 5 225 904 | 257 | 9.10 ms / 9 286 B |
| `640x640` | 35.45 ms | 26 404 B | 7 788 538 | 280 | 30.95 ms / 29 920 B |
| `1000x1000` | 56.53 ms | 33 502 B | 11 864 814 | 269 | 58.23 ms / 45 466 B |
| `source` (`1200x1200`, q100) | 96.46 ms | 148 914 B | 15 380 095 | 297 | 94.34 ms / 194 022 B |

Совпадает с PoC T123: паритет на `640…source`, медленнее на `64…300`
(декод JPEG и Go-аллокации), файлы меньше на `640…source`.

## Пиковая память процесса (RSS)

Метод: обработка всех шести размеров по одному разу на том же входе
`1600x1600`, замер `ru_maxrss` процесса-потомка.

- Pure-Go (`imagecache.test -test.bench '^BenchmarkCompressImage$'
  -test.benchtime=1x`, `CGO_ENABLED=0`): **45 816 KB** (~44.7 MiB).
- Baseline `bimg`/libvips (отдельный бинарник, повторяющий старые
  `bimg.Options`: `Crop`, q85/q100, `StripMetadata`, WebP): **103 004 KB**
  (~100.6 MiB).

Итог: пиковый RSS процесса при обработке набора размеров примерно в 2.2× ниже,
чем с libvips. Визуальное сравнение/подбор фильтра ресайза остаются на T128
(метрики PSNR/MAE из D07 применимы: энкодер и параметры те же).

## Проверки

- `CGO_ENABLED=0 go test ./imagecache ./internal/imageproc`
- `go test -race ./imagecache ./internal/imageproc`
- `go test ./engine/... ./internal/application/...`
- `make check`
