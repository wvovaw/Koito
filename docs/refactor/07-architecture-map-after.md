# Архитектурная карта Koito после рефакторинга

- **Дата среза:** 2026-12-21
- **Ревизия:** `56342bc` (ветка `refactor/m6`, T130 завершён)
- **Область:** сервер на Go (`cmd/api`, `engine`, `internal`, `imagecache`, `queue`, `db`), веб-клиент `apps/web`, документация `apps/docs`, API-контракт `api/`, сборка/CI/линтеры
- **Метод:** статическое чтение исходников, `go list` для точных рёбер импорта, `find`/`wc` для инвентаря, разбор `api/openapi.yaml`. Приложение в рамках подготовки карты не запускалось; метрики тестов/покрытия взяты из [`docs/testing.md`](../testing.md) (baseline 21.12.2026) и отчёта [`T130-final-verification.md`](T130-final-verification.md), затем проверены `make check` на docs-only изменении. Всё, что не подтверждено кодом или этими проверками, помечено как наблюдение.

## Содержание

1. [Краткая сводка стека](#1-краткая-сводка-стека)
2. [Go-бэкенд](#2-go-бэкенд)
   - [2.1 Точка входа и жизненный цикл](#21-точка-входа-и-жизненный-цикл)
   - [2.2 Карта пакетов](#22-карта-пакетов)
   - [2.3 Граф зависимостей пакетов](#23-граф-зависимостей-пакетов)
   - [2.4 HTTP-слой: middleware, маршруты, статика](#24-http-слой-middleware-маршруты-статика)
   - [2.5 Ключевые потоки запросов](#25-ключевые-потоки-запросов)
   - [2.6 Каталог, импорт и экспорт](#26-каталог-импорт-и-экспорт)
   - [2.7 База данных](#27-база-данных)
   - [2.8 Внешние интеграции](#28-внешние-интеграции)
   - [2.9 Фоновые задачи и кэши](#29-фоновые-задачи-и-кэши)
   - [2.10 Конфигурация](#210-конфигурация)
3. [Веб-клиент `apps/web`](#3-веб-клиент-appsweb)
   - [3.1 Режим рендеринга и карта маршрутов](#31-режим-рендеринга-и-карта-маршрутов)
   - [3.2 Слои приложения и провайдеры](#32-слои-приложения-и-провайдеры)
   - [3.3 Слой данных и паттерны доступа к API](#33-слой-данных-и-паттерны-доступа-к-api)
   - [3.4 Темы и стили](#34-темы-и-стили)
   - [3.5 Dev-сервер, сборка и раздача](#35-dev-сервер-сборка-и-раздача)
4. [Документация `apps/docs`](#4-документация-appsdocs)
5. [Инвентарь и процесс разработки](#5-инвентарь-и-процесс-разработки)
6. [Сводка внешних интеграций](#6-сводка-внешних-интеграций)
7. [Открытые вопросы и наблюдения](#7-открытые-вопросы-и-наблюдения)
8. [Сопоставление «было / стало»](#8-сопоставление-было--стало)

---

## 1. Краткая сводка стека

| Слой | Технологии | Где зафиксировано |
| --- | --- | --- |
| Бэкенд | Go `1.25.0`, `github.com/go-chi/chi/v5`, `zerolog`, `go-chi/cors`, `httprate`, `pressly/goose/v3`, `modernc.org/sqlite` (чистый Go), `google/uuid`, `golang.org/x/crypto/bcrypt`, `golang.org/x/sync/singleflight`, `golang.org/x/time/rate`, `deepteams/webp` v1.2.9 (pure-Go WebP), `kin-openapi`, `oapi-codegen/runtime`, `yaml.v3`; CGO/libvips/bimg отсутствуют | [`go.mod`](../../go.mod), [`Dockerfile`](../../Dockerfile) |
| БД | SQLite (WAL, `foreign_keys=ON`, `busy_timeout=5000`, `_txlock=immediate`, пул 8 соединений), встроенные миграции goose через изолированный `goose.NewProvider`; PostgreSQL-пакетов и `pgx` в зависимостях нет | [`internal/db/sqlite/sqlite.go`](../../internal/db/sqlite/sqlite.go), [`db/migrations_sqlite`](../../db/migrations_sqlite) |
| API-контракт | `api/openapi.yaml` OpenAPI 3.1.0 (source of truth): 48 paths, 68 операций, 64 схемы, 16 общих параметров; Go-модели/встроенная спецификация через `oapi-codegen` v2.8.2, TS-типы через `openapi-typescript` | [`api/openapi.yaml`](../../api/openapi.yaml), [`api/oapi-codegen.yaml`](../../api/oapi-codegen.yaml), [`Makefile`](../../Makefile) |
| Фронтенд | React 19.2.6, React Router 7.15.0 (framework mode, SPA `ssr: false`), Vite 8, TanStack React Query 5, Tailwind CSS 4 + CSS-переменные, Recharts 3, d3-geo/topojson/world-atlas, radix tabs, lucide, downshift, semver, color.js; `openapi-fetch` + `openapi-typescript`; без vanilla-extract и без `@react-router/serve` | [`apps/web/package.json`](../../apps/web/package.json), [`apps/web/react-router.config.ts`](../../apps/web/react-router.config.ts), [`apps/web/vite.config.ts`](../../apps/web/vite.config.ts) |
| Тесты | Go `testing` + testify + `httptest` + in-memory SQLite; Vitest 5 + jsdom + Testing Library + MSW 3 + coverage v8 с порогами | [`docs/testing.md`](../testing.md), [`apps/web/vitest.config.ts`](../../apps/web/vitest.config.ts) |
| Документация | Astro + Starlight (`@koito/docs`) | [`apps/docs/package.json`](../../apps/docs/package.json) |
| Workspace | pnpm `11.21.0`, Node 24 (`.nvmrc`), два пакета `apps/*` | [`package.json`](../../package.json), [`pnpm-workspace.yaml`](../../pnpm-workspace.yaml), [`.nvmrc`](../../.nvmrc) |
| Линт/формат | `golangci-lint` v2.16.0, `lefthook` v2.3.3, `oapi-codegen` v2.8.2 (в `./bin`), `oxlint` + `oxfmt` для web | [`Makefile`](../../Makefile), [`.golangci.yml`](../../.golangci.yml), [`lefthook.yml`](../../lefthook.yml), [`apps/web/oxlint.config.ts`](../../apps/web/oxlint.config.ts) |

Один статически собираемый бинарник Go (`CGO_ENABLED=0`) раздаёт и API, и собранный React-клиент (относительно cwd). Отдельного фронтенд-сервера в проде нет; Docker-образ собирается без C-тулчейна и libvips.

---

## 2. Go-бэкенд

### 2.1 Точка входа и жизненный цикл

[`cmd/api/main.go`](../../cmd/api/main.go) — тонкая обёртка: `Version` задаётся через `-ldflags`; поддерживаются режимы `reset-password` (`engine.ResetPassword`) и обычный запуск (`engine.Run`). `readEnvOrFile` читает переменную окружения или файл из `<ENV>_FILE`.

Последовательность старта в [`engine/engine.go`](../../engine/engine.go):

1. `initLogger` — `cfg.Load(getenv, version)` читает и валидирует окружение, создаёт zerolog-логгер (`logger.New`), подключает `middleware.RequestIDHook` через `l.Hook(...)`, выбирает structured/console вывод; кладёт логгер в контекст.
2. Проверяет/создаёт `cfg.ConfigDir()` (по умолчанию `/etc/koito`), проверяет запись, создаёт `ConfigDir/import`.
3. `connectDB` — `sqlite.New(configDir)` с retry-циклом; миграции и миграция legacy API-ключей выполняются внутри `sqlite.New`.
4. Создаёт `mbz.NewMusicBrainzClient` (или `MbzErrorCaller` при `KOITO_DISABLE_MUSICBRAINZ`); при включённом Subsonic пингует `/rest/ping.view` через `internal/httpclient` (таймаут 10s, лимит 1 MiB); создаёт `images.New(...)` с флагами провайдеров.
5. Создаёт адаптеры `imagecache.NewWithUserAgent`, `memkv.NewStore(10m)` и собирает граф приложения `buildApplication(...)` из [`engine/app.go`](../../engine/app.go) (`application.App`: `Catalog`, `Stats`, `Analytics`, `Auth`, `Images`, `ImportExport`).
6. Если пользователей нет — создаёт дефолтного `admin` (`KOITO_DEFAULT_USERNAME`/`KOITO_DEFAULT_PASSWORD`) и API-ключ через `app.Auth.CreateAPIKey(..., "Default")`; сырой ключ не печатается.
7. Собирает chi-роутер: `WithRequestID`, `Logger`, `chimiddleware.Recoverer`, `RealIP`, затем `bindRoutes(mux, &ready, app)`.
8. Запускает HTTP-сервер и фоновые задачи: импорт из `ConfigDir/import` (`ImportExport.ImportDirectory`), `Images.PruneOrphanedImages`, `Images.MigrateImageCache`, `Catalog.BackfillTrackDurationsFromMusicBrainz`, `Catalog.BackfillArtistCountries` (если MusicBrainz включён), `Images.FetchMissingArtistImages`, `Images.FetchMissingAlbumImages`.
9. По `SIGINT`/`SIGTERM`: `cancelApp()`, graceful shutdown HTTP-сервера (10s), `mbzC.Shutdown()`, `imageProvider.Shutdown()`; `defer` закрывают `store` и `cache`.

Флаг готовности (`ready *atomic.Bool`) используется `GET /apis/web/v1/health`: пока не готов — `503` plain text `not ready`, затем `200` без тела.

Для тестов и встраивания есть [`engine/router.go`](../../engine/router.go): `NewRouter(RouterDeps)` собирает граф приложения и маршруты без запуска listener и фоновых задач; опциональный `Clock` позволяет подменять время.

### 2.2 Карта пакетов

Строки указаны по `wc -l` всех `.go` в каталоге, включая тесты (`263` файла, `57 747` строк, `126` `_test.go`).

| Пакет | Файлов / тестов | Строк | Роль и ключевые точки |
| --- | --- | --- | --- |
| [`cmd/api`](../../cmd/api/main.go) | 1 / 0 | 46 | Точка входа, `readEnvOrFile`, `reset-password` |
| [`engine`](../../engine/engine.go) | 22 / 17 | 5 413 | Composition root (`app.go`), жизненный цикл (`engine.go`), роутер/статика (`routes.go`), тестовый `NewRouter` (`router.go`), `ResetPassword`; интеграционные, контрактные, route/static/CORS/auth-тесты |
| [`engine/handlers`](../../engine/handlers/handlers.go) | 65 / 26 | 9 345 | Тонкие HTTP-хендлеры по доменам; обёртка `middleware.ErrorHandler`, `errors.go`, `handlers.go` (алиасы query), DTO-маппинг, LBZ relay/submit, image/export handlers; arch-тест запрещает импорт адаптеров/репозиториев |
| [`engine/middleware`](../../engine/middleware/authenticate.go) | 7 / 4 | 881 | `Authenticate` (4 режима), `ErrorHandler`, `WithRequestID`, `Logger` (request-scoped zerolog, recover), `RequestIDHook` |
| [`imagecache`](../../imagecache/imagecache.go) | 6 / 5 | 1 798 | Дисковый WebP-кэш (`ConfigDir/image_cache/<uuid[:2]>/<uuid>/<size>.webp`), загрузка по URL, ленивая генерация размеров, `singleflight` в поле `Cache`, атомарная запись, safe redirect |
| [`queue`](../../queue/queue.go) | 2 / 1 | 816 | Context-aware rate-limited очередь HTTP-запросов (`rate.Limiter`, ограничение конкурентности, graceful `Shutdown`) |
| [`internal/application`](../../internal/application/application.go) | 42 / 24 | 13 217 | Application-сервисы (`CatalogService`, `StatsService`, `AnalyticsService`, `AuthService`, `ImageService`, `ImportExportService`) и их сценарии; arch-тесты запрещают импорт адаптеров/transport/cfg/logger; `arch_production_test.go` проверяет отсутствие legacy-пакетов и глобалов |
| [`internal/application/ports`](../../internal/application/ports/repositories.go) | 8 / 2 | 588 | Узкие repository-порты, `Repositories`, `Querier`, `TxManager`, `UnitOfWork`, `Clock`, `Cache`, `ImageProvider`, `ImageCache`, `MusicBrainzCaller` |
| [`internal/api/openapi`](../../internal/api/openapi/openapi.gen.go) | 1 / 0 | 2 154 | Сгенерированные `oapi-codegen` модели и embedded-spec (не редактируются вручную) |
| [`internal/cfg`](../../internal/cfg/cfg.go) | 4 / 1 | 793 | Загрузка/валидация env один раз (`sync.Once` + RWMutex); геттеры/сеттеры для тестов |
| [`internal/db`](../../internal/db/db.go) | 7 / 1 | 911 | Интерфейсы хранилищ (`ArtistStore`, `AlbumStore`, `TrackStore`, `TrackRedirectStore`, `ListenStore`, `UserStore`, `ImageStore`, `ExportStore`, `DB`), sentinel-ошибки, `Opts`/`Timeframe`/`Period`/типы пагинации |
| [`internal/db/sqlite`](../../internal/db/sqlite/sqlite.go) | 38 / 21 | 11 320 | Единственная реализация `db.DB` + `ports.TxManager`/`UnitOfWork`; SQL по доменам, savepoints, миграции, load/query-count/arch-тесты |
| [`internal/httpclient`](../../internal/httpclient/httpclient.go) | 4 / 2 | 1 104 | Единый outbound HTTP-клиент: timeout, `User-Agent`, лимит тела ответа, `NewRequestWithContext`, retry-политика с пересозданием запроса |
| [`internal/imageproc`](../../internal/imageproc/processor.go) | 4 / 2 | 1 033 | Pure-Go `ImageProcessor` (`PureGo`): декод JPEG/PNG/GIF/WebP, center-crop/upscale, EXIF orientation, WebP-энкод (`deepteams/webp`), лимиты 20 MiB / 8192px / 25M пикселей |
| [`internal/images`](../../internal/images/imagesrc.go) | 6 / 1 | 2 802 | Провайдеры картинок Subsonic/Deezer/Last.fm/CoverArtArchive, `Provider`, валидация URL и redirect-политика, `MaxImageBytes = 20 MiB` |
| [`internal/lbz`](../../internal/lbz/types.go) | 2 / 1 | 89 | DTO ListenBrainz submission и `ListenType`; не импортирует `application` |
| [`internal/logger`](../../internal/logger/logger.go) | 3 / 2 | 146 | Конструктор zerolog-логгера и контекст (`Inject`/`NewContext`/`FromContext`) |
| [`internal/mbz`](../../internal/mbz/mbz.go) | 9 / 4 | 1 238 | Клиент MusicBrainz API, type aliases на DTO `ports`, нормализация стран/алиасов, mock/error caller |
| [`internal/memkv`](../../internal/memkv/memkv.go) | 3 / 2 | 470 | `InMemoryStore` с TTL и janitor; создаётся в composition root, идемпотентный `Close`; глобального store нет |
| [`internal/models`](../../internal/models/artist.go) | 9 / 1 | 238 | Доменные модели (`Artist`, `Album`, `Track`, `Listen`, `Alias`, `User`, `TrackRedirect`, `ImageList`, `SingleUserID`) |
| [`internal/transport/http/dto`](../../internal/transport/http/dto/catalog.go) | 12 / 6 | 1 417 | Транспортные DTO и мапперы domain/application → JSON-контракт; ошибки, пагинация, auth, catalog, listens, stats |
| [`internal/transport/http/httperr`](../../internal/transport/http/httperr/httperr.go) | 2 / 1 | 160 | Централизованные HTTP-ошибки, JSON-писатели, маппинг типизированных ошибок |
| [`internal/transport/http/query`](../../internal/transport/http/query/query.go) | 2 / 1 | 772 | Строгая валидация query/body-параметров (`limit` 1..500, `page` c alias `0→1`, `period`, timeframe, TZ, activity), 400 через `httperr` |
| [`internal/utils`](../../internal/utils/utils.go) | 2 / 1 | 974 | Парсинг/генерация строк, `DecodeBody`, `ParseIDParam`, flatten/date-хелперы; исторические `WriteError`/`WriteJSON` в проде не используются |
| [`db/migrations_sqlite`](../../db/migrations_sqlite) | 1 Go / 0 | 6 (+5 SQL) | Embed-миграции goose `001`–`005` |
| [`testing_init`](../../testing_init/testing_init.go) | 1 / 0 | 16 | Тестовый `init()`, переводящий cwd в корень репозитория |

### 2.3 Граф зависимостей пакетов

Точные рёбра получены через `go list -f '{{.ImportPath}}|{{join .Imports " "}}' ./...`; внешние модули и стандартная библиотека опущены.

```mermaid
flowchart TD
  cmd["cmd/api"] --> engine["engine"]

  engine --> handlers["engine/handlers"]
  engine --> middleware["engine/middleware"]
  engine --> application["internal/application"]
  engine --> ports["internal/application/ports"]
  engine --> cfg["internal/cfg"]
  engine --> db["internal/db"]
  engine --> sqlite["internal/db/sqlite"]
  engine --> imagecache["imagecache"]
  engine --> httpclient["internal/httpclient"]
  engine --> images["internal/images"]
  engine --> logger["internal/logger"]
  engine --> mbz["internal/mbz"]
  engine --> memkv["internal/memkv"]
  engine --> models["internal/models"]
  engine --> httperr["internal/transport/http/httperr"]
  engine --> utils["internal/utils"]

  handlers --> middleware
  handlers --> application
  handlers --> cfg
  handlers --> httpclient
  handlers --> lbz["internal/lbz"]
  handlers --> logger
  handlers --> models
  handlers --> dto["internal/transport/http/dto"]
  handlers --> httperr
  handlers --> query["internal/transport/http/query"]
  handlers --> utils

  middleware --> logger
  middleware --> models
  middleware --> httperr

  application --> ports
  application --> db
  application --> lbz
  application --> models
  application --> utils

  ports --> db
  ports --> models

  dto --> application
  dto --> db
  dto --> models

  httperr --> application
  httperr --> dto

  query --> cfg
  query --> db
  query --> logger
  query --> httperr

  sqlite --> migrations["db/migrations_sqlite"]
  sqlite --> ports
  sqlite --> db
  sqlite --> models
  sqlite --> utils

  imagecache --> httpclient
  imagecache --> imageproc["internal/imageproc"]
  imagecache --> images
  imagecache --> models

  images --> httpclient
  images --> logger
  images --> utils
  images --> queue["queue"]

  mbz --> ports
  mbz --> httpclient
  mbz --> logger
  mbz --> queue

  queue --> httpclient

  utils --> mbz
  utils --> models
```

Наблюдения по графу:

- Направление зависимостей выстроено как `transport → application → ports → db/models`: `engine/handlers` не импортирует `internal/db`, `imagecache`, `internal/images`, `internal/mbz`, `internal/memkv` и другие адаптеры (это фиксирует `engine/handlers/arch_test.go`).
- `internal/application` не импортирует `engine`, адаптеры, `cfg`, `logger` и `transport` (`internal/application/arch_test.go`); конфигурация попадает в сервисы только через `engine/app.go`.
- `internal/db/sqlite` не импортирует `internal/catalog` (пакет удалён) и использует только `ports`/`db`/`models`/`utils`; arch-тест также запрещает вызовы package-level goose API.
- `internal/catalog`, `internal/importer`, `internal/export`, `internal/summary` удалены; их сценарии перенесены в `internal/application` (`catalog_*`, `analytics_*`, `importexport*`).
- Остаются две «широкие» связи: `internal/utils → internal/mbz` (хелпер `FlattenMbzArtistCreditNames`) и `engine/handlers → internal/cfg`/`internal/lbz` (плюс package-level `sfGroup` и `lbzRelaySem` в LBZ-хендлере для singleflight/семафора relay). Это зафиксировано в разделе 7 как остаточные наблюдения, а не скрытые циклы.

### 2.4 HTTP-слой: middleware, маршруты, статика

#### Middleware

- Глобально в [`engine/routes.go`](../../engine/routes.go): `chimiddleware.GetHead`, `WithRequestID` (8 символов base62, заголовок `X-Request-ID`, ID в контексте и в логгере через `RequestIDHook`), `Logger` (request-scoped zerolog с `request_id`, query-параметры кроме ключей с `password`, recover с JSON-ошибкой 500, access-лог), `chimiddleware.Recoverer`, `RealIP`.
- CORS для `/apis/web/v1` включается только при непустом `KOITO_CORS_ALLOWED_ORIGINS`: методы `GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS`, заголовки `Authorization, Content-Type, Accept, X-Request-ID`, exposed `Content-Disposition, X-Request-ID`, `AllowCredentials=true` для явных origin и `false` при `*`.
- CORS для `/apis/listenbrainz/1`: `AllowedOrigins: ["*"]`, методы `GET, POST, HEAD, OPTIONS`, заголовки `Content-Type, Authorization`.
- Аутентификация [`engine/middleware/authenticate.go`](../../engine/middleware/authenticate.go) работает через `Authenticator` (`AuthService`):
  - `AuthModeSessionCookie` — cookie `koito_session` (UUID), валидация через `AuthService.AuthenticateSession`/`ValidateSession`; `RefreshSession` продлевает только persistent-сессии, ошибка продления не блокирует запрос;
  - `AuthModeAPIKey` — `Authorization: Token <key>` (без Bearer), ключ хешируется SHA-256 перед поиском в БД;
  - `AuthModeSessionOrAPIKey` — сессия, при неудаче API-ключ;
  - `AuthModeLoginGate` — если `KOITO_LOGIN_GATE` выключен, пропускает без пользователя; если включён — сессия или API-ключ. `loginGate` передаётся как функция и проверяется на каждый запрос.
  - Пользователь кладётся в контекст (`GetUserFromContext`). Ошибки auth -> `401 {"error":"unauthorized"}`.
- Хендлеры возвращают `error` и обёрнуты в `middleware.ErrorHandler`: [`internal/transport/http/httperr`](../../internal/transport/http/httperr/httperr.go) пишет `application/json` `{"error":"..."}` (кроме `503` health plain text и дефолтной SVG картинки), типизированные `ErrNotFound`/`ErrConflict`/`ErrInvalidInput` маппятся в 404/409/400, неизвестные — в generic 500.

#### Маршруты

Полный список объявлен в [`engine/routes.go`](../../engine/routes.go). Сводка по группам (всего **68** API-операций, 48 paths в OpenAPI):

| Группа | Авторизация | Кол-во | Маршруты / особенности |
| --- | --- | --- | --- |
| Картинки | нет | 1 | `GET /image/{image_id}/{filename}`, `RequestSize(5 MiB)`; валидация UUID/имени размера, кэш WebP 30 дней, fallback SVG `no-store`, JSON-ошибки 404/500 |
| Публичные web API | нет | 4 | `GET /apis/web/v1/config`, `POST /apis/web/v1/logout` (публичный, с проверкой `Origin`/`Referer`), `POST /apis/web/v1/login` (rate limit 10/мин, если не `KOITO_DISABLE_RATE_LIMIT`; 429 через `httperr`), `GET /apis/web/v1/health` |
| Чтение `/apis/web/v1` | `LoginGate` | 24 | `GET` artist/{id} (+aliases, interest), album/{id} (+artists, aliases, interest), track/{id} (+artists, aliases, interest), `/top/{tracks,albums,artists}`, `/artist-countries`, `/artist-countries/{country}/artists`, `/listens`, `/redirects`, `/listen-activity`, `/first-activity`, `/now-playing`, `/stats`, `/search`, `/summary` |
| Мутации `/apis/web/v1` | `SessionOrAPIKey` | 37 | `DELETE`/`POST`/`PATCH` для artist/album/track (алиасы, merge, image, primary-алиасы, привязки артистов), `POST /listens`, `PATCH`/`DELETE /redirects/{id}`, `DELETE /listens/{id}`, `DELETE /listens` (deprecated: по track_id + timestamp), CRUD `/user/apikeys`, `GET`/`PATCH /user`, `GET /export`, `DELETE /data` |
| ListenBrainz | `APIKey` | 2 | `POST /apis/listenbrainz/1/submit-listens`, `GET /apis/listenbrainz/1/validate-token` |
| Статика React | нет | 2 | `GET /*` из `apps/web/build/client` (SPA-fallback на `index.html`, precompressed `.gz` при `Accept-Encoding: gzip`, cache-заголовки) и `GET /public/*` из `apps/web/public` |

Детали маршрутов и контракта:

- `GET /export` отдаёт потоковый JSON (`KoitoExport` версии `"1"`), заголовки `Content-Type`/`Content-Disposition` выставляются `lazyExportWriter` только при первой записи, чтобы ошибка подготовки дала чистый JSON 500.
- `POST /apis/web/v1/listens` — ручное добавление по `track_id`, `unix`, `client` (по умолчанию `Koito Web UI`), проверяет будущий timestamp, отвечает `201`; сохраняет через `CatalogService.SaveListen` и инвалидирует кэш статистики.
- `POST /apis/listenbrainz/1/submit-listens`: лимит тела/декодирование/аутентификация/валидация `payload` 1..1000 и имена артиста/трека до любых побочных эффектов; `single`/`playing_now`/`import`; коалесценция через `singleflight`, relay в отдельной горутине с семафором `maxConcurrentLbzRelays=4` только после успешной обработки; ошибки submit — фиксированное тело `{"status": "internal server error"}`.
- Query-парсеры вынесены в [`internal/transport/http/query`](../../internal/transport/http/query/query.go): `limit` 1..500 (default 100, иначе 400), `page` c переходным alias `0→1`, `period` по whitelist, timeframe `year/month/week/from/to`, TZ с приоритетом `KOITO_FORCE_TZ` → query `tz` → cookie `tz` → локальная зона; `ListenActivityOpts` валидирует `range/step/month/year/ids`, возвращает 400 на невалидных значениях.
- `internal/transport/http/dto` владеет JSON-контрактом; хендлеры не отдают `internal/models`/`db`-структуры напрямую (контрактные тесты `engine/openapi_contract*_test.go` валидируют ответы по OpenAPI через `kin-openapi`).

#### Статика

Константы `webDir=apps/web`, `webBuildDir=apps/web/build/client`, `webPublicDir=apps/web/public` ([`engine/routes.go`](../../engine/routes.go)). Пути разрешаются от `os.Getwd()`; `registerStaticRoutes` получает `workDir`. Файлы открываются через `os.OpenRoot` (защита от symlink-выхода), `safeRelPath` отклоняет `\`, NUL, `..` и encoded traversal; SPA-fallback только на `index.html` с `no-cache, no-store, must-revalidate`. Для build-ассетов (js/css/font/картинки) — `public, max-age=31536000, immutable`, для прочих — `no-cache`; при наличии `<file>.gz` добавляется `Vary: Accept-Encoding` и отдаётся gzip с `Content-Type` исходного файла. Public: изображения/иконки/svg/шрифты — `public, max-age=3600`, прочее — `no-cache`.

### 2.5 Ключевые потоки запросов

#### Поток 1: сабмит прослушивания (веб-API и ListenBrainz)

```mermaid
sequenceDiagram
  actor U as Клиент
  participant MW as Auth middleware
  participant H as Handler
  participant C as CatalogService.SubmitListen
  participant UoW as sqlite UnitOfWork (tx)
  participant DB as SQLite (Repository)
  participant MBZ as MusicBrainz (port)
  participant IMG as ImageProvider (port)
  participant KV as memkv (Cache port)

  U->>MW: POST /apis/web/v1/listens<br/>или POST /apis/listenbrainz/1/submit-listens
  MW->>MW: сессия / API key / LoginGate
  MW-->>H: user в контексте
  Note над LBZ: decode + auth + validate до<br/>singleflight/SubmitListen; relay после успеха
  H->>C: SubmitListen(opts)
  C->>UoW: WithinTx(SQLite BEGIN IMMEDIATE)
  UoW->>DB: FindTrackRedirect(artist/title/album)
  alt redirect найден
    C->>DB: GetTrack(target), при необходимости UpdateTrack(duration)
  else нет redirect
    C->>MBZ: GetArtist / SearchArtists / GetReleaseGroup / GetTrack
    C->>IMG: GetArtistImage / GetAlbumImage (если нет картинки)
    C->>DB: AssociateArtists (MBID/имя/алиас)
    C->>DB: AssociateAlbum (release-group/release MBID/title)
    C->>DB: AssociateTrack (MBID/title/duration)
    C->>MBZ: GetTrack (если длительность неизвестна)
    C->>DB: UpdateTrack(duration)
  end
  C->>KV: Set(now-playing trackID, TTL=duration)
  C->>DB: SaveListen(track, user, time, client)
  C->>KV: DeletePrefix("stats_") (в SaveListen/мутациях)
  UoW-->>C: Commit
  H-->>U: 201 / 200 {"status":"ok"}
```

Источник: [`internal/application/catalog_submit.go`](../../internal/application/catalog_submit.go), [`internal/application/catalog.go`](../../internal/application/catalog.go), [`internal/application/catalog_mutations.go`](../../internal/application/catalog_mutations.go), [`internal/application/catalog_artists.go`](../../internal/application/catalog_artists.go), [`internal/application/catalog_album.go`](../../internal/application/catalog_album.go), [`internal/application/catalog_track.go`](../../internal/application/catalog_track.go), [`engine/handlers/lbz_submit_listen.go`](../../engine/handlers/lbz_submit_listen.go), [`engine/handlers/post_listens.go`](../../engine/handlers/post_listens.go).

- `SubmitListen` выполняется в одной транзакции `UnitOfWork`/`TxManager`; вложенные транзакционные вызовы используют SQLite savepoints (`sqlite.beginTx`).
- `SubmitListen` применяет активные редиректы до создания сущностей; матчинг артистов — по MBID/алиасам/именам, альбомов — по release-group/release MBID или названию, треков — по MBID/названию.
- Now-playing хранится в `memkv` под ключом `models.SingleUserID` (`"1"`); `AnalyticsService.NowPlaying` читает тот же ключ. Koito явно single-user (`models.SingleUserID = 1`), `user_id` остаётся для владения ключами/сессиями, удаления прослушиваний и экспорта.
- После мутаций `CatalogService` вызывает `invalidateStats` (`DeletePrefix("stats_")`), включая merge/delete/aliases/redirects/import-сценарии.

#### Поток 2: выдача и замена изображения

```mermaid
sequenceDiagram
  actor B as Браузер
  participant IH as ImageHandler
  participant IS as ImageService
  participant IC as imagecache.Cache
  participant DB as Repository
  participant P as ImageProvider (Subsonic/Deezer/Last.fm/CAA)

  B->>IH: GET /image/{image_id}/{filename}
  IH->>IS: GetImage(uuid, filename)
  IS->>IS: ParseImageSize(filename) → иначе 404
  IS->>IC: GetImage(uuid, filename)
  alt размер есть в кэше
    IC-->>IS: файл WebP
  else есть source.webp
    IC->>IC: PureGo.Process(source → size), singleflight resizeGroup, atomic save
  else нет source
    IS->>DB: GetImageSource(uuid) (ErrNotFound → 404)
    IS->>IS: downloadGroup.Do(uuid)
    IS->>IC: DownloadImage(uuid, url)
    IC->>IC: ValidateImageURL (HEAD, image/*, ≤20 MiB)<br/>GET с timeout 30s и safe redirect
    IC->>IC: PureGo.Process(source, q100) → атомарно source.webp
    alt download/process ошибка
      IS-->>IH: DefaultSVG(size)
      IH-->>B: 200 image/svg+xml, Cache-Control no-store
    else успех
      IC-->>IS: GetImage → WebP
    end
  end
  IH-->>B: 200 image/webp, Cache-Control public max-age=2592000<br/>(ServeFile: Range/If-Modified-Since)
```

Источник: [`engine/handlers/image_handler.go`](../../engine/handlers/image_handler.go), [`engine/handlers/replace_image.go`](../../engine/handlers/replace_image.go), [`internal/application/image.go`](../../internal/application/image.go), [`imagecache/imagecache.go`](../../imagecache/imagecache.go), [`internal/imageproc/processor.go`](../../internal/imageproc/processor.go), [`internal/images/imagesrc.go`](../../internal/images/imagesrc.go).

- Размеры: `64x64`, `128x128`, `300x300`, `640x640`, `1000x1000`, `source` (максимум 1200px, quality 100; остальные center-crop/upscale, quality 85); формат/URL/MIME остались WebP (`/image/{uuid}/{size}.webp`), `source.webp` от старых libvips-инсталляций читается `golang.org/x/image/webp` (миграция кэша не требуется).
- Ленивая генерация размера и повторное скачивание дедуплицируются долгоживущими `singleflight.Group` (`Cache.resizeGroup` и `ImageService.downloadGroup`); запись файла идёт во временный файл + `os.Rename`.
- Замена картинки (`PATCH /artist/{id}/image`, `PATCH /album/{id}/image`) поддерживает поле `image_url` или multipart-файл `image`: `ImageService.replaceImage` валидирует URL/тип файла, сохраняет source в кэш, обновляет запись и удаляет старую картинку. Провайдеры по умолчанию: артист — Subsonic → Deezer → Last.fm; альбом — Subsonic → CoverArtArchive → Last.fm → Deezer.
- HTTP-лимит размера запроса на `/image/...` — 5 MiB; на входящие multipart-загрузки лимит тела на уровне роутера отдельно не задавался (в `imageproc` действует лимит декодирования 20 MiB).

#### Поток 3: статистика с кэшем

```mermaid
flowchart LR
  R["GET /apis/web/v1/stats"] --> SH["StatsHandler"]
  SH --> Q["query.TimeframeFromRequest"]
  Q --> SS["StatsService.GetStats"]
  SS --> K{"memkv: stats_&lt;query&gt;_&lt;tz&gt;"}
  K -- есть --> OUT["JSON через dto.MapStatsResponse"]
  K -- нет --> SF["singleflight (StatsService.sf)"]
  SF --> REPO["ports.StatsRepository"]
  REPO --> SS
  SS --> SET["memkv.Set(key, resp, 30m)"]
  SET --> OUT
  M["Мутации CatalogService<br/>(SaveListen, delete/merge/aliases/redirects/import)"] --> INV["invalidateStats()<br/>DeletePrefix('stats_')"]
```

Источник: [`engine/handlers/stats.go`](../../engine/handlers/stats.go), [`internal/application/stats.go`](../../internal/application/stats.go), [`internal/application/catalog.go`](../../internal/application/catalog.go), [`internal/application/catalog_mutations.go`](../../internal/application/catalog_mutations.go). Кэш статистики создаётся в `engine.Run` и внедряется как порт `ports.Cache`; имена ключей и инвалидация централизованы в `StatsService`/`invalidateStatsCache`. TTL — 30 минут; `DeletePrefix("stats_")` вызывается методами `CatalogService` после мутаций.

### 2.6 Каталог, импорт и экспорт

- **Каталог** — [`internal/application`](../../internal/application): `catalog.go` (вариации/обновления, `SaveListen`), `catalog_submit.go` (`SubmitListen`, `ParseArtists`, now-playing), `catalog_artists.go`, `catalog_album.go`, `catalog_track.go`, `catalog_mutations.go` (merge/delete/aliases/redirects/purge), `catalog_backfill.go` (страны/длительности), `image.go` (замена/выдача/бэкфилл/миграция кэша/prune). Внешние вызовы идут только через порты `ports.*`.
- **Редиректы** — таблица `track_redirects` в [`internal/db/sqlite/redirects.go`](../../internal/db/sqlite/redirects.go), API-хендлеры [`engine/handlers/redirects.go`](../../engine/handlers/redirects.go); `CatalogService` применяет их в `SubmitListen` до создания сущностей.
- **Импортёры** — `ImportExportService` в [`importexport_import.go`](../../internal/application/importexport_import.go): `ImportDirectory` сканирует `ConfigDir/import` и выбирает импортёр по имени файла: `Streaming_History_Audio` → Spotify, `maloja` → Maloja, `recenttracks` → Last.fm, `listenbrainz` → ListenBrainz zip (`listens/*.jsonl`), `koito` → Koito JSON. Ограничения времени — `KOITO_IMPORT_BEFORE_UNIX`/`KOITO_IMPORT_AFTER_UNIX`, троттлинг — `KOITO_THROTTLE_IMPORTS_MS`, скачивание картинок — `KOITO_FETCH_IMAGES_DURING_IMPORT`; фоновые импорты пишут с `models.SingleUserID`; после успеха файл переносится в `ConfigDir/import_complete` (`finishImport`). Spotify/Maloja/Last.fm/ListenBrainz используют `CatalogService.SubmitListen`; Koito-импорт разбирает `KoitoExport` и пишет через репозиторий/UnitOfWork.
- **Экспорт** — `ImportExportService.ExportData` в [`importexport.go`](../../internal/application/importexport.go): формат `KoitoExport` (`version: "1"`, `exported_at`, `user` — username, `listens[]` с вложенными track/album/artists и алиасами), постраничная выгрузка (страница 1000) с ручной потоковой записью JSON; первая страница запрашивается до открытия ответа.

### 2.7 База данных

- Интерфейсы — [`internal/db/db.go`](../../internal/db/db.go) (`ArtistStore`, `AlbumStore`, `TrackStore`, `TrackRedirectStore`, `ListenStore`, `UserStore`, `ImageStore`, `ExportStore`, композит `DB`) и узкие порты [`internal/application/ports/repositories.go`](../../internal/application/ports/repositories.go). `ports.Repositories` группирует узкие порты, `TxManager`/`UnitOfWork` дают транзакционную границу.
- Реализация — только [`internal/db/sqlite`](../../internal/db/sqlite/sqlite.go): DSN `path.Join(configDir, "koito.db") + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)&_txlock=immediate"`; production-пул `MaxOpenConns(8)`/`MaxIdleConns(8)`; `NewInMemory` — уникальная named in-memory БД с `MaxOpenConns(1)` для тестов. Решение и замеры — [`sqlite-pool-decision.md`](sqlite-pool-decision.md).
- Миграции: `goose.NewProvider(goose.DialectSQLite3, db, migrations_sqlite.Files, goose.WithDisableGlobalRegistry(true))` — без package-level goose-состояния; после миграций `hashLegacyAPIKeys` переводит старые plaintext API-ключи в SHA-256 hex. Вложенные транзакции реализованы savepoints (`beginTx`/`WithinTx`), репозитории получают активный `Querier` из контекста (`conn(ctx)`).
- Схема (миграции [`db/migrations_sqlite`](../../db/migrations_sqlite)):

| Миграция | Содержимое |
| --- | --- |
| `001_initial_schema.sql` | Таблицы `artists`, `artist_aliases`, `releases`, `artist_releases`, `release_aliases`, `tracks`, `artist_tracks`, `track_aliases`, `users`, `api_keys`, `sessions`, `listens`; представления `artists_with_name`, `releases_with_title`, `tracks_with_title`; триггер `trg_delete_orphan_releases`; индексы |
| `002_unique_mbid.sql` | Уникальные индексы `idx_artists_musicbrainz_id`, `idx_releases_musicbrainz_id`, `idx_tracks_musicbrainz_id` (без пересборки таблиц) |
| `003_listen_ids.sql` | Пересборка `listens`: `id INTEGER PRIMARY KEY AUTOINCREMENT`, сохранено `UNIQUE(track_id, listened_at)`, индексы; `id` намеренно не входит в формат экспорта |
| `004_track_redirects.sql` | Таблица `track_redirects`, уникальность `(source_artist, source_title, source_album)`, индексы lookup/target |
| `005_artist_country.sql` | Колонки `artists.country`, `artists.country_source` |

- Ошибки типизированы: `db.ErrNotFound`, `db.ErrInvalidInput`, `db.ErrConflict` (уникальные ограничения маппятся через `wrapWriteError`); `requireRowAffected`/`requireRow` дают `ErrNotFound`; `rows.Err()`/закрытие rows проверяются helper'ом `closeRows`.
- Single-user решение (`D01`): `models.SingleUserID = 1`, `listens.user_id`/`sessions`/`api_keys` сохраняются для владения и удаления, но каталог/лента/статистика читаются installation-wide; `user_id=1` больше не зашит россыпью магических чисел, а выражен константой в `models`.

Модели — [`internal/models`](../../internal/models/artist.go) (`Artist`, `Album`, `Track`, `Listen`, `Alias`, `User`, `TrackRedirect`, `ImageList`, `SingleUserID`). В `internal/db` также определены типы пагинации/ранжирования/top и `Timeframe`/`Period` (тест [`internal/db/period_test.go`](../../internal/db/period_test.go)).

### 2.8 Внешние интеграции

| Интеграция | Где | Базовый URL / эндпоинты | Особенности |
| --- | --- | --- | --- |
| MusicBrainz | [`internal/mbz`](../../internal/mbz/mbz.go) | `https://musicbrainz.org` (переопределяется `KOITO_MUSICBRAINZ_URL`), `/ws/2/artist`, `/ws/2/recording`, `/ws/2/release-group`, `/ws/2/release` | `User-Agent: Koito <version> (contact@koito.io)`; rate limit через `queue` (`KOITO_MUSICBRAINZ_RATE_LIMIT`); `httpclient` timeout 10s, лимит ответа 4 MiB; интерфейс `MusicBrainzCaller` в `ports`; при `KOITO_DISABLE_MUSICBRAINZ` — `MbzErrorCaller` |
| CoverArtArchive | [`internal/images/imagesrc.go`](../../internal/images/imagesrc.go) | `https://coverartarchive.org/release/<id>/front`, `/release-group/<id>/front` | `HEAD`-проверка через `httpclient`, лимит ответа 1 MiB, safe redirect, флаг `KOITO_DISABLE_COVER_ART_ARCHIVE` |
| Deezer | [`internal/images/deezer.go`](../../internal/images/deezer.go) | `https://api.deezer.com` | `queue` 5 rps / burst 5, `httpclient`, флаг `KOITO_DISABLE_DEEZER` |
| Last.fm | [`internal/images/lastfm.go`](../../internal/images/lastfm.go) | `http://ws.audioscrobbler.com/2.0/` | `queue` 5 rps / burst 5, требуется `KOITO_LASTFM_API_KEY` |
| Subsonic | [`internal/images/subsonic.go`](../../internal/images/subsonic.go) | `KOITO_SUBSONIC_URL` + `/rest/...` | `queue` 5 rps / burst 5, параметры `KOITO_SUBSONIC_PARAMS`; на старте пингуется `/rest/ping.view` |
| ListenBrainz relay | [`engine/handlers/lbz_submit_listen.go`](../../engine/handlers/lbz_submit_listen.go) | `KOITO_LBZ_RELAY_URL + /submit-listens` | включается `KOITO_ENABLE_LBZ_RELAY`, токен `KOITO_LBZ_RELAY_TOKEN`; `httpclient` timeout 30s, retry policy с `Retry-After`, до 3 минут, семафор 4 relay-горутины; запускается только после успешной валидации/обработки |
| GitHub Releases (фронтенд) | [`apps/web/app/shared/providers/updateCheck.ts`](../../apps/web/app/shared/providers/updateCheck.ts) | `https://api.github.com/repos/wvovaw/Koito/releases/latest` | сравнение текущей версии с последней через `semver`; запрос через `fetchExternalJson` с нормализацией `ApiError` |
| Google Fonts (фронтенд) | [`apps/web/app/root.tsx`](../../apps/web/app/root.tsx) | внешняя таблица стилей Jost + League Spartan | один источник шрифтов в `links`; Inter удалён |

### 2.9 Фоновые задачи и кэши

- **`memkv.InMemoryStore`** ([`internal/memkv/memkv.go`](../../internal/memkv/memkv.go)) — внедряемый in-memory стор с TTL по умолчанию 10 минут и janitor раз в минуту; создаётся в `engine.Run`, закрывается идемпотентно (`sync.Once` + ожидание janitor). Используется:
  - now-playing: ключ `models.SingleUserID` (`"1"`), значение = `trackID` (`int32`), TTL = длительность трека (или default, если длительность 0); чтение через `AnalyticsService.NowPlaying`;
  - кэш `StatsService`: префикс `stats_`, TTL 30 минут, инвалидируется `DeletePrefix("stats_")`; дедупликация промахов через долгоживущий `singleflight` в `StatsService`.
- **Rate limiting и конкурентность внешних вызовов** — [`queue.RequestQueue`](../../queue/queue.go): буфер 100 задач, `rate.Limiter`, ограничение конкурентности (по умолчанию `DefaultConcurrency = 8`), `Enqueue(ctx, job)` context-aware, `Shutdown` идемпотентен, дренажит очередь, ждёт in-flight задачи и возвращает `ErrQueueClosed` после закрытия. Клиенты MBZ/изображений передают свой `http.Client` из `httpclient`.
- **HTTP-клиент** — [`internal/httpclient`](../../internal/httpclient/httpclient.go): таймаут по умолчанию 10s, `User-Agent`, лимит тела ответа (1 MiB по умолчанию) через `limitedReadCloser`, `NewRequest`/`Get`/`Head`/`ReadBody`/`ReadLimited`, `DoWithRetry` с пересозданием запроса и закрытием промежуточных тел.
- **Фоновые задачи старта** (горутины в [`engine/engine.go`](../../engine/engine.go)): импорт файлов, очистка осиротевших картинок, миграция старого кэша картинок, бэкфилл длительностей треков, бэкфилл стран артистов (при включённом MBZ), догрузка недостающих картинок артистов и альбомов. `ImportDirectory` защищён recover внутри сервиса; фоновые ошибки логируются.
- **Graceful shutdown**: отмена `appCtx` (передаётся в backfill `appCtx`), `httpServer.Shutdown(10s)`, `mbzC.Shutdown()` (очередь MBZ), `imageProvider.Shutdown()` (очереди провайдеров), `cache.Close()`/`store.Close()` через defer.

### 2.10 Конфигурация

Все переменные перечислены в [`internal/cfg/cfg.go`](../../internal/cfg/cfg.go) (константы `*_ENV`/`*_TZ`, валидация в `loadConfig`; `_FILE`-суффикс обрабатывается в `cmd/api/main.go` для любого env):

- сервер/пути: `KOITO_BIND_ADDR`, `KOITO_LISTEN_PORT` (default `4110`), `KOITO_CONFIG_DIR` (default `/etc/koito`), `KOITO_CORS_ALLOWED_ORIGINS`; `KOITO_BASE_URL` и `KOITO_ALLOWED_HOSTS` в коде больше не используются;
- БД: `KOITO_DATABASE_URL` (должен быть пуст — SQLite-only);
- логи: `KOITO_LOG_LEVEL`, `KOITO_ENABLE_STRUCTURED_LOGGING`;
- пользователь/аутентификация: `KOITO_DEFAULT_USERNAME` (default `admin`), `KOITO_DEFAULT_PASSWORD` (default `changeme`), `KOITO_DEFAULT_THEME`, `KOITO_LOGIN_GATE`, `KOITO_COOKIE_SECURE` (`auto`/`true`/`false`, unknown → `auto`), `KOITO_DISABLE_RATE_LIMIT`;
- картинки: `KOITO_DISABLE_DEEZER`, `KOITO_DISABLE_COVER_ART_ARCHIVE`, `KOITO_SUBSONIC_URL`, `KOITO_SUBSONIC_PARAMS`, `KOITO_LASTFM_API_KEY`, `KOITO_FETCH_IMAGES_DURING_IMPORT`;
- MusicBrainz: `KOITO_DISABLE_MUSICBRAINZ`, `KOITO_MUSICBRAINZ_URL`, `KOITO_MUSICBRAINZ_RATE_LIMIT`;
- ListenBrainz relay: `KOITO_ENABLE_LBZ_RELAY`, `KOITO_LBZ_RELAY_URL`, `KOITO_LBZ_RELAY_TOKEN`;
- импорт: `KOITO_SKIP_IMPORT`, `KOITO_THROTTLE_IMPORTS_MS`, `KOITO_IMPORT_BEFORE_UNIX`, `KOITO_IMPORT_AFTER_UNIX`, `KOITO_ARTIST_SEPARATORS_REGEX`;
- часовой пояс: `KOITO_FORCE_TZ`.

`cfg` остаётся процессно-глобальным (`sync.Once` + `RWMutex`, сеттеры для тестов), но адаптеры (`sqlite`, `mbz`, `images`, `imagecache`, `logger`) больше не читают его напрямую — значения передаются в конструкторы из composition root (`engine/app.go`/`engine/engine.go`); arch-тест проверяет отсутствие импорта `cfg` в этих пакетах. `engine/handlers` и `internal/transport/http/query` по-прежнему читают `cfg` для HTTP-настроек (login gate, CORS, relay, TZ, User-Agent).

---

## 3. Веб-клиент `apps/web`

### 3.1 Режим рендеринга и карта маршрутов

- [`apps/web/react-router.config.ts`](../../apps/web/react-router.config.ts): `ssr: false` — SPA-режим. `entry.server.tsx` удалён; `apps/web/app/entry.client.tsx` монтирует `<HydratedRouter />` в `StrictMode` + `startTransition`. Сборка даёт только `build/client` (каталога `build/server` нет).
- Маршруты в [`apps/web/app/routes.ts`](../../apps/web/app/routes.ts) — тонкие route-модули, компоновка фич из `features/*`:

| Путь | Компонент | Назначение |
| --- | --- | --- |
| `/` | [`routes/Home.tsx`](../../apps/web/app/routes/Home.tsx) | Главная: статистика, активность, топы, последние прослушивания |
| `/artist/:id` | [`routes/MediaItems/Artist.tsx`](../../apps/web/app/routes/MediaItems/Artist.tsx) | Страница артиста; `clientLoader` → `appQueryClient.ensureQueryData(artistQueryOptions)` |
| `/album/:id` | [`routes/MediaItems/Album.tsx`](../../apps/web/app/routes/MediaItems/Album.tsx) | Страница альбома; `clientLoader` → `ensureQueryData(albumQueryOptions)` |
| `/track/:id` | [`routes/MediaItems/Track.tsx`](../../apps/web/app/routes/MediaItems/Track.tsx) | Страница трека; `clientLoader` → `ensureQueryData(trackQueryOptions)` |
| `/chart/top/albums` | [`routes/Charts/AlbumChart.tsx`](../../apps/web/app/routes/Charts/AlbumChart.tsx) | Чарт альбомов (`TopChart kind="albums"`) |
| `/chart/top/artists` | [`routes/Charts/ArtistChart.tsx`](../../apps/web/app/routes/Charts/ArtistChart.tsx) | Чарт артистов |
| `/chart/top/tracks` | [`routes/Charts/TrackChart.tsx`](../../apps/web/app/routes/Charts/TrackChart.tsx) | Чарт треков |
| `/listens` | [`routes/Charts/Listens.tsx`](../../apps/web/app/routes/Charts/Listens.tsx) | Таблица прослушиваний с фильтрами |
| `/rewind` | [`routes/RewindPage.tsx`](../../apps/web/app/routes/RewindPage.tsx) | Сводка за год/месяц (React Query → `/summary`) |
| `/world-map` | [`routes/WorldMapPage.tsx`](../../apps/web/app/routes/WorldMapPage.tsx) | Карта стран артистов |
| `/redirects` | [`routes/RedirectsPage.tsx`](../../apps/web/app/routes/RedirectsPage.tsx) | Управление редиректами треков |
| `/theme-helper` | [`routes/ThemeHelper.tsx`](../../apps/web/app/routes/ThemeHelper.tsx) | Dev-only песочница темы: маршрут добавляется только при `import.meta.env.DEV` |

- Все route-модули экспортируют `meta` (`Route.MetaFunction`/`MetaFunction`) через `pageMeta`; JSX `<title>/<meta>` из страниц убраны.
- `clientLoader` остались только у медиа-маршрутов (`/artist/:id`, `/album/:id`, `/track/:id`); они используют общий `appQueryClient.ensureQueryData` и фичевые `queryOptions`, ошибка грузцента возвращает `null`, компонент показывает состояние ошибки.

```mermaid
flowchart LR
  R["root.tsx: Layout + App"] --> P["AppProviders<br/>QueryClientProvider → ToastProvider → AppProvider"]
  P --> T["ThemeProvider"]
  T --> S["Sidebar + Outlet + Footer"]
  S --> HOME["/ → Home"]
  S --> CH["/chart/top/* → TopChart → ChartLayout (React Query)"]
  S --> MI["/artist/:id · /album/:id · /track/:id<br/>clientLoader → features/media"]
  S --> LIST["/listens → ListensPage"]
  S --> RW["/rewind → RewindPage"]
  S --> WM["/world-map → WorldMapPage"]
  S --> RD["/redirects → RedirectsPage"]
  S -. dev only .-> TH["/theme-helper → ThemeHelper"]
  S -.-> MODALS["Lazy: SearchModal, SettingsModal<br/>(Account, ApiKeys, Export, Theme, About)"]
```

### 3.2 Слои приложения и провайдеры

Структура `routes → features → shared` (границы импортов проверяются правилами `no-restricted-imports` в [`apps/web/oxlint.config.ts`](../../apps/web/oxlint.config.ts)):

- `app/routes/*` — только композиция: параметры URL, выбор feature-компонента, `meta`, `clientLoader` для медиа.
- `app/features/{auth,charts,listens,media,redirects,rewind,search,settings,theme,world-map}` — предметные области с `api/`, `components/`, `model/` и публичным `index.ts`; `media` включает album/artist/track страницы, `MediaLayout`, модалки редактирования/слияния/замены картинки/удаления/добавления прослушивания, `LazyInterestGraph`; `auth` — логин/аккаунт/API-ключи и валидаторы форм; `charts` — `TopChart`, `ChartLayout`, `TopItemsCard`, `TopTracks`, `TopItemList`; `listens` — `ActivityGrid`, `ListensPage`, `ListensTable`, `LastPlayed`, `TrackMergeModal`; `search`, `redirects`, `rewind`, `world-map`, `settings`, `theme`.
- `app/shared/{api,hooks,lib,providers,styles,ui}`:
  - `api/` — сгенерированная схема `generated/schema.d.ts`, `client.ts` (openapi-fetch + ошибки), `operations.ts` (общие мутации/алиасы/картинки);
  - `hooks/` — `useAverageGradient`, `useWindowWidth`;
  - `lib/` — `meta`, `periods`, `tz`, `color`, `countryName`, `worldMap`, `utils`, `logger`;
  - `providers/` — `AppProviders`, `AppProvider`, `queryClient`, `session`, `ToastProvider`, `updateCheck`;
  - `styles/` — `themes.ts`, `themes.css`, `vars.ts`;
  - `ui/` — примитивы `Modal`, `Button`, `AsyncButton`, `ConfirmButton`, `Pagination`, `Card`, `CardHeader`, `Skeleton`, `Combobox`, `Image`, `MediaItem`, `LazyBoundary`, `SubHeader`, `ArtistLinks` и тесты.
- Остаточный `app/components/` содержит кросс-фичевые/общие компоненты, ещё не перенесённые в `shared`/`features`: `ErrorBoundary`, `Footer`, `Sidebar`/`SidebarItem`/`SidebarSearch`/`SidebarSettings`, `PeriodControls`, `PeriodSelector`, `Popup`, `AllTimeStats`, `modals/AddListenModal`, `icons/MbzIcon` (плюс их тесты). Это не нарушает границы импортов, но сохраняет промежуточное состояние структуры.

[`apps/web/app/root.tsx`](../../apps/web/app/root.tsx):

- `Layout`: `<html>/<head>` с одним `links` на Google Fonts (Jost + League Spartan), inline-скриптом восстановления `bgcolor` из localStorage, favicon/manifest, `Meta`/`Links`, `Scripts`/`ScrollRestoration`; `meta` использует `pageMeta` и ошибки маршрута.
- `App`: `AppProviders queryClient={appQueryClient}` → `ThemeProvider` → `Sidebar` + `Outlet` + `Footer`.
- `HydrateFallback` возвращает `null`; `ErrorBoundary` вынесен в `components/ErrorBoundary.tsx`, оборачивает себя в собственные `AppProviders`/`ThemeProvider` (свежий `QueryClient`), показывает `/yuu.jpg`, Sidebar/Footer и поддерживает Settings → API Keys.

Провайдеры:

- [`shared/providers/AppProviders.tsx`](../../apps/web/app/shared/providers/AppProviders.tsx): порядок `QueryClientProvider → ToastProvider → AppProvider`; опциональный `queryClient` для тестов, иначе создаёт новый `createQueryClient()`.
- [`shared/providers/AppProvider.tsx`](../../apps/web/app/shared/providers/AppProvider.tsx): контекст `user`, `defaultTheme`, `currentVersion`, `updateAvailable`, `firstActivity`, `setUsername`; данные через React Query: `user` (`/user`), `config` (`/config`, `retry:false` + error UI с кнопкой Retry), `firstActivity` (`/first-activity`, ошибки не блокируют), `updateCheck` (`JSON` GitHub release). Подписка на `subscribeApiErrors`: `401` очищает сессию/кэш (`clearSessionCache`) и показывает toast, `403` — toast; рендер детей блокируется до загрузки config/user.
- [`shared/providers/queryClient.ts`](../../apps/web/app/shared/providers/queryClient.ts): `createQueryClient` (`staleTime: 30_000`, retry один раз, кроме `ApiError` 4xx/abort) и module singleton `appQueryClient`.
- [`shared/providers/session.ts`](../../apps/web/app/shared/providers/session.ts): `getSessionUser`, `clearSessionCache`, `refreshSession` (сохраняет `config`/`user`, сбрасывает остальные запросы).
- [`shared/providers/ToastProvider.tsx`](../../apps/web/app/shared/providers/ToastProvider.tsx): toast-стек с `aria-live`, auto-dismiss 5s, доступной кнопкой закрытия.
- [`features/theme/providers/ThemeProvider.tsx`](../../apps/web/app/features/theme/providers/ThemeProvider.tsx): `data-theme` на `documentElement`, `localStorage` ключи `theme`/`custom-theme`/`bgcolor`, кастомная тема применяется CSS-переменными через `applyCustomThemeVars`/`clearCustomThemeVars`.

### 3.3 Слой данных и паттерны доступа к API

- **Контракт и генерация**: [`api/openapi.yaml`](../../api/openapi.yaml) — source of truth; `make api.gen.ts` генерирует [`apps/web/app/shared/api/generated/schema.d.ts`](../../apps/web/app/shared/api/generated/schema.d.ts) (`openapi-typescript`), `make api.gen.go` — Go-модели/embedded-spec. `make api.check.ts`/`api.check.go` проверяют drift и входят в `make check`/CI.
- **Единый клиент**: [`apps/web/app/shared/api/client.ts`](../../apps/web/app/shared/api/client.ts) — `createClient` на `openapi-fetch` с `baseUrl` (`VITE_API_BASE_URL` → `window.location.origin` → `http://localhost:3000`), сериализацией `FormData`/`URLSearchParams`/`Blob`/строки (иначе JSON), обёрткой сетевых/abort ошибок в `ApiError`, guard'ом non-JSON 2xx, `unwrap()` (возвращает данные, бросает `ApiError` на non-2xx, `undefined` для 204), `subscribeApiErrors` для 401/403, `fetchExternalJson` для внешних запросов (GitHub release), доменными type-alias'ами из `components["schemas"]`/`parameters`. Экспортируется singleton `apiClient`.
- **Общие операции**: [`shared/api/operations.ts`](../../apps/web/app/shared/api/operations.ts) — типизированные generic-мутации (`replaceImage`, `mergeAlbums/Artists/Tracks`, `deleteListen`, `submitListen`, `deleteCatalogItem`, `updateMusicBrainzId`, alias CRUD), используемые фичами.
- **Фичевые данные**: каждая `features/*/api/` содержит `keys.ts` (query keys) и `queries.ts`/`mutations.ts` на `queryOptions`/`useQuery`/`useMutation` + `apiClient` и `unwrap`. Примеры: `media/api/queries.ts` (`artistQueryOptions`, `albumQueryOptions`, `trackQueryOptions`, `artistAlbumsQueryOptions`, interest), `charts/api/queries.ts` (`fetchTopAlbums/Artists/Tracks`, `topCardQueryOptions`, `chartPageQueryOptions`), `listens/api` (`lastListensQueryOptions`, `nowPlayingQueryOptions`, `listenActivityQueryOptions`, `useDeleteListen`), `rewind/api`, `world-map/api` (`refetchInterval` 15s при `country_backfill_active`, `signal`), `search/api`, `redirects/api`, `auth/api`, `settings` (`ExportModal`), `operations` для alias/edit.
- **Паттерны**:

| Паттерн | Где | Примеры |
| --- | --- | --- |
| `clientLoader` + `queryClient.ensureQueryData` | `routes/MediaItems/{Artist,Album,Track}.tsx` | `/artist/:id`, `/album/:id`, `/track/:id`: prefetch в route-loader, затем `useQuery` с `initialData` |
| `useQuery(queryOptions(...))` | `ChartLayout`, `RewindPage`, `WorldMapPage`, `Home`-карточки, `ArtistPage`/`AlbumPage`/`TrackPage`, `SearchModal`, `ApiKeysModal` | `/top/*`, `/listens`, `/summary`, `/artist-countries`, `/stats`, `/listen-activity`, `/now-playing`, `/artist/{id}`, interest и т. д. |
| `useMutation` + инвалидация | `features/*/api/mutations.ts`, `shared/api/operations` + `ImageDropHandler` | login/logout/update user/API keys, delete listen, redirects toggle/delete, media edit/merge/delete/image, add listen, alias CRUD; алерты ошибок через `useToast`/локальный error state |
| URL как состояние | `ChartLayout`, `RewindPage`, `WorldMapPage`, `PeriodControls` | `page`, `period`, `year`, `month`, `country`, `q`; `parseChartQuery`/`normalizePage`, `parseParams`, `periods.ts` — чистые функции |
| Lazy-loaded тяжёлые части | `LazyInterestGraph`, `LazyWorldMap`, `MediaActions` → `MediaModals`, `ListensPage`/`LastPlayed` → `TrackMergeModal`, `SidebarSearch` → `SearchModal`, `SidebarSettings` → `SettingsModal` | `React.lazy` + `Suspense`/`LazyBoundary` с fallback и error-boundary |

Проверено по коду: в production `apps/web/app` нет прямого `fetch(` вне `shared/api/client.ts` (только `globalThis.fetch` внутри клиента), нет `window.location.reload()`, `console.*` только в `shared/lib/logger.ts`. `@tanstack/react-query` — единственный слой серверных данных; локальный `useState` остался для UI-состояния/форм (формы — локальное состояние + типизированные валидаторы в `features/auth/model/forms.ts`, `D04`).

### 3.4 Темы и стили

- Единственный слой стилей — Tailwind CSS 4 ([`apps/web/app/app.css`](../../apps/web/app/app.css): `@import "tailwindcss"`, `@theme`/`@theme inline reference`, CSS-переменные `--color-*`, `--font-sans` Jost, `--font-display` League Spartan) + [`apps/web/app/shared/styles/themes.css`](../../apps/web/app/shared/styles/themes.css) с 12 темами через `[data-theme="..."]` (`yuu`, `varia`, `midnight`, `catppuccin`, `autumn`, `black`, `wine`, `pearl`, `rosebud`, `urim`, `match`, `lemon`).
- Данные тем для UI/кастомной темы — [`shared/styles/themes.ts`](../../apps/web/app/shared/styles/themes.ts), соответствие ключей и CSS-переменных — `shared/styles/vars.ts`; `features/theme/model/theme.ts` валидирует/сериализует custom theme, применяет/снимает CSS-переменные.
- Legacy `app/themes.css`, vanilla-extract (`styles/themes.css.ts`/`vars.css.ts`, плагин/зависимость) и `THEME_KEYS` удалены; `ThemeProvider` выставляет `data-theme`, сохраняет `theme`/`custom-theme`/`bgcolor` и поддерживает custom-тему; inline-скрипт в `root.tsx` восстанавливает только `bgcolor` до гидрации.
- Шрифты: один `<link>` Google Fonts Jost + League Spartan в `root.tsx`, Inter больше не подключается.

### 3.5 Dev-сервер, сборка и раздача

- Vite dev ([`apps/web/vite.config.ts`](../../apps/web/vite.config.ts)): плагины `tailwindcss`, `reactRouter`; прокси `/apis` и `/image` → `http://localhost:4110` (`changeOrigin: true`); `resolve.tsconfigPaths: true`; alias `react-dom/server → react-dom/server.node` только при `BUILD_TARGET=docker`.
- Скрипты `@koito/web` ([`apps/web/package.json`](../../apps/web/package.json)): `api:gen` (`openapi-typescript`), `build` (`react-router build`), `dev`, `typecheck` (`react-router typegen && tsc`), `lint` (`oxlint`), `fmt`/`fmt:check`, `test` (`vitest run`), `test:watch`, `test:coverage` (`vitest run --coverage`). Скрипта `start` и зависимости `@react-router/serve` нет; в `package.json` остаются `@react-router/node` и `isbot`, импортов из `app/`/конфигов нет.
- Vitest ([`apps/web/vitest.config.ts`](../../apps/web/vitest.config.ts)): отдельный конфиг без `reactRouter()`, `resolve.tsconfigPaths`, `environment: "jsdom"` (URL `http://localhost:3000`), `test/setup.ts`, `include` `app/**` + `test/**`, `restoreMocks/clearMocks`, coverage v8 (`text`/`html`/`json-summary`, `reportOnFailure`), `include: app/**/*.{ts,tsx}`, исключения (`entry.client.tsx`, `routes.ts`, `app/data/**`, `shared/styles/**`, `components/icons/**`, `*.d.ts`, тесты) и ratchet-пороги `statements 95 / branches 88 / functions 94 / lines 96`. MSW-инфраструктура — `test/mocks/{server,handlers,fixtures}`, `test/render.tsx`, `test/setup.ts`.
- `make web.build` собирает SPA и gzip'ует `.js/.css/.html/.svg` в `.gz`; прод-раздача — Go-сервером из `apps/web/build/client` (см. 2.4).
- Корневой [`Dockerfile`](../../Dockerfile): multi-stage `node:${NODE_VERSION}` (pnpm/corepack, `pnpm install --frozen-lockfile --filter @koito/web...`, сборка и gzip) → `golang:${GO_VERSION}` (`CGO_ENABLED=0`, `go build -ldflags "-X main.Version=..."`) → `debian:bookworm-slim` (только бинарник + `apps/web/build` + `apps/web/public`, `EXPOSE 4110`). Устаревший `apps/web/Dockerfile`/`.dockerignore` удалены; `.dockerignore` в корне исключает локальные артефакты/`.env`/`test_config_dir`/coverage/build.

---

## 4. Документация `apps/docs`

Astro/Starlight-пакет `@koito/docs` ([`apps/docs/package.json`](../../apps/docs/package.json), [`astro.config.mjs`](../../apps/docs/astro.config.mjs), контент в `apps/docs/src/content/docs`):

- `index.mdx`;
- `guides/{installation, importing, editing, scrobbler}.md`;
- `quickstart/navidrome.md`;
- `reference/configuration.md` — обновлён под фактический набор env (включая `KOITO_COOKIE_SECURE`, CORS-методы/заголовки, отсутствие `KOITO_SQLITE_ENABLED`/`KOITO_ALLOWED_HOSTS`/libvips).

Деплой — отдельный workflow [`.github/workflows/astro.yml`](../../.github/workflows/astro.yml) (теги `v*`, изменения `apps/docs/**`/workspace-манифестов/workflow, ручной запуск) на GitHub Pages: pnpm/Node из `.nvmrc`, `pnpm install --frozen-lockfile`, сборка `@koito/docs`, загрузка `apps/docs/dist`, `actions/deploy-pages`. В `Makefile` — `make docs.dev`.

---

## 5. Инвентарь и процесс разработки

### 5.1 Размер кодовой базы

| Область | Файлов | Строк |
| --- | --- | --- |
| Go (все `.go`, включая `126` `_test.go`) | 263 | 57 747 |
| Web TS/TSX/CSS (`apps/web/app`, включая тесты и `generated/schema.d.ts`) | — | 25 881 |
| Go-тестовые файлы | 126 | — |
| Фронтенд-тесты (`*.test.*` в `apps/web/app` и `apps/web/test`) | 101 | 499 тестов (Vitest baseline) |

Крупнейшие Go-файлы: `internal/api/openapi/openapi.gen.go` (2 154, сгенерирован), `internal/images/imagesrc_test.go` (1 611), `internal/application/catalog_service_test.go` (1 336), `internal/application/image_service_test.go` (1 212), `internal/db/sqlite/catalog_test.go` (1 177), `internal/application/catalog_submit_listen_test.go` (1 089), `internal/application/analytics_service_test.go` (992), `internal/application/importexport_import_test.go` (919), `internal/db/sqlite/user_test.go` (774), `engine/handlers/read_handlers_test.go` (736). Крупнейшие web-файлы: `shared/api/generated/schema.d.ts` (5 989, сгенерирован), `shared/api/client.test.ts` (396), `features/listens/components/ActivityGrid.tsx` (367), `app.css` (327), `shared/api/client.ts` (319).

Go-тесты по пакетам: `engine` (17), `engine/handlers` (26), `engine/middleware` (4), `imagecache` (5), `internal/application` (24), `internal/application/ports` (2), `internal/cfg` (1), `internal/db` (1), `internal/db/sqlite` (21), `internal/httpclient` (2), `internal/imageproc` (2), `internal/images` (1), `internal/lbz` (1), `internal/logger` (2), `internal/mbz` (4), `internal/memkv` (2), `internal/models` (1), `internal/transport/http/dto` (6), `internal/transport/http/httperr` (1), `internal/transport/http/query` (1), `internal/utils` (1), `queue` (1). Среди них: arch-тесты границ/глобалов, контрактные тесты OpenAPI через `kin-openapi`, интеграционные HTTP-сценарии через `NewRouter`/SQLite/imagecache, `-race`/`-shuffle=on`, fuzz/benchmark-тесты imagecache/imageproc/query/utils.

### 5.2 Makefile

[`Makefile`](../../Makefile) (`make help` — источник актуального списка):

- установка: `make doctor` (`scripts/doctor.sh`, без проверок libvips/pkg-config/cgo headers), `make setup` (= `deps tools hooks.install`), `make go.deps`, `make web.deps` (pnpm install всего workspace), `make tools` (ставит `golangci-lint` v2.16.0, `lefthook` v2.3.3, `oapi-codegen` v2.8.2 в `./bin`; `oapi-codegen` собирается с `GOTOOLCHAIN=go1.25.0` из `go.mod` для стабильного `api.check.go`), `make hooks.install`;
- проверки (read-only): `make check` = `go.check` (`go.vet`, `go.lint`, `go.test`, `-timeout 60s`; `CGO_ENABLED=0` задаётся в CI/Docker/`go.build`) + `web.check` (`web.typecheck`, `web.lint`, `web.test.coverage`) + `fmt.check` (`go.fmt.check`, `web.fmt.check`) + `api.check` (`api.check.go`, `api.check.ts`);
- фиксы: `make fix`, `go.lint.fix`, `go.fmt.fix`, `web.lint.fix`, `web.fmt.fix`;
- разработка/сборка: `go.dev` (`go run cmd/api/main.go`), `go.build` (`CGO_ENABLED=0 go build -ldflags='-s -w' -o koito ./cmd/api/main.go`), `web.dev`, `web.build` (сборка + gzip), `build`, `docs.dev`, `clean`;
- API: `api.gen.ts`, `api.gen.go`, `api.check.go`, `api.check.ts`, `api.check`;
- переменные: `GO_PKG` (по умолчанию `./...`), `GO_RUN` (фильтр `-run`), `GO_TEST_FLAGS`, `WEB_BUILD`, `DOCS_DIST`.

### 5.3 CI/CD

| Workflow | Триггеры | Содержимое |
| --- | --- | --- |
| [`ci.yml`](../../.github/workflows/ci.yml) | push в `main`, pull_request, workflow_call | **Go** (`CGO_ENABLED=0`): setup-go по `go.mod`, `make tools`, `make api.check.go`, `go build -v ./...`, `make go.vet`, `make go.lint`, `make go.fmt.check`, `make go.test GO_TEST_FLAGS="-timeout 120s -coverprofile=coverage.out -covermode=count"`, артефакт `go-coverage`. **Web**: pnpm, Node из `.nvmrc`, `make web.deps`, `make api.check.ts`, `make web.typecheck`, `make web.lint`, `make web.fmt.check`, `make web.test.coverage` (пороги блокируют PR), артефакт `web-coverage` (`if: always()`), `make web.build`. |
| [`docker.yml`](../../.github/workflows/docker.yml) | теги `v*` | Вызывает `ci.yml`; buildx собирает и пушит `ghcr.io/<owner>/koito` с тегами `v<version>`, `v<major>.<minor>`, `v<major>`, `sha-<short>`, `latest`; платформы `linux/amd64`, `linux/arm64`; версии Node/Go из `.nvmrc`/`go.mod`; контекст — корневой `Dockerfile` (без libvips). |
| [`astro.yml`](../../.github/workflows/astro.yml) | push с тегами `v*` и изменениями `apps/docs/**`/workspace/workflow, ручной запуск | Сборка `@koito/docs` в pnpm workspace и деплой на GitHub Pages. |

### 5.4 Линтеры, форматтеры, хуки

- [`.golangci.yml`](../../.golangci.yml): `standard` + `bodyclose`, `copyloopvar`, `errorlint`, `misspell`, `nilerr`, `unconvert`, `whitespace`; форматтеры `gofmt`, `goimports`; тестовые исключения для `bodyclose`/`errcheck`. В CI/локально `golangci-lint` v2.16.0; в T130 — 0 issues.
- [`apps/web/oxlint.config.ts`](../../apps/web/oxlint.config.ts): плагины `react`, `typescript`, `unicorn`, `oxc`; `correctness`/`suspicious`/`perf` — `error`; tech-debt правила React переведены в `error` (`exhaustive-effect-dependencies`, `exhaustive-deps`, `set-state-in-effect`, `purity`, `no-array-index-key`, `jsx-no-constructed-context-values`, `memo-dependencies`, `refs`, `typescript/no-explicit-any`, `no-console`); `no-restricted-imports` для `shared`/`features`/`routes` (границы `routes → features → shared`, только публичные `index.ts`); исключения только для `shared/lib/logger.ts` и generated/build. `oxlint` — 0 warnings.
- TypeScript: `strict: true`, `noUnusedLocals`, `noUnusedParameters`, `verbatimModuleSyntax`, route typegen перед `tsc`.
- [`lefthook.yml`](../../lefthook.yml): pre-commit — go lint/fmt, web lint/fmt; pre-push — `go vet`, `web.typecheck`.
- `.env` в корне подключается Makefile (`include .env`) и в `.gitignore`/`.dockerignore`; `.env.example` содержит `KOITO_LOG_LEVEL`, `KOITO_CONFIG_DIR`, `TZ`.

---

## 6. Сводка внешних интеграций

| Направление | Кто вызывает | Протокол/URL | Состояние |
| --- | --- | --- | --- |
| MusicBrainz | бэкенд (`internal/mbz`, application через `ports.MusicBrainzCaller`) | HTTP JSON, `https://musicbrainz.org/ws/2/...` | Опционально отключается env; `httpclient` timeout 10s/limit 4 MiB, rate-limit очередь |
| CoverArtArchive | бэкенд (`internal/images`, `ImageService`) | `HEAD`/`GET` `https://coverartarchive.org/.../front` | Опционально отключается env; safe redirect, лимит 1 MiB на HEAD-ответ |
| Deezer | бэкенд (`internal/images`, `ImageService`) | `GET https://api.deezer.com/...` | Опционально отключается env; queue 5/5 |
| Last.fm | бэкенд (`internal/images`, `ImageService`) | `GET http://ws.audioscrobbler.com/2.0/` | Требует API-ключ; queue 5/5 |
| Subsonic | бэкенд (`internal/images`, `ImageService`) | `GET <KOITO_SUBSONIC_URL>/rest/...` | Включается заданием URL+params; ping на старте; queue 5/5 |
| ListenBrainz relay | бэкенд (`engine/handlers/lbz_submit_listen`) | `POST <KOITO_LBZ_RELAY_URL>/submit-listens` | Опционально (env); лимит 4 горутин, retry до 3 минут |
| GitHub API | фронтенд (`shared/providers/updateCheck`) | `https://api.github.com/repos/wvovaw/Koito/releases/latest` | Проверка обновлений при загрузке через `fetchExternalJson` |
| Google Fonts | фронтенд (`root.tsx` links) | Jost + League Spartan | Загружаются браузером; один `<link>` |

---

## 7. Открытые вопросы и наблюдения

Только зафиксированные факты по текущему коду; предложений по рефакторингу здесь нет.

1. **Остаточное глобальное состояние.** `cfg` остаётся процессно-глобальным (`sync.Once` + `RWMutex`, `cfg.Load`), `zerolog.TimeFieldFormat` меняется в `logger.New`, в `engine/handlers/lbz_submit_listen.go` остаются package-level `sfGroup` (`singleflight.Group`) и `lbzRelaySem` (семафор relay). `memkv`, `images`, `logger` и goose-глобалы вынесены/изолированы; arch-тесты это фиксируют.
2. **`internal/utils → internal/mbz`.** Утилитарный пакет всё ещё импортирует `internal/mbz` ради `FlattenMbzArtistCreditNames`; при этом `mbz` зависит от `ports`, `httpclient`, `logger`, `queue`.
3. **`engine/handlers/health.go`.** `HealthHandler` не подключён к роутеру: `/health` реализован замыканием в `engine/routes.go`; `HealthHandler` используется только тестом `TestHealthHandler`.
4. **Валидация и лимиты multipart.** `ImageHandler` ограничивает тело запроса 5 MiB; для входящих multipart-загрузок `PATCH .../image` отдельного `RequestSize` middleware нет, ограничение декодирования — 20 MiB в `imageproc`. В OpenAPI это отражено без обещания лимита тела.
5. **Single-user модель.** Koito осознанно single-user (`D01`, `models.SingleUserID=1`): сессии/API-ключи/удаление/экспорт привязаны к `user_id`, но каталог/лента/статистика — installation-wide; `now-playing` — один общий слот.
6. **Фронтенд: остаточный `app/components/`.** Часть общих компонентов (`Sidebar`, `Footer`, `ErrorBoundary`, `PeriodControls`, `PeriodSelector`, `Popup`, `AllTimeStats`, `AddListenModal`, `MbzIcon`) пока живёт вне `shared`/`features`; границы импортов при этом уже включены в `oxlint`.
7. **Фронтенд: неиспользуемые зависимости.** В `apps/web/package.json` остаются `@react-router/node` и `isbot`, хотя `entry.server.tsx` удалён, сборка SPA (`build/server` отсутствует), импортов этих пакетов в `app/`/конфигах нет.
8. **Фронтенд: остаточные формы/UX.** Формы используют локальное состояние и локальные валидаторы (`D04`), без `react-hook-form`/`zod`; `ImageDropHandler`/`ReplaceImageModal` для трека адресуют `album_id` (отдельного track-image endpoint нет — это согласовано с API).
9. **Покрытие `engine.Run`.** Автотестов на полный `engine.Run`/startup и фоновые задачи по-прежнему нет (в T130 указано покрытие `engine` ~50.9%); есть ручной SIGTERM smoke и тесты `NewRouter`. Остаточный риск — регрессия жизненного цикла без автотеста.
10. **`internal/api/openapi/openapi.gen.go` и `schema.d.ts` — сгенерированные файлы.** Их нельзя править вручную; `make api.gen.go` требует `oapi-codegen` v2.8.2, собранный тулчейном из `go.mod` (иначе diff в `api.check.go` из-за сжатия embedded-spec). После изменения `api/openapi.yaml` нужно запускать `make api.gen.go api.gen.ts` и коммитить оба файла.
11. **Тестовая среда.** В jsdom не проверяется реальная отправка multipart `File` через сеть (проверяются `File`/`FormData` в компонентах/операциях и multipart на backend); `cfg.Load` — процессно-глобальный, поэтому cfg-зависимые тесты не используют `t.Parallel()`.
12. **Остаточные legacy-хелперы.** В `internal/utils` остаются `WriteError`/`WriteJSON` (в production-коде заменены на `internal/transport/http/httperr`); `internal/catalog`, `internal/importer`, `internal/export`, `internal/summary`, `apps/web/api`, `apps/web/app/entry.server.tsx`, `apps/web/app/themes.css`, `apps/web/Dockerfile` удалены.

---

## 8. Сопоставление «было / стало»

| Зона | Было (`01-architecture-map-before.md`) | Стало (`07-architecture-map-after.md`) |
| --- | --- | --- |
| **Backend: слои** | Бизнес-логика и IO в `engine/handlers`; `internal/catalog` как доменное ядро; `internal/importer` и `internal/export` отдельными пакетами; handlers импортируют `db`, `sqlite`, `memkv`, `imagecache`, `images`, `mbz`, `summary`, `export` | `transport → application → ports → db/models`: `internal/application` владеет шестью сервисами (`Catalog`, `Stats`, `Analytics`, `Auth`, `Images`, `ImportExport`); `internal/application/ports` — узкие репозитории/`Clock`/`Cache`/`ImageProvider`/`ImageCache`/`MusicBrainzCaller`/`TxManager`/`UnitOfWork`; `engine/handlers` тонкие, с DTO-мапперами, ошибками через `ErrorHandler`/`httperr` и query-валидацией в `internal/transport/http`; arch-тесты запрещают импорт адаптеров/репозиториев handler'ами и transport/адаптеров application |
| **Backend: границы и legacy** | `internal/db/sqlite → internal/catalog`; `internal/importer → engine/handlers`; `internal/utils → internal/mbz`; `internal/summary/image.go` WIP | `sqlite` не импортирует `catalog` (пакет удалён); `importer`/`export`/`summary`/`catalog` удалены; LBZ DTO вынесены в `internal/lbz`; `utils → mbz` и чтение `cfg` в handlers/query остаются (см. раздел 7); есть arch-тесты на отсутствие legacy-пакетов, goose-глобалов, глобалов images/memkv/backfill |
| **Backend: DI и глобалы** | Глобальные `cfg`/`logger`/`images.imgsrc`/`memkv`/`goose`/`sfGroup`/`artistCountryBackfillActive`; `sync.Once` в адаптерах | Composition root в `engine/engine.go`/`engine/app.go` строит `application.App`, адаптеры получают конфиг/логгер/клиенты через конструкторы; `memkv.NewStore`, `images.New`, `imagecache.NewWithUserAgent`, `imagecache`/`images`/`mbz` не читают `cfg`; `Application` не зависит от `logger`; `NewRouter` для тестового/встраиваемого графа. Остаются `cfg` как процессный конфиг и LBZ package-level `sfGroup`/`lbzRelaySem` |
| **Backend: данные и транзакции** | `MaxOpenConns` не ограничен в prod (в тестах 1); `UpdateTrack` вызывает пул внутри tx, `GetUserUploadedImageIDs` не закрывает rows; `Save*` коммитит до алиасов; нет типизированных ошибок; `user_id=1` магически | SQLite WAL + `_txlock=immediate` + `MaxOpenConns(8)`; `UnitOfWork`/`TxManager` с savepoints; `ports.Repositories`; атомарные `Save*` с алиасами и составные мутации; `ErrNotFound`/`ErrConflict`/`ErrInvalidInput`; `RowsAffected`/`requireRow`/`closeRows`/`rows.Err`; `goose.NewProvider` без глобалов; миграция legacy API-ключей в SHA-256; `models.SingleUserID=1` и явная single-user документация |
| **Backend: безопасность/auth** | IDOR удаления API-ключей; ключи plaintext; cookie `Secure:false`/без `SameSite`; logout без CSRF; LBZ relay до валидации/auth; утечка `err.Error()` | `DeleteApiKey(ctx, userID, id)` + 404; API-ключи хранятся SHA-256, сырой ключ показывается один раз; `KOITO_COOKIE_SECURE=auto|true|false`, `SameSite=Lax`, `HttpOnly`, политика 24ч/30д (продление только persistent), `POST /logout` проверяет Origin/Referer; LBZ валидирует/decode/auth до любых эффектов, relay после успеха с лимитом 4 и retry-политикой; ошибки generic через `httperr`; rate limit `/login` 10/мин |
| **Backend: изображения** | `bimg`/libvips (CGO) в `imagecache`; локальный `singleflight`; гонки/частичные файлы; нет лимитов скачивания; небезопасные redirects | `internal/imageproc` pure-Go (`stdlib` + `x/image` + `deepteams/webp` v1.2.9, D07) без CGO/libvips; `CGO_ENABLED=0`; лимиты 20 MiB/8192px/25M пикселей, timeout 30s, `ValidateURL`/`SafeRedirect`, лимит 1 MiB на провайдеров; `Cache.resizeGroup` и `ImageService.downloadGroup`; атомарная запись temp+rename; формат WebP и URL `/image/{uuid}/{size}.webp` сохранены, legacy `source.webp` читается; `HEAD`/Range/304 через `ServeFile`, JSON-ошибки 404/500, fallback SVG `no-store` |
| **API-контракт** | Ручные Go-модели с JSON-тегами отдавались наружу; `WriteError` — `text/plain` с JSON-строкой; статусы/null размыты; OpenAPI отсутствовал; TS-типы и `api.ts` расходились с Go | `api/openapi.yaml` OpenAPI 3.1.0 — source of truth: 48 paths, 68 операций (5 public, 24 login-gate, 37 session/API-key, 2 LBZ), 64 схемы, 16 параметров; `oapi-codegen` v2.8.2 → `internal/api/openapi/openapi.gen.go` (models + embedded-spec); `openapi-typescript` → `schema.d.ts`; `kin-openapi` контрактные тесты + тест покрытия маршрутов; `make api.check.go/.ts` в `make check`/CI; DTO-слой `internal/transport/http/dto`; единый JSON `{"error":...}`/статусы 201/204; `KOITO_COOKIE_SECURE` и безопасный logout отражены в spec |
| **Frontend: структура** | Маршруты + `app/components` (73 `.tsx`) и `api/api.ts` (484 строки) без фич и shared-слоя; vanilla-extract + legacy `themes.css`; 92 `.tsx` | `routes → features (10 областей: auth, charts, listens, media, redirects, rewind, search, settings, theme, world-map) → shared (api, hooks, lib, providers, styles, ui)`; route-модули только композиция + `meta`; `clientLoader` только у медиа через `ensureQueryData`; остаточный `app/components` перечислен в разделе 7; правила границ импортов в `oxlint` |
| **Frontend: данные** | 28 `fetch` в `api.ts` + 21 прямой `fetch` вне; `clientLoader` с сырым fetch; `useEffect`-загрузки; `window.location.reload()` в 6 местах; ручные типы/`handleJson` | Один сгенерированный клиент `shared/api/client.ts` на `openapi-fetch` (`createClient`, `ApiError`, `unwrap`, 401/403-подписка, `fetchExternalJson`, обработка 204/non-JSON), общие операции `operations.ts`; данные только через React Query `queryOptions`/`useQuery`/`useMutation` + инвалидацию; фичевые `api/`; `clientLoader` только prefetch медиа; `reloadPage`/reload удалены, `fetch(` в production только в `client.ts`; `console` только через `logger.ts` |
| **Frontend: стили/темы** | Tailwind v4 + legacy `app/themes.css` + vanilla-extract `themes.css.ts`/`vars.css.ts` + дубли шрифтов Inter/Jost/League Spartan; `THEME_KEYS` мёртв | Tailwind v4 + CSS-переменные в `shared/styles/themes.css` (12 тем) и данные в `themes.ts`/`vars.ts`; vanilla-extract и legacy `themes.css` удалены; Jost + League Spartan одним `<link>` в `root.tsx`; custom-тема через `ThemeProvider`/`features/theme/model`; inline-скрипт только для `bgcolor` |
| **Frontend: производительность/типы** | Тяжёлые виджеты и модалки в основном бандле; `any`/`Function`/`as any`; `oxlint` 54 warning; `noUnused*` выключены; JSX `<title>/<meta>` в страницах; `entry.server.tsx`/`start`/`@react-router/serve`/старый `apps/web/Dockerfile` | Lazy-load `LazyInterestGraph`, `LazyWorldMap`, `MediaModals`, `TrackMergeModal`, `SearchModal`, `SettingsModal` с `LazyBoundary`; strict TS + `noUnusedLocals`/`noUnusedParameters`; `oxlint` 0 warnings (tech-debt правила `error`, границы импортов, `no-explicit-any`/`no-console`); `meta` во всех маршрутах; SPA-only (`entry.server.tsx` удалён, `@react-router/serve`/`start` и `apps/web/Dockerfile` удалены); prefetch в Sidebar (`onIntent`), React Query `refetchInterval` world-map |
| **Тесты** | Go: 22 тестовых файла, пакеты с 0% покрытия; Web: 0 тестов/скриптов; coverage-порогов нет; CI без web-тестов | Go: 126 тестовых файлов (unit с fake-портами, sqlite/integration, arch, OpenAPI contract, race/shuffle, fuzz/benchmark); Web: Vitest 5 + jsdom + RTL + MSW, **101 файл / 499 тестов**, coverage-пороги ratchet **95/88/94/96** (факт 95.17/88.16/94.12/96.12); `make web.test`/`web.test.coverage`, артефакты `go-coverage`/`web-coverage` в CI; документация `docs/testing.md` |
| **Infra/сборка** | `CGO_ENABLED=1`/CGO-флаги, `libvips-dev`/`libvips42`/`pkg-config` в Docker/CI/doctor; `make tools` ставит golangci-lint/lefthook; нет `api.check`; `oapi-codegen` не установлен; `go.build` без `CGO_ENABLED=0` | `CGO_ENABLED=0` в CI/Docker/`go.build`, статический stripped-бинарник; libvips/pkg-config/bimg отсутствуют в Docker/CI/doctor/документации; Docker multi-stage `node → golang → debian-slim` без apt; `make tools` ставит golangci-lint/lefthook/oapi-codegen v2.8.2 (с `GOTOOLCHAIN` из `go.mod`); `make check` включает `api.check.go/.ts` и `web.test.coverage`; CI Go/Web разделены по drift-проверкам; `docker.yml`/`astro.yml` согласованы с workspace/версиями; `.dockerignore` актуален |
| **Документация** | `apps/docs` без обновления под контракт/конфиг; описание env частично устарело | `apps/docs` содержит актуальный `reference/configuration.md` (включая `KOITO_COOKIE_SECURE`, CORS, отсутствие SQLite-флага/ALLOWED_HOSTS/libvips), `docs/testing.md` описывает команды, coverage-пороги/ratchet и CI-артефакты; PLAN/аудиты и этапные отчёты сохранены в `docs/refactor/` до решения T132 |
