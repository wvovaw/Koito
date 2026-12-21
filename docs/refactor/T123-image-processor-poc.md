# T123 — PoC pure-Go `ImageProcessor`

PoC за интерфейсом в `internal/imageproc`, production-код (`imagecache`,
`bimg`, Makefile/CI) не менялся. Цель — проверить, что контракт T122 можно
воспроизвести без CGO/libvips, и собрать основу для решения T124.

## Что в PoC

- `internal/imageproc/processor.go`:
  - `ImageProcessor` интерфейс: `Process(ctx, io.Reader, Size) ([]byte, error)`.
  - `PureGo` реализация: вход JPEG/PNG/GIF/WebP (`image/jpeg`, `image/png`,
    `image/gif`, `golang.org/x/image/webp`), размеры через `image.DecodeConfig`,
    лимиты как в `imagecache`: `20 MiB` входа, `8192px` сторона, `25M` пикселей,
    дополнительные checks `ctx.Err()` между стадиями.
  - Контракт размеров как T122: `64/128/300/640/1000` и `source=1200`;
    если `px <= max(w,h)` — центральный квадрат `min(w,h)` и масштаб в
    `px x px` (допускается upscale), иначе исходные `w x h` без кропа/ресайза.
  - Ресайз/кроп: `golang.org/x/image/draw`, `ApproxBiLinear`, приёмник
    `*image.RGBA` (быстрый путь x/image/draw); для не-непрозрачных изображений
    результат конвертируется в `NRGBA` перед энкодером (alpha сохраняется).
  - Кодирование WebP: `github.com/deepteams/webp v1.2.9` (pure Go, без
    зависимостей, MIT/libwebp-derived), lossy VP8, quality `85` (`100` для
    `source`), Method `4`. Метаданные не передаются в энкодер — strip metadata
    по построению.
- `internal/imageproc/exif.go`: извлечение EXIF orientation из JPEG APP1,
  PNG `eXIf`, WebP `EXIF`; применение orientation 2–8 до кропа/ресайза.
- `internal/imageproc/processor_test.go` и `*_benchmark_test.go`:
  размеры/кроп/качество/порядок размеров/EXIF+orientation/форматы/alpha/
  битые входы/лимиты/ошибки/контекст, бенчмарк на том же входе, что T122
  (JPEG `1600x1600`, quality 90, `R=x,G=y,B=x+y`).

Выбор `x/image/draw` вместо `imaging`/`bild`: достаточно `x/image` (уже нужен
для WebP-декодера), меньше зависимостей. `CatmullRom` в x/image/draw на
уменьшении 1600² аллоцирует `[4]float64` на `dstWidth*srcHeight`
(до ~50 MiB) — поэтому PoC использует `ApproxBiLinear`. Визуальное сравнение
качества с libvips в T123 не проводилось (кандидат для T128).

## Кандидаты WebP-энкодеров

Проверялись в PoC-прогонах (временные бенчмарки, в коммит вошёл только
выбранный `deepteams/webp`):

- `github.com/deepteams/webp v1.2.9` — выбран: чистый Go, lossy+lossless,
  quality/method, без транзитивных зависимостей (`go 1.24.2`).
  На PoC-процессоре `source` ~68 ms/42.8 KiB (q85) при ~13.6 MiB Go alloc.
- `github.com/gen2brain/webp v0.6.4` — libwebp через WASM→Go, без
  `nodynamic` пытается `dlopen` системный `libwebp`; transpiled-путь заметно
  медленнее и тяжелее на больших размерах (`1000x1000` ~285 ms/41.9 KiB/34.9 MiB,
  `source` ~393 ms/51.9 KiB/48.1 MiB на том же resize-пайплайне).
- `github.com/HugoSmits86/nativewebp v1.3.0` — только VP8L lossless, quality
  не поддерживает (для одинакового кадра `128x128` `small` и `source` совпадают,
  контракт T122 по quality не выполняется), размеры/скорость нестабильны на
  синтетическом входе — для PoC отклонён.
