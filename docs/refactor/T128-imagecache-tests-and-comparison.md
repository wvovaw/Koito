# T128 — тесты imagecache/HTTP-выдачи, регрессия legacy-кэша и сравнение с libvips

| | |
| --- | --- |
| Дата | 2026-12-21 |
| Задача | T128 (M5, BE, тесты), зависит от T125/T127 |
| Ветка / база | `refactor/m5`, `1bbd9ca` |
| Окружение замеров | Linux x86_64, AMD Ryzen 5 8400F (12 потоков), Go 1.27.5, libvips 8.19.0, bimg v1.1.9 |

## 1. Добавленные тесты

- `imagecache/imagecache_legacy_test.go` — регрессия старого libvips-кэша и
  конкурентности:
  - существующий старый размер (`yuu-vips-128.webp`) отдаётся байт-в-байт, без
    `source.webp` и без перезаписи/mtime-изменения;
  - ленивая генерация всех пяти размеров из старого `source.webp` (фикстура
    T122, закодированная libvips 200×100): `64x64`, `128x128`, `300x300/640x640/
    1000x1000` → `200x100` (по правилу T122 без upscale/crop), проверка WebP/VP8,
    размеров, неизменности `source.webp`, повторный запрос — cache hit без
    перегенерации;
  - пустой, обрезанный legacy WebP и текстовый `source.webp` дают ошибку
    `failed to cache source file in desired size`, не создают desired-файл и не
    оставляют временных файлов; после замены `source.webp` валидным кэш
    восстанавливается;
  - ошибка записи при `saveImage` не оставляет частичный/временный файл;
  - конкурентные `GetImage` для отсутствующего размера одного изображения
    объединяются в один вызов процессора (singleflight).
- `imagecache/imagecache_quality_test.go` + `imagecache/testdata/` — метрическая
  регрессия против зафиксированных выходов libvips/bimg (`yuu.jpg`: 64/128/300/
  source; PSNR/MAE по RGB, размер файла в пределах допуска, размеры, lossy VP8).
  Фикстуры закоммичены, поэтому тест не требует ни libvips, ни CGO.
- `engine/integration_image_serving_test.go` — HTTP-выдача `/image/...` через
  реальный роутер, БД и `imagecache`:
  - upload → GET всех пяти размеров: `Content-Type: image/webp`,
    `Cache-Control: public, max-age=2592000`, `Accept-Ranges: bytes`,
    `Last-Modified`, `Content-Length`, реальные размеры и пути кэша;
  - `HEAD`, условный `If-Modified-Since` → `304` без тела, `Range: bytes=0-3` →
    `206` + `Content-Range`; `ETag` эндпоинт сейчас не отдаёт;
  - невалидный UUID → `404` JSON `invalid image id`, отсутствующее изображение и
    невалидное имя файла (`bogus.webp`, `source.webp`) → `404` JSON
    `image not found`, битый legacy `source.webp` → `500` JSON
    `internal server error` без desired-файла, ошибка скачивания источника →
    дефолтная SVG `200 image/svg+xml`, `Cache-Control: no-store`.
- `internal/application/image_service_test.go` — невалидное имя файла даёт
  `ErrNotFound` до обращения к кэшу и скачиванию.
- `engine/integration_helpers_test.go` — тестовый `integrationEnv` хранит
  `imageCache` для проверки путей/файлов кэша.

## 2. Найденные баги и минимальные исправления

- `imagecache.Cache.GetImage` создавал `singleflight.Group` локально в каждом
  вызове, поэтому конкурентные запросы одного размера не объединялись и
  параллельно писали один файл. Группа перенесена в поле `Cache.resizeGroup`.
- `imagecache.Cache.saveImage` писал напрямую в целевой файл (`os.Create`), так
  что ошибка/обрыв записи оставлял частичный файл, который потом считался
  валидным cache hit. Теперь запись идёт во временный файл рядом, с проверкой
  close/chmod и атомарным `os.Rename`; при ошибке временный файл удаляется.
