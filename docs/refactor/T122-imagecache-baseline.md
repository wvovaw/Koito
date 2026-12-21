# T122 — characterization и baseline `imagecache` (bimg/libvips)

Зафиксировано до замены процессора (T123+): поведение и метрики текущей
реализации `imagecache` на `bimg` (`h2non/bimg v1.1.9`) и `libvips 8.19.0`.

Тесты: `imagecache/imagecache_characterization_test.go`.
Бенчмарк: `imagecache/imagecache_benchmark_test.go` (`BenchmarkCompressImage`).

## Поведение (контракт для сравнения с pure-Go PoC)

- Размеры: `64x64`, `128x128`, `300x300`, `640x640`, `1000x1000`, `source`.
- `bimg.Options`: `Width=px`, `Height=px`, `Crop=true` (центральный квадратный кроп),
  `Enlarge` не включён (false), `Quality=85` для именованных размеров и `Quality=100`
  для `source`, `StripMetadata=true`, `Type=WEBP`.
- `source`: `px = min(width, height, 1200)`, затем центральный квадрат `px x px`
  (например, `1300x1300` → `1200x1200`, `1200x600` → `600x600`, `300x100` → `100x100`).
- Именованные размеры:
  - если `px <= max(width, height)` — центральный квадрат `px x px` (кроп, затем
    масштабирование; может увеличивать после кропа: `1200x600` при `1000` → `1000x1000`,
    `300x100` при `300` → `300x300`);
  - если `px > max(width, height)` — изображение не кропается и не увеличивается,
    сохраняет исходные `width x height` (но всё равно перекодируется в WebP с quality 85;
    например `300x100` при `640`/`1000` → `300x100`, `50x50` при любом размере → `50x50`).
- Центр-кроп проверен по обеим осям (изображения из трёх цветных полос).
- Качество: для `128x128` на входе `small` (q85) и `source` (q100) дают одинаковые
  `128x128`, но `source` заметно больше по байтам; на детализированном `1300x1300`
  размеры файлов растут монотонно `64 < 128 < 300 < 640 < 1000 < source`.
- Метаданные: EXIF/ICC/XMP вырезаются (в выходном WebP нет чанков `EXIF`/`XMP `/`ICCP`,
  только lossy `VP8 `), EXIF orientation применяется до кропа/масштабирования
  (orientation 6 поворачивает изображение), в выходе orientation отсутствует.
- MIME/формат: на выходе всегда WebP (`RIFF....WEBP`, lossy `VP8 `),
  `GetImage` возвращает `Mime: "image/webp"`; ленивая генерация всех пяти размеров
  из `source.webp` работает.
- Входные форматы: JPEG, PNG, GIF, WebP.
- Ошибки/битые файлы: пустой ввод, текст, битый/обрезанный заголовок JPEG, обрезанный
  WebP возвращают ошибку `compressImage` без создания файла; лимиты `20 MiB`,
  `8192px`, `25M` пикселей — см. существующие тесты `imagecache_test.go`.
  Особенность libvips: обрезанный JPEG с целым заголовком (тело укорочено) не
  отклоняется — libvips декодирует доступную часть и отдаёт валидный WebP.

## Baseline бенчмарка

Окружение: Linux x86_64, AMD Ryzen 5 8400F (12 потоков), Go 1.27.5, libvips 8.19.0.
Команда:

```
CGO_CFLAGS="-I$PWD/build/cgo" go test -run '^$' -bench '^BenchmarkCompressImage$' -benchmem -count=3 ./imagecache
```

Вход: сгенерированный JPEG `1600x1600` (quality 90, пиксели `R=x`, `G=y`, `B=x+y`),
одинаковый для всех sub-benchmark. Медианы трёх прогонов:

| Размер | Время | Выход WebP | Память | Аллокации |
| --- | ---: | ---: | ---: | ---: |
| `64x64` | 3.42 ms/op | 1 834 B | 494 016 B/op | 34 allocs/op |
| `128x128` | 4.36 ms/op | 4 666 B | 496 825 B/op | 33 allocs/op |
| `300x300` | 9.10 ms/op | 9 286 B | 501 433 B/op | 33 allocs/op |
| `640x640` | 30.95 ms/op | 29 920 B | 524 732 B/op | 32 allocs/op |
| `1000x1000` | 58.23 ms/op | 45 466 B | 541 116 B/op | 32 allocs/op |
| `source` (`1200x1200`, q100) | 94.34 ms/op | 194 022 B | 688 561 B/op | 32 allocs/op |

Замечание для T125: helper `decodeWebP` в characterization-тестах использует
`bimg`/libvips для декодирования пикселей; при удалении `bimg` его нужно заменить
на `golang.org/x/image/webp` (и перегенерировать/оставить статичную base64-фикстуру
входа при необходимости).