- JPEG-fallback (stdlib `image/jpeg`, q85, только как замер): быстрее
  `deepteams` на крупных размерах (`source` ~57 ms), но файлы обычно в
  ~1.5–2.3× больше WebP на `64…1000`; потребует менять формат/URL/MIME/кэш
  (решение T124).

## Бенчмарки против baseline T122

Окружение то же: Linux x86_64, AMD Ryzen 5 8400F (12 потоков), Go 1.27.5,
libvips 8.19.0. Команды:

```sh
CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkProcess$' -benchmem -count=3 ./internal/imageproc
CGO_CFLAGS="-I$PWD/build/cgo" CGO_ENABLED=1 go test -run '^$' -bench '^BenchmarkCompressImage$' -benchmem -count=3 ./imagecache
```

Медианы трёх прогонов (baseline — из `T122-imagecache-baseline.md`, PoC — из
прогона выше):

| Размер | Baseline время | PoC время | Δ время | Baseline WebP | PoC WebP | Δ размер | Baseline B/op | PoC B/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `64x64` | 3.42 ms | 15.70 ms | 4.6× медленнее | 1 834 B | 2 114 B | +15% | 494 016 | 4 471 359 |
| `128x128` | 4.36 ms | 17.10 ms | 3.9× медленнее | 4 666 B | 4 962 B | +6% | 496 825 | 4 626 699 |
| `300x300` | 9.10 ms | 21.11 ms | 2.3× медленнее | 9 286 B | 9 270 B | −0.2% | 501 433 | 5 415 071 |
| `640x640` | 30.95 ms | 35.50 ms | 1.15× медленнее | 29 920 B | 26 404 B | −12% | 524 732 | 7 869 245 |
| `1000x1000` | 58.23 ms | 56.22 ms | 0.97× | 45 466 B | 33 502 B | −26% | 541 116 | 11 993 714 |
| `source` (`1200x1200`, q100) | 94.34 ms | 96.20 ms | 1.02× | 194 022 B | 148 914 B | −23% | 688 561 | 16 255 574 |

Аллокации: PoC `~170–303 allocs/op` против `32–34 allocs/op` у baseline.
Важно про память: у baseline `B/op` — только Go-heap, пиксели libvips живут в
C-heap и в `-benchmem` не попадают; у pure-Go декодированные пиксели и буферы
ресайза/энкодера — в Go-heap. Поэтому таблица `B/op` не доказывает рост общего
RSS в ~10–20×; для честного сравнения RSS/пиковой памяти нужен замер процесса
в T125/T128.

Поведенческие отличия, зафиксированные тестами PoC:

- Форматы JPEG/PNG/GIF/WebP на входе, на выходе lossy WebP (`VP8 `), MIME
  остаётся `image/webp`.
- EXIF/ICC/XMP в выход не попадают; EXIF orientation применяется (проверены
  orientation 1 и 6 на JPEG, unit-тест всех 1–8).
- Обрезанный JPEG с целым заголовком (тело укорочено) pure-Go декодер
  отклоняет ошибкой; libvips в T122 его декодировал. Остальные битые входы
  (пустой, текст, битый заголовок JPEG, обрезанный WebP) дают ошибку.
- Alpha сохраняется (PNG с полупрозрачностью → WebP с `ALPH`, проверено).

## Выводы для T124/T125

- PoC подтверждает: pure-Go `ImageProcessor` воспроизводит контракт
  `imagecache` (размеры, центр-кроп, quality, strip metadata + orientation,
  форматы, лимиты/ошибки), работает с `CGO_ENABLED=0` для пакета
  `internal/imageproc`.
- WebP остаётся практичным: `deepteams/webp` даёт сопоставимый/меньший размер
  и паритет по скорости на `640…source`; на мелких размерах pure-Go медленнее
  (~2–5×) из-за полного декода JPEG/Go-аллокаций.
- Кандидат для T124: WebP через `deepteams/webp` (путь кэша/`.webp`/MIME не
  меняется) либо JPEG/PNG fallback, если приоритет — минимум зависимостей и
  скорость мелких размеров важнее размера файла. Окончательный выбор и
  визуальный/качественный чек — за T124/T128.
- Production не тронут: `bimg`/CGO-флаги остаются до T125/T126.