- `ImageService.GetImage` не валидировал имя размера до `ImageCache.GetImage`:
  реальный кэш возвращал ошибку парсинга, и `/image/.../bogus.webp` отдавал `500`
  вместо `404` (при том что fake-тест ожидал `404`). Теперь невалидный размер
  сразу маппится в `ErrNotFound`/`404`; описание `/image/...` в
  `api/openapi.yaml` уточнено, сгенерированные `openapi.gen.go`/`schema.d.ts`
  обновлены.

## 3. Сравнение с libvips baseline

libvips 8.19.0 и модуль `bimg v1.1.9` были доступны локально, поэтому эталонные
WebP для `yuu.jpg` перегенерированы отдельным временным бинарником с теми же
опциями T122 (`Width=Height=px, Crop=true, StripMetadata=true`, q85/q100), а
затем закоммичены в `imagecache/testdata/` (репозиторный код остаётся CGO-free).
Метрики посчитаны тестом `TestPureGoMatchesLibvipsReferenceYuu`:

| Вход / размер | pure-Go B | libvips B | pure/lib | PSNR pure↔vips | MAE pure↔vips |
| --- | ---: | ---: | ---: | ---: | ---: |
| `yuu.jpg` `64x64` | 1 618 | 1 212 | 1.33× | 29.59 дБ | 5.59 |
| `yuu.jpg` `128x128` | 3 690 | 3 398 | 1.09× | 35.41 дБ | 3.04 |
| `yuu.jpg` `300x300` | 9 672 | 9 766 | 0.99× | 39.47 дБ | 1.97 |
| `yuu.jpg` `source` | 23 944 | 23 542 | 1.02× | 45.60 дБ | 0.92 |

Показатели совпадают с D07/T124. Дополнительно локально собрана side-by-side
картинка pure-Go слева / libvips справа для `128x128` и `300x300` (артефакт в
`/tmp`, в репозиторий не входит): визуально различия не заметны; автотесты
дополнительно проверяют центр-кроп по полосам, EXIF orientation, alpha и края.

Бенчмарк `BenchmarkCompressImage` (вход JPEG 1600×1600, `CGO_ENABLED=0`,
`-count=3`, медианы; команда
`CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkCompressImage$' -benchmem -count=3 ./imagecache`):

| Размер | Время T122 (libvips) | Время pure-Go | WebP T122 | WebP pure-Go | Go B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `64x64` | 3.42 ms | 15.68 ms | 1 834 B | 2 114 B | 4 477 275 | 175 |
| `128x128` | 4.36 ms | 17.01 ms | 4 666 B | 4 962 B | 4 636 568 | 218 |
| `300x300` | 9.10 ms | 21.15 ms | 9 286 B | 9 270 B | 5 299 087 | 256 |
| `640x640` | 30.95 ms | 35.43 ms | 29 920 B | 26 404 B | 8 081 209 | 283 |
| `1000x1000` | 58.23 ms | 56.20 ms | 45 466 B | 33 502 B | 12 166 138 | 267 |
| `source` | 94.34 ms | 95.86 ms | 194 022 B | 148 914 B | 15 342 583 | 262 |

Паритет по времени на `640…source`, `64…300` медленнее (декод JPEG/Go-память),
файлы меньше на `640…source`. Go B/op несопоставим с C-heap libvips; пиковый RSS
из T125 — 45.8 MB против 103.0 MB у bimg (~2.2× ниже).

## 4. Проверки

- `CGO_ENABLED=0 make check` — зелёный: `go vet`, `golangci-lint` (0 issues),
  Go-тесты, web (101 файл / 499 тестов, coverage 95.17/88.16/94.12/96.12%),
  `fmt` и OpenAPI drift (Go + TS).
- `go test -race -count=1 ./imagecache ./internal/application ./internal/imageproc ./engine ./engine/handlers` — зелёный.
- Бенчмарк выше — зелёный (`ok github.com/gabehf/koito/imagecache`).
