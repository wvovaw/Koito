# T130 — финальная проверка M6

Дата: 2026-12-21. Ветка: `refactor/m6` (база `346a64b`, ветка от завершённого GATE M5).
Окружение: локальный Go `1.27.5`, CI Go `1.25.0` (из `go.mod`), Node `24.15.0`, pnpm `11.21.0`,
`CGO_ENABLED=0`. `make doctor` — `ready`.

## 1. Локальные проверки

| Проверка | Команда | Результат |
| --- | --- | --- |
| Полный чек (локальный Go 1.27.5) | `CGO_ENABLED=0 make check` | **exit 0**: `go vet`, `golangci-lint` 0 issues, все Go-пакеты `ok`, web typecheck, `oxlint` без предупреждений, Vitest **101 файл / 499 тестов**, coverage **95.17 / 88.16 / 94.12 / 96.12** (пороги 95/88/94/96), fmt, `api.check.go` + `api.check.ts` |
| Полный чек в версии CI | `GOTOOLCHAIN=go1.25.0 CGO_ENABLED=0 make check` | **exit 0** (те же результаты; Go-команды и тесты выполнены тулчейном 1.25.0) |
| Сборка Go в версии CI | `GOTOOLCHAIN=go1.25.0 CGO_ENABLED=0 go build ./...` | **exit 0** |
| Go tests `-shuffle=on` | `CGO_ENABLED=0 go test -shuffle=on -count=1 ./...` | **exit 0**, все пакеты `ok` |
| Go tests `-race -shuffle=on` | `go test -race -shuffle=on -count=1 ./...` | **exit 0**, все пакеты `ok` (race требует CGO, поэтому без `CGO_ENABLED=0`) |
| Web build (SPA + gzip) | `make web.build` | **exit 0**, `apps/web/build/client/index.html`, каталога `build/server` нет |
| Статический бинарник | `CGO_ENABLED=0 go build -ldflags='-s -w' ./cmd/api/main.go` + `file`/`ldd` | `statically linked`, `stripped`; `ldd`: `not a dynamic executable` |
| CGO/bimg/vips в зависимостях | `CGO_ENABLED=0 go list -deps ./cmd/api`; `go mod why github.com/h2non/bimg` | `runtime/cgo`, `bimg`, `vips` отсутствуют; `go mod why` пуст (`main module does not need package ...`) |
| Dockerfile check | `docker build --check .` | `Check complete, no warnings found.` (полный `docker build` не перезапускался — Dockerfile не менялся с T127) |
| SIGTERM smoke | собранный бинарник с временным `KOITO_CONFIG_DIR`, `GET /apis/web/v1/config` → 200, затем `SIGTERM` | процесс завершился с кодом `0`, в логе `Received server shutdown notice` → `Shutdown successful` |

## 2. CI GitHub Actions

- На ветке `refactor/m6` PR/запусков CI нет (ветка локальная, не пушилась; пуш запрещён условиями T130).
- Последний доступный PR — **#16** (`refactor/m5`, head `346a64b`, совпадает с базой `refactor/m6`):
  - **Web** — `SUCCESS`;
  - **Go** — `FAILURE`, единственный упавший шаг — `Check Go API drift` (`make api.check.go`).
- Причина падения CI (воспроизведена локально): `oapi-codegen v2.8.2` встраивает
  deflate-сжатую спецификацию, и байты сжатия зависят от версии Go-тулчейна, которым собран
  генератор. Локально `bin/oapi-codegen` был собран Go 1.27.5, в CI (`setup-go` по `go.mod`) —
  Go 1.25.0; сгенерированный `swaggerSpec` отличался, хотя JSON спецификации тот же.
  Подтверждено сборкой `oapi-codegen@v2.8.2` с `GOTOOLCHAIN=go1.25.0`: её вывод совпадает с
  diff из CI.
- **Исправление в T130:** в `Makefile` добавлен `GO_TOOLCHAIN := go$(awk ... go.mod)` и
  `oapi-codegen` в `make tools` собирается с `GOTOOLCHAIN=$(GO_TOOLCHAIN)`; `openapi.gen.go`
  перегенерирован тулчейном Go 1.25.0. `make api.check.go` теперь зелёный и локально (Go 1.27.5
  с пересобранным `bin/oapi-codegen`), и в CI (Go 1.25.0). Разработчикам со старым `./bin`
  нужно выполнить `make tools` (или `make setup`).
- После пуша ветки/PR T130 нужно убедиться в зелёном CI; на момент отчёта зелёный CI для самого
  T130-коммита не наблюдался, так как пуш не выполнялся.

## 3. Аудит high-рисков

### Backend (`02-backend-audit.md`, high)

