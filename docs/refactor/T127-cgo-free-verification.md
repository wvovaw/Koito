# T127 — проверка CGO-free сборки, статичности и окружения без libvips

Окружение: Linux x86_64, Go `1.27.5-X:nodwarf5` (`go.mod` хочет `1.25.0`),
Node `v24.15.0`, pnpm `11.21.0`, Docker `29.10.1`.

## Проверки

- `CGO_ENABLED=0 make check` — **rc=0**: `go vet`, `golangci-lint` (0 issues),
  `go test`, `web` (typecheck, oxlint, Vitest **101 файл / 499 тестов**,
  coverage statements 95.17%, branches 88.16%, functions 94.12%, lines 96.12%),
  `go fmt`/`oxfmt`, OpenAPI drift (Go и TS).
- `CGO_ENABLED=0 go test -count=1 -timeout 120s ./...` — все пакеты `ok`
  (без test cache).
- `CGO_ENABLED=0 go build -ldflags='-s -w' -o koito ./cmd/api`:
  - `file`: `ELF 64-bit LSB executable, x86-64, ... statically linked, stripped`;
  - `ldd`: `not a dynamic executable`.
- Для сравнения обычный `go build` (без `CGO_ENABLED=0`, на машине с gcc)
  даёт `dynamically linked` бинарник с `libc.so.6`/`libresolv.so.2` — поэтому
  `CGO_ENABLED=0` закреплён в сборке (см. изменения ниже).
- `CGO_ENABLED=0 go list -deps ./cmd/api` не содержит `runtime/cgo`, `vips`,
  `bimg`.
- `go mod why github.com/h2non/bimg`:
  `(main module does not need package github.com/h2non/bimg)`.
- `make doctor` — `ready`: go, go modules, node, pnpm, node deps, tools,
  git hooks; проверок libvips/pkg-config/cgo headers в скрипте больше нет.
- `docker build -t koito:t127 .` — **rc=0**. Бинарник `/app/app`, извлечённый
  из образа: `statically linked`, `ldd` — `not a dynamic executable`,
  `readelf -d` — `There is no dynamic section in this file`.
- Smoke-контейнера: запуск с `KOITO_CONFIG_DIR=/tmp/koito`,
  `KOITO_DISABLE_MUSICBRAINZ=true`, `KOITO_SKIP_IMPORT=true`; в логах
  `Database connection established`, `Image sources initialized`,
  `Listening on :4110`; `GET /apis/web/v1/config` вернул `200`
  `{"default_theme":""}` (веб-статика и API раздаются).

## Изменения

- `Dockerfile`: в `backend`-стадии добавлен `ENV CGO_ENABLED=0` — образ
  собирается статическим без C-тулчейна/libvips.
- `.github/workflows/ci.yml`: job `Go` получил `env: CGO_ENABLED: "0"` —
  CI проверяет сборку/vet/lint/тесты в CGO-free режиме.
- `Makefile`: `go.build` собирает с `CGO_ENABLED=0` — `make build`/`make all`
  дают статический бинарник.

## Docker / CI / doctor без libvips

- `Dockerfile`: стадии `frontend` (node), `backend` (golang), `final`
  (debian:bookworm-slim) без `apt-get`, `libvips`, `pkg-config`, `vips`.
- `ci.yml`: нет установки `libvips-dev`/`vips`, `go build`/`make go.*` идут с
  `CGO_ENABLED=0`.
- `docker.yml`: только `docker/build-push-action`, build-args версий Go/Node из
  `go.mod`/`.nvmrc`; `astro.yml` — только pnpm/Node.
- `scripts/doctor.sh`: не проверяет и не требует libvips/pkg-config/`build/cgo`.
- Вне исторических `docs/refactor/*` и комментариев/имени legacy-теста
  `imagecache_characterization_test.go` упоминаний bimg/libvips в Go-коде и
  сборке нет (`sharp-libvips*` в `pnpm-lock.yaml` — зависимость Astro, не CGO).