| ID | Риск | Статус | Подтверждение |
| --- | --- | --- | --- |
| B-01 | `sqlite → catalog` | закрыт | T42 (`BuildImageList` в `models`), `catalog` удалён в T52, arch-тест `sqlite/arch_test.go` |
| B-02 | бизнес-логика в handlers, `importer → handlers` | закрыт | T43/T49–T53: `application`-сервисы, `internal/lbz`, `importer`/`export`/`catalog` удалены, arch-тесты |
| B-03 | IDOR удаления API-ключа | закрыт | T14 (`DeleteApiKey(ctx, userID, id)` + 404), T51 (SHA-256 хеши API-ключей) |
| B-04 | cookie без `Secure`/`SameSite`, сессии | закрыт | T15 (`KOITO_COOKIE_SECURE`, `SameSite=Lax`, политика 24ч/30д, CSRF logout) |
| B-05 | LBZ relay до валидации/auth | закрыт | T16 (валидация/auth до relay, лимит relay-горутин), T17 (надёжный relay) |
| B-06 | deadlock SQLite `MaxOpenConns(1)`/rows | закрыт | T20, T64/T65 (rows/rows.Err, UnitOfWork), T70 (пул 8 + `_txlock=immediate`) |
| B-07 | неатомарные `Save*` + алиасы | закрыт | T21 (алиасы в той же tx), T64 (составные операции через UnitOfWork) |

### Frontend (`03-frontend-audit.md`, high H1–H9)

Закрыты в M1–M3: H1 (`ChartLayout`/пагинация, T30/T84), H2 (`PeriodControls`/чистые даты, T31/T97),
H3 (`AppProvider` error/retry, T33/T57), H4 (`ErrorBoundary` + `/yuu.jpg`, T34), H5
(`ImageDropHandler`/цель загрузки, T32/T85), H6 (мутации в рендере, T35), H7 (reload/гонки/
инвалидация, T28/T36/T58/T117), H8 (единый OpenAPI-клиент, T27/T54–T59), H9 (запросы в
`features/*/api`, T56–T90). Факт: в production `apps/web/app` нет прямого `fetch(` вне
`shared/api/client.ts`, `oxlint` 0 warnings, strict TS/границы импортов включены.

## 4. Аудит оставшихся замечаний

| Замечание | Статус / действие |
| --- | --- |
| `RequestIDHook` не подключён к логгеру | **Исправлено:** `initLogger` подключает `middleware.RequestIDHook` через `l.Hook(...)`; тест хука есть в `engine/middleware/middleware_test.go`; request-scoped логгер middleware уже пишет `request_id`, smoke-лог подтверждает `request_id=...` |
| `TestNowPlaying` зависит от порядка тестов | **Закрыто:** отдельного `TestNowPlaying` в `engine` нет (перенесён/переписан в T110), полный `-shuffle=on` зелёный |
| `OptsFromRequest` не клампит `limit`/игнорирует `period` | **Закрыто T69:** валидация в `internal/transport/http/query` (`limit` 1..500, `period` по whitelist, 400), fuzz/табличные тесты |
| `GetImageSource` возвращает `("", nil)` | **Закрыто T65:** возвращает обёрнутый `db.ErrNotFound`, тесты `sqlite/images_test.go` |
| `PruneOrphanedImages` удаляет файлы при ошибке БД | **Исправлено:** при ошибке `ImagesWithAssociations` возвращает обёрнутую ошибку и ничего не удаляет; тест обновлён (`association error propagated without deleting`) |
| Логирование перенесённой catalog-логики в application опущено | **Остаётся осознанным ограничением:** arch-тест запрещает `logger` в `application`; ошибки возвращаются в transport/engine и логируются там. Не high-риск (наблюдаемость) |
| `PassthroughTxManager` | **Закрыто для production:** остаётся только тестовым helper'ом в `ports`; composition root (`engine/app.go`) передаёт `sqlite` как `TxManager` и `UnitOfWork` |
| Ручной SIGTERM `engine.Run` не покрыт автотестом | **Частично:** автоматического теста `Run`/startup по-прежнему нет (engine coverage ~50.9%); ручной SIGTERM smoke в T130 прошёл (exit 0, graceful shutdown). Остаточный риск — отсутствие регрессионного автотеста |
| Multipart с реальным `File` через сетевой слой в jsdom | **Остаётся ограничением тестовой среды (T60):** backend multipart `File` покрыт контрактными/интеграционными тестами (T76/T128), фронтовые `ImageDropHandler`/`operations` проверяют `File`/`FormData`; jsdom-сеть с `Blob` не проверяется |
| `logger.New` меняет глобальный `zerolog.TimeFieldFormat`; `cfg.Load` процессно-глобальный | **Остаётся:** не high-риск; тесты не используют `t.Parallel()` для cfg-зависимых сценариев |

## 5. Изменённые файлы T130

- `Makefile` — пин тулчейна для сборки `oapi-codegen` по `go.mod` (стабильный `api.check.go`).
- `internal/api/openapi/openapi.gen.go` — перегенерация с Go 1.25.0 (изменился только
  `swaggerSpec`; модели/DTO не менялись).
- `engine/engine.go` — подключён `RequestIDHook`.
- `internal/application/image.go`, `internal/application/image_service_test.go` —
  `PruneOrphanedImages` не удаляет кэш при ошибке запроса ассоциаций.
- `docs/refactor/T130-final-verification.md` — этот отчёт.

`docs/refactor/TASKS.md` и `docs/refactor/DECISIONS.md` не редактировались; T131+ не выполнялись.
