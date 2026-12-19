# Архитектурная карта Koito до рефакторинга

- **Дата среза:** 2026-12-19
- **Ревизия:** `6638864` (ветка `main`), рабочее дерево на момент исследования без изменений исходников
- **Область:** сервер на Go (`cmd/api`, `engine`, `internal`, `imagecache`, `queue`, `db`), веб-клиент `apps/web`, документация `apps/docs`, сборка/CI/линтеры
- **Метод:** статическое чтение исходников, `go list` для точных рёбер импорта, `find`/`wc` для инвентаря. Приложение не запускалось, тесты не прогонялись, внешние сервисы не опрашивались. Всё, что не проверено по коду, помечено как неподтверждённое.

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

---

## 1. Краткая сводка стека

| Слой | Технологии | Где зафиксировано |
| --- | --- | --- |
| Бэкенд | Go `1.25.0`, `github.com/go-chi/chi/v5`, `zerolog`, `go-chi/cors`, `httprate`, `pressly/goose/v3`, `modernc.org/sqlite` (чистый Go), `google/uuid`, `golang.org/x/crypto/bcrypt`, `golang.org/x/sync/singleflight`, `bimg`/`libvips` (CGO) | [`go.mod`](../../go.mod), [`Dockerfile`](../../Dockerfile) |
| БД | SQLite (WAL, `foreign_keys=ON`, `busy_timeout=5000`), встроенные миграции goose; PostgreSQL в коде отсутствует | [`internal/db/sqlite/sqlite.go`](../../internal/db/sqlite/sqlite.go#L26) |
| Фронтенд | React 19.2, React Router 7.15 (framework mode, SPA `ssr: false`), Vite 8, TanStack React Query 5, Tailwind CSS 4 + vanilla-extract, Recharts 3, d3-geo/topojson/world-atlas, radix tabs, lucide, downshift, semver, color.js, isbot | [`apps/web/package.json`](../../apps/web/package.json), [`apps/web/react-router.config.ts`](../../apps/web/react-router.config.ts), [`apps/web/vite.config.ts`](../../apps/web/vite.config.ts) |
| Документация | Astro + Starlight (`@koito/docs`) | [`apps/docs/package.json`](../../apps/docs/package.json) |
| Workspace | pnpm `11.21.0`, Node 24 (`.nvmrc`), два пакета `apps/*` | [`package.json`](../../package.json), [`pnpm-workspace.yaml`](../../pnpm-workspace.yaml), [`.nvmrc`](../../.nvmrc) |
| Линт/формат | `golangci-lint` v2.16.0, `lefthook` v2.3.3 (в `./bin`), `oxlint` + `oxfmt` для web | [`Makefile`](../../Makefile), [`.golangci.yml`](../../.golangci.yml), [`lefthook.yml`](../../lefthook.yml) |

Один бинарник Go раздаёт и API, и собранный React-клиент (относительно cwd). Отдельного фронтенд-сервера в проде нет.

---

## 2. Go-бэкенд

### 2.1 Точка входа и жизненный цикл

[`cmd/api/main.go`](../../cmd/api/main.go) — тонкая обёртка: выставляет `Version` через `-ldflags`, вызывает `engine.Run`.

Последовательность старта в [`engine/engine.go`](../../engine/engine.go#L74):

1. `initLogger` (строка 35) — `cfg.Load` читает окружение и валидирует конфиг; создаются `ConfigDir`, `import`, `import_complete`.
2. `connectDB` (строки 61–72) — только `sqlite.New()` с retry-циклом. Если `cfg.DatabaseUrl()` не пуст, загрузка конфига падает с ошибкой (строки 120–124 в [`internal/cfg/cfg.go`](../../internal/cfg/cfg.go#L113)).
3. Если пользователей нет — создаётся дефолтный пользователь (`admin`/`changeme` по умолчанию, [env `KOITO_DEFAULT_*`]) и API-ключ из 48 символов; ключ печатается в лог.
4. Инициализация MusicBrainz-клиента либо `MbzErrorCaller` при `KOITO_DISABLE_MUSICBRAINZ`; проверка Subsonic `/rest/ping.view` при заданном URL; `images.Initialize` с флагами провайдеров картинок.
5. Сборка chi-роутера: `WithRequestID`, `Logger`, `Recoverer`, `RealIP`, затем `bindRoutes`.
6. Запуск HTTP-сервера (`ListenAndServe`) в горутине и фоновых горутин:
   - `RunImporter` (если не `KOITO_SKIP_IMPORT`) — [`engine/engine.go`](../../engine/engine.go#L243), [`RunImporter`](../../engine/engine.go#L304);
   - `catalog.PruneOrphanedImages`;
   - `catalog.MigrateImageCache`;
   - `catalog.BackfillTrackDurationsFromMusicBrainz`;
   - `catalog.BackfillArtistCountries`;
   - `catalog.FetchMissingArtistImages`;
   - `catalog.FetchMissingAlbumImages`.
7. Ожидание сигнала, затем graceful shutdown HTTP-сервера (10s) и `mbzC.Shutdown()`.

Флаг готовности (`ready *atomic.Bool`) используется `GET /apis/web/v1/health`: пока не готов — `503`, затем `200`. `HealthHandler` в [`engine/handlers/health.go`](../../engine/handlers/health.go) существует, но маршрут реализован inline в [`engine/routes.go`](../../engine/routes.go#L96).

### 2.2 Карта пакетов

Строки указаны по `wc -l` всех `.go` в каталоге, включая тесты.

| Пакет | Файлов / тестов | Строк | Роль и ключевые точки |
| --- | --- | --- | --- |
| [`cmd/api`](../../cmd/api/main.go) | 1 / 0 | — | Точка входа бинарника |
| [`engine`](../../engine/engine.go) | 6 / 3 | 2272 | Сборка приложения, роутер, статика, фоновые задачи, `RunImporter` (`engine_test.go`, `import_test.go`, `long_test.go`) |
| [`engine/handlers`](../../engine/handlers/handlers.go) | 43 / 5 | 4181 | HTTP-хендлеры по доменам; общие парсеры `OptsFromRequest`, `TimeframeFromRequest`, `parseTZ` в [`handlers.go`](../../engine/handlers/handlers.go#L19); кэш статистики [`stats_cache.go`](../../engine/handlers/stats_cache.go) |
| [`engine/middleware`](../../engine/middleware/authenticate.go) | 2 / 0 | 281 | `Authenticate` (4 режима), request ID, request-scoped логгер, recover |
| [`imagecache`](../../imagecache/imagecache.go) | 2 / 1 | 331 | Дисковый кэш WebP (`ConfigDir/image_cache/<uuid[:2]>/<uuid>/<size>.webp`), ресайз через `bimg`, `singleflight` |
| [`queue`](../../queue/queue.go) | 1 / 0 | 81 | Rate-limited очередь HTTP-запросов (`golang.org/x/time/rate`) для провайдеров |
| [`internal/catalog`](../../internal/catalog/catalog.go) | 13 / 6 | 3580 | Ядро домена: `SubmitListen`, associate artists/albums/tracks, редиректы, страны артистов, длительности, картинки (prune/migrate/backfill) |
| [`internal/cfg`](../../internal/cfg/cfg.go) | 3 / 0 | 464 | Загрузка/валидация env, геттеры и сеттеры |
| [`internal/db`](../../internal/db/db.go) | 7 / 1 | 659 | Интерфейсы хранилищ, `ErrNotFound`, `Opts`, `Timeframe`, модели показателей |
| [`internal/db/sqlite`](../../internal/db/sqlite/sqlite.go) | 17 / 2 | 4638 | Реализация всех интерфейсов на SQLite; файл на домен (`artist.go`, `album.go`, `track.go`, `listen.go`, `listen_activity.go`, `interest.go`, `counts.go`, `search.go`, `redirects.go`, `sessions.go`, `user.go`, `images.go`, `exports.go`, `artist_country.go`) |
| [`internal/export`](../../internal/export/export.go) | 1 / 0 | 154 | Постраничный JSON-экспорт (`KoitoExport` версии 1) |
| [`internal/images`](../../internal/images/imagesrc.go) | 5 / 0 | 901 | Провайдеры картинок: Subsonic, Deezer, Last.fm, CoverArtArchive; `Initialize`, `Shutdown`, `GetArtistImage`, `GetAlbumImage`, `ValidateImageURL` |
| [`internal/importer`](../../internal/importer/importer.go) | 7 / 0 | 710 | Импортёры Spotify, Last.fm, Maloja, ListenBrainz, Koito; `finishImport` переносит файл в `import_complete` |
| [`internal/logger`](../../internal/logger/logger.go) | 1 / 0 | 58 | Zerolog-логгер, инъекция в контекст, `FromContext` |
| [`internal/mbz`](../../internal/mbz/mbz.go) | 6 / 1 | 556 | Клиент MusicBrainz API, `MusicBrainzCaller`, нормализация стран/алиасов |
| [`internal/memkv`](../../internal/memkv/memkv.go) | 1 / 0 | 124 | In-memory KV с TTL и janitor (now-playing, кэш статистики) |
| [`internal/models`](../../internal/models/artist.go) | 7 / 0 | 161 | Доменные модели (`Artist`, `Album`, `Track`, `Listen`, `Alias`, `User`, `TrackRedirect`) |
| [`internal/summary`](../../internal/summary/summary.go) | 3 / 1 | 419 | Генерация сводки (rewind), в т.ч. рендер картинки через `x/image` + шрифты в `internal/summary/fonts` |
| [`internal/utils`](../../internal/utils/utils.go) | 2 / 1 | 425 | JSON-ответы/ошибки, парсинг ID, `DecodeBody`, `GenerateRandomString`, TZ-утилиты, нормализация строк |
| [`db/migrations_sqlite`](../../db/migrations_sqlite) | 5 SQL + `migrations.go` | — | Встроенные (embed) миграции goose |
| [`testing_init`](../../testing_init) | 1 / 0 | 16 | Тестовый `TestMain`-хелпер (настройка temp-конфига) |

### 2.3 Граф зависимостей пакетов

Точные рёбра получены через `go list -f '{{.ImportPath}}|{{join .Imports " "}}' ./...`; внешние модули и стандартная библиотека опущены.

```mermaid
flowchart TD
  cmd["cmd/api"] --> engine["engine"]

  engine --> handlers["engine/handlers"]
  engine --> middleware["engine/middleware"]
  engine --> catalog["internal/catalog"]
  engine --> cfg["internal/cfg"]
  engine --> db["internal/db"]
  engine --> sqlite["internal/db/sqlite"]
  engine --> images["internal/images"]
  engine --> importer["internal/importer"]
  engine --> logger["internal/logger"]
  engine --> mbz["internal/mbz"]
  engine --> models["internal/models"]
  engine --> utils["internal/utils"]

  handlers --> imagecache["imagecache"]
  handlers --> middleware
  handlers --> catalog
  handlers --> cfg
  handlers --> db
  handlers --> export["internal/export"]
  handlers --> images
  handlers --> logger
  handlers --> mbz
  handlers --> memkv["internal/memkv"]
  handlers --> models
  handlers --> summary["internal/summary"]
  handlers --> utils

  middleware --> cfg
  middleware --> db
  middleware --> logger
  middleware --> models
  middleware --> utils

  imagecache --> cfg
  imagecache --> images

  catalog --> imagecache
  catalog --> cfg
  catalog --> db
  catalog --> images
  catalog --> logger
  catalog --> mbz
  catalog --> memkv
  catalog --> models
  catalog --> utils

  sqlite --> migrations["db/migrations_sqlite"]
  sqlite --> catalog
  sqlite --> cfg
  sqlite --> db
  sqlite --> models
  sqlite --> utils

  importer --> handlers
  importer --> catalog
  importer --> cfg
  importer --> db
  importer --> export
  importer --> logger
  importer --> mbz
  importer --> models
  importer --> utils

  images --> cfg
  images --> logger
  images --> utils
  images --> queue["queue"]

  mbz --> cfg
  mbz --> logger
  mbz --> queue

  export --> db
  export --> logger
  export --> models

  summary --> db
  summary --> models

  logger --> cfg
  utils --> mbz
  utils --> models
```

Наблюдения по графу:

- `internal/importer` импортирует `engine/handlers` (для типов `LbzSubmitListenPayload`/`LbzTrackMeta` при разборе ListenBrainz-экспорта) — направление зависимости «внутренний пакет → HTTP-слой».
- `internal/db/sqlite` импортирует `internal/catalog` (обратная зависимость хранилища от доменного пакета); цикла нет, т.к. `catalog` зависит от интерфейсов `internal/db`, а не от `sqlite`.
- `internal/utils` импортирует `internal/mbz` (транзитивно тянет MBZ-клиент), при этом `mbz` зависит от `queue`, `cfg`, `logger`.
- `engine/handlers` — самый «широкий» узел: зависит почти от всех `internal/*`, а также от `imagecache` и `middleware`.

### 2.4 HTTP-слой: middleware, маршруты, статика

#### Middleware

- Глобально: `WithRequestID` (8 символов base62, заголовок `X-Request-ID`), `Logger` (request-scoped zerolog с request ID, лог параметров query кроме ключей с `password`, recover паники, access-лог; см. [`engine/middleware/middleware.go`](../../engine/middleware/middleware.go)), `Recoverer`, `RealIP`. CORS для `/apis/web/v1` включается, только если задан `KOITO_CORS_ALLOWED_ORIGINS` (методы `GET`, `OPTIONS`, `HEAD`).
- Аутентификация [`engine/middleware/authenticate.go`](../../engine/middleware/authenticate.go):
  - `AuthModeSessionCookie` — cookie `koito_session` (UUID), `RefreshSession` на +30 дней при каждом валидном запросе;
  - `AuthModeAPIKey` — заголовок `Authorization: Token <key>`;
  - `AuthModeSessionOrAPIKey` — сессия, при неудаче API-ключ;
  - `AuthModeLoginGate` — если `KOITO_LOGIN_GATE` выключен, пропускает без пользователя; если включён — сессия или API-ключ. В контекст кладёт `*models.User` (`GetUserFromContext`).

#### Маршруты

Полный список объявлен в [`engine/routes.go`](../../engine/routes.go). Сводка по группам:

| Группа | Авторизация | Кол-во | Маршруты / особенности |
| --- | --- | --- | --- |
| Картинки | нет | 1 | `GET /image/{image_id}/{filename}`, `RequestSize(5 MiB)` |
| Публичные API | нет | 5 | `GET /apis/web/v1/config`, `POST /apis/web/v1/logout`, `POST /apis/web/v1/login` (rate limit 10/мин, если не `KOITO_DISABLE_RATE_LIMIT`), `GET /apis/web/v1/health` |
| Чтение `/apis/web/v1` | `LoginGate` | 24 | `GET` artist/{id} (+aliases, interest), album/{id} (+artists, aliases, interest), track/{id} (+artists, aliases, interest), `/top/{tracks,albums,artists}`, `/artist-countries`, `/artist-countries/{country}/artists`, `/listens`, `/redirects`, `/listen-activity`, `/first-activity`, `/now-playing`, `/stats`, `/search`, `/summary` |
| Мутации `/apis/web/v1` | `SessionOrAPIKey` | 37 | `DELETE`/`POST`/`PATCH` для artist/album/track (алиасы, merge, image, primary-алиасы, привязки артистов), `POST /listens`, `PATCH`/`DELETE /redirects/{id}`, `DELETE /listens/{id}`, `DELETE /listens` (deprecated: по track_id + timestamp), CRUD `/user/apikeys`, `GET`/`PATCH /user`, `GET /export`, `DELETE /data` |
| ListenBrainz | `APIKey` | 2 | `POST /apis/listenbrainz/1/submit-listens`, `GET /apis/listenbrainz/1/validate-token`; CORS `AllowedOrigins: ["*"]`, заголовки `Content-Type`, `Authorization` |
| Статика React | нет | 2 | `GET /*` (из `apps/web/build/client`, SPA-fallback на `index.html`, precompressed `.gz` при `Accept-Encoding: gzip`, immutable-кэш для js/css/font/картинок) и `GET /public/*` (из `apps/web/public`) |

Детали маршрутов:

- `GET /export` ([`engine/handlers/export.go`](../../engine/handlers/export.go#L13)) отдаёт JSON, собираемый [`internal/export/export.go`](../../internal/export/export.go#L48) постранично (размер страницы 1000).
- `POST /apis/web/v1/listens` ([`post_listens.go`](../../engine/handlers/post_listens.go#L13)) — «ручное» добавление прослушивания по `track_id`, `unix`, `client` (по умолчанию `Koito Web UI`), после записи сбрасывает кэш статистики.
- `POST /apis/listenbrainz/1/submit-listens` ([`lbz_submit_listen.go`](../../engine/handlers/lbz_submit_listen.go#L89)) — до 1000 payload'ов, типы `single` / `playing_now` / `import`, `singleflight`-склейка по artist/title/release, опциональная пересылка в relay (`KOITO_ENABLE_LBZ_RELAY`, `KOITO_LBZ_RELAY_URL`, `KOITO_LBZ_RELAY_TOKEN`), сброс кэша статистики кроме `playing_now`.
- `parseTZ` ([`handlers.go`](../../engine/handlers/handlers.go#L110)): приоритет — `KOITO_FORCE_TZ` → query `tz` → cookie `tz` → локальная TZ; `TimeframeFromRequest` поддерживает `period`/`year`/`month`/`week`/`from`/`to`; `OptsFromRequest` — `limit` (по умолчанию 100, максимум 500), `page` (по умолчанию 1).

#### Статика

Константы `webDir=apps/web`, `webBuildDir=apps/web/build/client`, `webPublicDir=apps/web/public` ([`engine/routes.go`](../../engine/routes.go#L20)). Пути разрешаются от `os.Getwd()`, поэтому бинарник нужно запускать из корня репозитория (или из `/app` в Docker-образе, где структура повторена).

### 2.5 Ключевые потоки запросов

#### Поток 1: сабмит прослушивания (веб-API и ListenBrainz)

```mermaid
sequenceDiagram
  actor U as Клиент
  participant MW as Auth middleware
  participant H as Handler
  participant C as catalog.SubmitListen
  participant DB as SQLite (db.DB)
  participant MBZ as MusicBrainz
  participant KV as memkv

  U->>MW: POST /apis/web/v1/listens<br/>или POST /apis/listenbrainz/1/submit-listens
  MW->>MW: сессия / API key / LoginGate
  MW-->>H: user в контексте
  Note над lzb: нормализация payload,<br/>singleflight по artist/title/release
  H->>C: SubmitListen(opts)
  C->>DB: поиск активного redirect (artist/title/album)
  alt redirect найден
    C->>DB: загрузить target track
  else нет redirect
    C->>MBZ: GetArtist / SearchArtists / GetReleaseGroup / GetTrack
    C->>DB: AssociateArtists (MBID/имя/алиас, создание)
    C->>DB: AssociateAlbum (release-group / release MBID / title)
    C->>DB: AssociateTrack (MBID / title)
    C->>MBZ: GetTrack (если длительность неизвестна)
    C->>DB: обновить duration
  end
  C->>KV: Set(userID, trackID, TTL = duration)
  C->>DB: SaveListen(track, время)
  H->>H: invalidateStatsCache() (кроме playing_now)
  H-->>U: JSON-ответ
```

Источник: [`internal/catalog/catalog.go`](../../internal/catalog/catalog.go#L80) (строки 80–252), [`lbz_submit_listen.go`](../../engine/handlers/lbz_submit_listen.go#L89), [`post_listens.go`](../../engine/handlers/post_listens.go#L13).

- `SubmitListen` применяет активные редиректы **до** создания сущностей; матчинг артистов идёт по MBID-маппингам/алиасам/именам, альбомов — по release-group/release MBID или названию, треков — по MBID или названию.
- Now-playing хранится в `memkv.Store` под ключом `strconv.Itoa(int(userID))`; при `playing_now` TTL равен длительности трека (строки 119–121, 234–236).
- `NowPlayingHandler` ([`now_playing.go`](../../engine/handlers/now_playing.go#L18)) читает жёстко зашитый ключ `"1"`, как и `SummaryHandler` передаёт `userId=1` ([`get_summary.go`](../../engine/handlers/get_summary.go#L26)). Признак многопользовательской модели в этой части не реализован.

#### Поток 2: выдача изображения

```mermaid
sequenceDiagram
  actor B as Браузер
  participant IH as ImageHandler
  participant IC as imagecache
  participant DB as db.ImageStore
  participant P as ImageSource (Subsonic/Deezer/Last.fm/CAA)

  B->>IH: GET /image/{image_id}/{filename}
  IH->>IC: GetImage(uuid, filename)
  alt размер есть в кэше
    IC-->>IH: файл WebP
  else нет размера, есть source
    IC->>IC: bimg.Resize из source → сохранить
  else нет source
    IH->>DB: получить image_source / сущность
    IH->>P: провайдеры по приоритету
    P-->>IH: URL картинки
    IH->>IC: DownloadImage(uuid, url)
    IC->>IC: http HEAD + content-type, скачать, сохранить source WebP
    IC->>IC: сгенерировать запрошенный размер
  end
  alt ошибка/нет картинки
    IH-->>B: fallback SVG (или 404 для невалидного UUID)
  else успех
    IH-->>B: image/webp, Cache-Control 30 дней
  end
```

Источник: [`engine/handlers/image_handler.go`](../../engine/handlers/image_handler.go#L19), [`imagecache/imagecache.go`](../../imagecache/imagecache.go#L61), [`internal/images/imagesrc.go`](../../internal/images/imagesrc.go), [`replace_image.go`](../../engine/handlers/replace_image.go).

- Размеры: `64x64`, `128x128`, `300x300`, `640x640`, `1000x1000`, `source` (максимум 1200px, quality 100; остальные quality 85 + crop) — [`imagecache.go`](../../imagecache/imagecache.go#L24).
- Загрузка source идёт через `singleflight` в хендлере; `ValidateImageURL` проверяет URL через `HEAD` и `Content-Type: image/*`.
- Замена картинки (`PATCH .../image`) поддерживает загрузку файла и ссылку; ручные картинки сохраняются через `imagecache.SaveImage`.
- Провайдеры по умолчанию: артист — Subsonic → Deezer → Last.fm; альбом — Subsonic → CoverArtArchive → Last.fm → Deezer (детали приоритета в [`imagesrc.go`](../../internal/images/imagesrc.go#L75)).

#### Поток 3: статистика с кэшем

```mermaid
flowchart LR
  R["GET /apis/web/v1/stats"] --> SH["StatsHandler"]
  SH --> K{"memkv: stats_&lt;query&gt;_&lt;tz&gt;"}
  K -- есть --> OUT["JSON"]
  K -- нет --> DB["db.ListenStore/TrackStore/AlbumStore/ArtistStore"]
  DB --> SH
  SH --> SET["memkv.Set(key, resp, 30m)"]
  SET --> OUT
  M["Любая мутация listens/каталога"] --> INV["invalidateStatsCache()<br/>DeletePrefix('stats_')"]
```

Источник: [`stats.go`](../../engine/handlers/stats.go), [`stats_cache.go`](../../engine/handlers/stats_cache.go). Сброс вызывается в: `post_listens.go:60`, `lbz_submit_listen.go:250`, `delete.go:68,103,122`, `delete_track.go:34`, `delete_album.go:34`, `delete_artist.go:34`, `merge.go:48,90,140`. Поиск по коду `invalidateStatsCache` других вызовов не выявил.

### 2.6 Каталог, импорт и экспорт

- **Каталог** (`internal/catalog`): `catalog.go` (оркестрация `SubmitListen`, `AssociateArtists/Album/Track` вынесены в `associate_*.go`), `images.go` (prune/migrate/backfill картинок), `duration.go` (бэкфилл длительностей), `artist_country.go` (бэкфилл стран с retry и fallback-поиском), тесты покрывают сценарии сабмита, редиректов, длительностей, стран.
- **Редиректы** ([`internal/db/sqlite/redirects.go`](../../internal/db/sqlite/redirects.go), [`engine/handlers/redirects.go`](../../engine/handlers/redirects.go)): таблица `track_redirects` хранит нормализованные `source_artist/title/album`, отображаемые поля, `target_track_id`, `origin`, `enabled`, `created_at`, уникальность по `(source_artist, source_title, source_album)`.
- **Импортёры** ([`internal/importer`](../../internal/importer/importer.go)): `RunImporter` сканирует `ConfigDir/import` и выбирает импортёр по имени файла: `Streaming_History_Audio` → Spotify, `maloja` → Maloja, `recenttracks` → Last.fm, `listenbrainz` → ListenBrainz zip (`listens/*.jsonl`), `koito` → Koito JSON. Ограничения по времени — `KOITO_IMPORT_BEFORE_UNIX`/`KOITO_IMPORT_AFTER_UNIX`, троттлинг — `KOITO_THROTTLE_IMPORTS_MS`, скачивание картинок — `KOITO_FETCH_IMAGES_DURING_IMPORT`. Все импортёры пишут с `UserID: 1`; после импорта файл переносится в `ConfigDir/import_complete` (`finishImport`). Spotify/Maloja/Last.fm/ListenBrainz используют `catalog.SubmitListen`; Koito-импорт разбирает `export.KoitoExport` и пишет через DB-интерфейсы.
- **Экспорт** ([`internal/export/export.go`](../../internal/export/export.go)): формат `KoitoExport` (`version: "1"`, `exported_at`, `user`, `listens[]` с вложенными track/album/artists и алиасами); стримится через `ExportData(ctx, user, store, out)`.

### 2.7 База данных

- Интерфейсы в [`internal/db/db.go`](../../internal/db/db.go): `ArtistStore` (13), `AlbumStore` (38), `TrackStore` (57), `TrackRedirectStore` (75), `ListenStore` (82), `UserStore` (99), `ImageStore` (116), `ExportStore` (122), композит `DB` (126).
- Реализация — только [`internal/db/sqlite`](../../internal/db/sqlite/sqlite.go#L26): DSN `path.Join(cfg.ConfigDir(), "koito.db") + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)"`; goose с embedded FS (`migrations_sqlite.Files`). Для тестов есть `NewInMemory` (уникальный URI, `MaxOpenConns(1)`).
- SQLite-пакет разбит по доменам (см. таблицу 2.2); поиск — `search.go` с `lithammer/fuzzysearch/fuzzy` и сортировкой/срезом TopN.

Схема (миграции [`db/migrations_sqlite`](../../db/migrations_sqlite)):

| Миграция | Содержимое |
| --- | --- |
| `001_initial_schema.sql` | Таблицы `artists`, `artist_aliases`, `releases`, `artist_releases`, `release_aliases`, `tracks`, `artist_tracks`, `track_aliases`, `users`, `api_keys`, `sessions`, `listens`; представления `artists_with_name`, `releases_with_title`, `tracks_with_title`; триггер `trg_delete_orphan_releases`; индексы |
| `002_unique_mbid.sql` | Пересборка `artists`/`releases`/`tracks` с `UNIQUE(musicbrainz_id)` и пересоздание view/триггера |
| `003_listen_ids.sql` | Пересборка `listens`: `id INTEGER PRIMARY KEY AUTOINCREMENT`, сохранено `UNIQUE(track_id, listened_at)`, индексы; `id` намеренно не входит в формат экспорта |
| `004_track_redirects.sql` | Таблица `track_redirects`, уникальность `(source_artist, source_title, source_album)`, индексы lookup/target |
| `005_artist_country.sql` | Колонки `artists.country`, `artists.country_source` |

Модели: [`internal/models`](../../internal/models/artist.go) (`Artist`, `Album`, `Track`, `Listen`, `Alias`, `User`, `TrackRedirect`). В `db.go` также определены типы пагинации/ранжирования/top и `Timeframe` (тест [`internal/db/period_test.go`](../../internal/db/period_test.go)).

Примечание: в `go.mod` присутствуют `github.com/jackc/pgx/v5` и `ory/dockertest` (через тестовые/непрямые зависимости), но пакетов PostgreSQL в дереве нет — `internal/db/sqlite` единственная реализация.

### 2.8 Внешние интеграции

| Интеграция | Где | Базовый URL / эндпоинты | Особенности |
| --- | --- | --- | --- |
| MusicBrainz | [`internal/mbz`](../../internal/mbz/mbz.go) | `https://musicbrainz.org` (переопределяется `KOITO_MUSICBRAINZ_URL`), `/ws/2/artist`, `/ws/2/recording`, `/ws/2/release-group`, `/ws/2/release` | `User-Agent: Koito <version> (contact@koito.io)`; rate limit через `queue` (`KOITO_MUSICBRAINZ_RATE_LIMIT`); интерфейс `MusicBrainzCaller`; при `KOITO_DISABLE_MUSICBRAINZ` — `MbzErrorCaller` |
| CoverArtArchive | [`internal/images/imagesrc.go`](../../internal/images/imagesrc.go#L48) | `https://coverartarchive.org/release/<id>/front`, `/release-group/<id>/front` | `HEAD`-проверка, флаг `KOITO_DISABLE_COVER_ART_ARCHIVE` |
| Deezer | [`internal/images/deezer.go`](../../internal/images/deezer.go) | `https://api.deezer.com` | `queue` 5 rps / burst 5, флаг `KOITO_DISABLE_DEEZER` |
| Last.fm | [`internal/images/lastfm.go`](../../internal/images/lastfm.go) | `http://ws.audioscrobbler.com/2.0/` | `queue` 5 rps / burst 5, требуется `KOITO_LASTFM_API_KEY` |
| Subsonic | [`internal/images/subsonic.go`](../../internal/images/subsonic.go) | `KOITO_SUBSONIC_URL` + `/rest/...` | `queue` 5 rps / burst 5, параметры `KOITO_SUBSONIC_PARAMS`; на старте пингуется `/rest/ping.view` |
| ListenBrainz relay | [`engine/handlers/lbz_submit_listen.go`](../../engine/handlers/lbz_submit_listen.go) | `KOITO_LBZ_RELAY_URL` | включается `KOITO_ENABLE_LBZ_RELAY`, токен `KOITO_LBZ_RELAY_TOKEN`, retry/backoff; точные пути пересылки — в `lbz_submit_listen.go`, отдельно не проверялись |
| GitHub Releases (фронтенд) | [`apps/web/app/providers/AppProvider.tsx`](../../apps/web/app/providers/AppProvider.tsx#L89) | `https://api.github.com/repos/gabehf/koito/releases/latest` | сравнение текущей версии с последней через `semver` |
| Google Fonts (фронтенд) | [`apps/web/app/root.tsx`](../../apps/web/app/root.tsx) | подключение Inter в `<head>` | плюс `@import` Jost/League Spartan в `app.css` |

### 2.9 Фоновые задачи и кэши

- **`memkv.Store`** ([`internal/memkv/memkv.go`](../../internal/memkv/memkv.go#L23)) — глобальный in-memory стор с TTL по умолчанию 10 минут и janitor раз в минуту. Используется для:
  - now-playing: ключ = `strconv.Itoa(userID)`, значение = `trackID` (`int32`), TTL = длительность трека; чтение — ключ `"1"`;
  - кэш `StatsHandler`: префикс `stats_`, TTL 30 минут, инвалидируется `DeletePrefix("stats_")`.
- **Фоновые задачи старта** (горутины в [`engine/engine.go`](../../engine/engine.go#L241)): импорт файлов, очистка осиротевших картинок, миграция старого кэша картинок, бэкфилл длительностей треков, бэкфилл стран артистов, догрузка недостающих картинок артистов и альбомов.
- **Rate limiting** внешних вызовов — [`queue.RequestQueue`](../../queue/queue.go#L23) (клиент с таймаутом 10s, канал-очередь, `rate.Limiter`).

### 2.10 Конфигурация

Все переменные перечислены в [`internal/cfg/cfg.go`](../../internal/cfg/cfg.go#L19) (валидация в `loadConfig`):

- сервер/пути: `KOITO_BIND_ADDR`, `KOITO_LISTEN_PORT`, `KOITO_CONFIG_DIR`, `KOITO_BASE_URL`, `KOITO_ALLOWED_HOSTS`, `KOITO_CORS_ALLOWED_ORIGINS`;
- БД: `KOITO_DATABASE_URL` (должен быть пуст — SQLite-only), `KOITO_SQLITE_ENABLED`;
- логи: `KOITO_LOG_LEVEL`, `KOITO_ENABLE_STRUCTURED_LOGGING`;
- пользователь/аутентификация: `KOITO_DEFAULT_USERNAME`, `KOITO_DEFAULT_PASSWORD`, `KOITO_DEFAULT_THEME`, `KOITO_LOGIN_GATE`, `KOITO_DISABLE_RATE_LIMIT`;
- картинки: `KOITO_ENABLE_FULL_IMAGE_CACHE`, `KOITO_DISABLE_DEEZER`, `KOITO_DISABLE_COVER_ART_ARCHIVE`, `KOITO_SUBSONIC_URL`, `KOITO_SUBSONIC_PARAMS`, `KOITO_LASTFM_API_KEY`, `KOITO_FETCH_IMAGES_DURING_IMPORT`;
- MusicBrainz: `KOITO_DISABLE_MUSICBRAINZ`, `KOITO_MUSICBRAINZ_URL`, `KOITO_MUSICBRAINZ_RATE_LIMIT`;
- ListenBrainz relay: `KOITO_ENABLE_LBZ_RELAY`, `KOITO_LBZ_RELAY_URL`, `KOITO_LBZ_RELAY_TOKEN`;
- импорт: `KOITO_SKIP_IMPORT`, `KOITO_THROTTLE_IMPORTS_MS`, `KOITO_IMPORT_BEFORE_UNIX`, `KOITO_IMPORT_AFTER_UNIX`, `KOITO_ARTIST_SEPARATORS_REGEX`;
- часовой пояс: `KOITO_FORCE_TZ`.

Геттеры/сеттеры — [`internal/cfg/getters.go`](../../internal/cfg/getters.go), [`internal/cfg/setters.go`](../../internal/cfg/setters.go).

---

## 3. Веб-клиент `apps/web`

### 3.1 Режим рендеринга и карта маршрутов

- [`apps/web/react-router.config.ts`](../../apps/web/react-router.config.ts): `ssr: false` — SPA-режим; `entry.server.tsx` всё ещё присутствует (streaming `renderToPipeableStream` с ожиданием `onAllReady` для ботов) и фактически используется при сборке/гидрации.
- [`apps/web/app/entry.client.tsx`](../../apps/web/app/entry.client.tsx): `hydrateRoot` с `<HydratedRouter />` внутри `StrictMode` и `startTransition`.
- Маршруты в [`apps/web/app/routes.ts`](../../apps/web/app/routes.ts#L3):

| Путь | Компонент | Назначение |
| --- | --- | --- |
| `/` | [`routes/Home.tsx`](../../apps/web/app/routes/Home.tsx) | Главная: топы, статистика, последние прослушивания, now-playing, графики |
| `/artist/:id` | [`routes/MediaItems/Artist.tsx`](../../apps/web/app/routes/MediaItems/Artist.tsx) | Страница артиста (через `MediaLayout`) |
| `/album/:id` | [`routes/MediaItems/Album.tsx`](../../apps/web/app/routes/MediaItems/Album.tsx) | Страница альбома |
| `/track/:id` | [`routes/MediaItems/Track.tsx`](../../apps/web/app/routes/MediaItems/Track.tsx) | Страница трека |
| `/chart/top/albums` | [`routes/Charts/AlbumChart.tsx`](../../apps/web/app/routes/Charts/AlbumChart.tsx) | Чарт альбомов (в `ChartLayout`) |
| `/chart/top/artists` | [`routes/Charts/ArtistChart.tsx`](../../apps/web/app/routes/Charts/ArtistChart.tsx) | Чарт артистов |
| `/chart/top/tracks` | [`routes/Charts/TrackChart.tsx`](../../apps/web/app/routes/Charts/TrackChart.tsx) | Чарт треков |
| `/listens` | [`routes/Charts/Listens.tsx`](../../apps/web/app/routes/Charts/Listens.tsx) | Таблица прослушиваний с фильтрами |
| `/rewind` | [`routes/RewindPage.tsx`](../../apps/web/app/routes/RewindPage.tsx) | Сводка за год/месяц (`clientLoader` → `/summary`) |
| `/world-map` | [`routes/WorldMapPage.tsx`](../../apps/web/app/routes/WorldMapPage.tsx) | Карта стран артистов (`fetch` к `/artist-countries`) |
| `/redirects` | [`routes/RedirectsPage.tsx`](../../apps/web/app/routes/RedirectsPage.tsx) | Управление редиректами треков |
| `/theme-helper` | [`routes/ThemeHelper.tsx`](../../apps/web/app/routes/ThemeHelper.tsx) | Помощник настройки кастомной темы |

```mermaid
flowchart LR
  R["root.tsx: Layout + App"] --> P["AppProvider"]
  P --> T["ThemeProvider"]
  T --> Q["QueryClientProvider"]
  Q --> S["Sidebar + Outlet + Footer"]
  S --> HOME["/ → Home"]
  S --> CH["/chart/top/* → ChartLayout → Album/Artist/TrackChart"]
  S --> MI["/artist/:id · /album/:id · /track/:id<br/>→ MediaLayout → страницы"]
  S --> LIST["/listens"]
  S --> RW["/rewind"]
  S --> WM["/world-map"]
  S --> RD["/redirects"]
  S --> TH["/theme-helper"]
  HOME -.-> MODALS["modals/*: поиск, добавление, настройки,<br/>экспорт, API-ключи, редакт., merge"]
```

### 3.2 Слои приложения и провайдеры

[`apps/web/app/root.tsx`](../../apps/web/app/root.tsx):

- модульный синглтон `QueryClient` (строка 17);
- `Layout` (строка 32): `<html>/<head>` с Google Fonts Inter, inline-скриптом установки темы из localStorage, `Meta`/`Links`; `Scripts`/`ScrollRestoration`;
- `App` (строка 70): `AppProvider` → `ThemeProvider` → `QueryClientProvider` → `Sidebar` + `Outlet` + `Footer`;
- `HydrateFallback` (строка 90) возвращает `null`;
- `ErrorBoundary` (строка 94) — обработка `isRouteErrorResponse` и общий fallback.

Провайдеры:

- [`AppProvider.tsx`](../../apps/web/app/providers/AppProvider.tsx): контекст с `user`, `config`, `homeItems`, `currentVersion`, `updateAvailable`, `firstActivity`, сеттерами. На маунте: `GET /apis/web/v1/user` (строка 56), `GET /apis/web/v1/config` / `getCfg` (строка ~70), `GET /apis/web/v1/first-activity` (строка 78), `GET https://api.github.com/repos/gabehf/koito/releases/latest` (строка 89). Рендер детей блокируется до загрузки пользователя/темы по умолчанию.
- [`ThemeProvider.tsx`](../../apps/web/app/providers/ThemeProvider.tsx): ключи localStorage `theme`, `custom-theme`, `bgcolor`; выставляет `data-theme`; поддерживает кастомные CSS-переменные; темы описаны в [`styles/themes.css.ts`](../../apps/web/app/styles/themes.css.ts) (`yuu`, `varia`, `midnight`, `catppuccin`, `autumn`, `black`, `wine`, `pearl`, `rosebud`, `urim`, `match`, `lemon`) через vanilla-extract `globalStyle`.
- UI-состояние: локальные `useState` в модалках/страницах; контекст только для темы/пользователя/конфига.

Дерево компонентов (файлы в `apps/web/app/components`):

- карточки/графики: `ActivityGrid`, `AllTimeStats`, `InterestGraph`, `LastPlayed`, `ListensTable`, `TopAlbums`, `TopAlbumsCard`, `TopArtists`, `TopArtistsCard`, `TopTracks`, `TopItemList`, `TopThreeAlbums`, `PinnedItem`, `PinnedItemGrid`, `WorldMap`, `AlbumDisplay`, `ArtistAlbums`, `ArtistLinks`, `AsyncButton`, `ComboBox`, `MergeComboBox`, `PeriodControls`, `PeriodSelector`, `Popup`, `SearchResultItem`, `SearchResultSelectorItem`, `MediaItemNote`, `ImageDropHandler`, `ActivityOptsSelector`;
- примитивы: `primitives/{CardHeader, Image, MediaItem, MediaItemSkeleton, SubHeader}`;
- модалки (`components/modals`): `Modal` (база), `About`, `Account`, `AccountPage`, `AddListenModal`, `ApiKeysModal`, `DeleteModal`, `ExportModal`, `ImageReplaceModal`, `LoginForm`, `MergeModal`, `SettingsModal`, `TrackMergeModal`, `SearchModal/*`, `EditModal/{EditModal, AliasManager, ArtistManager, SetVariousArtist, UpdateMbzID}`;
- сайдбар: `sidebar/{Sidebar, SidebarItem, SidebarSearch, SidebarSettings}`;
- темы: `themeSwitcher/{ThemeSwitcher, ThemeOption}`; rewind: `rewind/{Rewind, RewindStatText, RewindTopItem}`; иконки: `icons/*`; скелетоны: `skeletons/TopCardSkeleton`.

Утилиты и хуки: `hooks/useTheme.ts`, `hooks/useWindowWidth.ts`, `tz.ts` (cookie `tz` из `Intl.DateTimeFormat().resolvedOptions().timeZone`), `utils/utils.ts` (`timeSince`, `hexToHSL`, `timeListenedString`, `parseHex`, `blendColors`, `formatPlays` и др.), `utils/countryName.ts`, `utils/worldMap.ts` (+ `data/iso3166-numeric-to-alpha2.json`), `types/timeframe.ts`.

### 3.3 Слой данных и паттерны доступа к API

[`apps/web/api/api.ts`](../../apps/web/api/api.ts) (484 строки) — единый клиентский модуль: типы домена (`Artist`, `Album`, `Track`, `Listen`, `Stats`, `ApiKey`, `Config`, `RewindStats` и т.д., строки 299–459) и функции поверх `fetch`. Есть общий `apiFetch<T>` (строка 41) и `handleJson<T>` (строка 33); остальные обёртки написаны вручную и в основном не задают `credentials` (полагаются на same-origin cookie), не имеют централизованной обработки ошибок/отмены запросов. `getExport()` (строка 259) — пустая заглушка; `ExportModal` ходит в `/apis/web/v1/export` напрямую. `updateUser` (строка 193) собирает `URLSearchParams`, но фактически шлёт JSON-тело.

Используемые паттерны получения данных:

| Паттерн | Где | Примеры |
| --- | --- | --- |
| `clientLoader` + `fetch` | [`Charts/ChartLayout.tsx`](../../apps/web/app/routes/Charts/ChartLayout.tsx), [`RewindPage.tsx`](../../apps/web/app/routes/RewindPage.tsx#L42), страницы `MediaItems/*` | чарты с пагинацией через URL search params; `/summary?year=...&month=...`; `/artist/:id`, `/album/:id`, `/track/:id` |
| `useFetcher` (React Router) | [`ChartLayout.tsx`](../../apps/web/app/routes/Charts/ChartLayout.tsx#L23) | перезагрузка данных чарта при смене периода/страницы |
| `useQuery` (TanStack) | `Home`-карточки и виджеты: `ActivityGrid`, `AllTimeStats`, `ArtistAlbums`, `InterestGraph`, `LastPlayed`, `ApiKeysModal` и др. | `/stats`, `/listen-activity`, `/top/*`, `/now-playing`, `/user/apikeys`, interest-эндпоинты |
| Прямой `fetch` в `useEffect` | [`AppProvider.tsx`](../../apps/web/app/providers/AppProvider.tsx), [`WorldMapPage.tsx`](../../apps/web/app/routes/WorldMapPage.tsx#L53), `ThemeHelper` | конфиг/пользователь/first-activity, страны и артисты страны |
| Императивные вызовы API + локальный state / `invalidateQueries` | модалки и менеджеры (`ArtistManager`, `AliasManager`, `EditModal`, `MergeModal`, `DeleteModal`, `ApiKeysModal`, `ImageReplaceModal`, `AddListenModal`, `ExportModal`, `RedirectsPage`) | `api.ts`-функции либо прямой `fetch` (например, экспорт) |

Мутации почти везде вызывают функцию из `api.ts`, затем обновляют локальный state и/или инвалидируют запросы React Query; единой мутационной обёртки нет. Обработка ошибок в основном локальная (`isError`, `error` из `useQuery`, `try/catch` в обработчиках).

### 3.4 Темы и стили

- Tailwind CSS 4 (`@tailwindcss/vite` + `@import "tailwindcss"` в [`app.css`](../../apps/web/app/app.css)); глобальные ресеты, кнопки, чекбоксы, карточки, скроллбары; `@import` Google Fonts Jost/League Spartan.
- [`themes.css`](../../apps/web/app/themes.css) — вручную описанные утилитарные классы (`color-fg`, `bg-*` и т.п.).
- vanilla-extract применяется точечно: [`styles/themes.css.ts`](../../apps/web/app/styles/themes.css.ts) (палитры тем через `data-theme` и CSS-переменные) и [`styles/vars.css.ts`](../../apps/web/app/styles/vars.css.ts).
- Тема применяется `ThemeProvider` через `data-theme` на документе + CSS-переменные (`--bg`, `--fg`, ...); кастомная тема хранится в localStorage и раскладывается в inline-переменные. Начальная тема ставится inline-скриптом в `root.tsx` до гидрации.

### 3.5 Dev-сервер, сборка и раздача

- Vite dev ([`vite.config.ts`](../../apps/web/vite.config.ts)): плагины `tailwindcss`, `reactRouter`, `vanillaExtractPlugin`; прокси `/apis` и `/image` → `http://localhost:4110` (`changeOrigin: true`); alias `react-dom/server → react-dom/server.node` при `BUILD_TARGET=docker`.
- Скрипты `@koito/web` ([`package.json`](../../apps/web/package.json)): `build` (`react-router build`), `dev`, `start` (`react-router-serve ./build/server/index.js`), `typecheck` (`react-router typegen && tsc`), `lint` (`oxlint`), `fmt`/`fmt:check` (`oxfmt`). Тестовых скриптов и тестовых файлов (`*.test.*`, `*.spec.*`, Go-тестов во фронте нет) в пакете нет.
- Прод-раздача — Go-сервером из `apps/web/build/client` (см. 2.4). `make web.build` дополнительно сжимает `.js/.css/.html/.svg` в `.gz`; [`Dockerfile`](../../Dockerfile) делает то же в стадии сборки фронта.
- Корневой [`Dockerfile`](../../Dockerfile): multi-stage — `node:24` + pnpm собирает `@koito/web` и gzip'ит ассеты; `golang:1.25` с `libvips-dev` собирает бинарник; финальный `debian:bookworm-slim` с `libvips42`, копирует бинарник, `apps/web/build`, `apps/web/public`, `db/`. `EXPOSE 4110`.
- [`apps/web/Dockerfile`](../../apps/web/Dockerfile) — отдельный старый Dockerfile на `node:20-alpine` с `npm ci` и `package-lock.json`, не соответствует pnpm-workspace и `.nvmrc`. Используется ли он где-либо — по workflow/README не обнаружено.

---

## 4. Документация `apps/docs`

Astro/Starlight-пакет `@koito/docs` ([`apps/docs/package.json`](../../apps/docs/package.json), [`astro.config.mjs`](../../apps/docs/astro.config.mjs), контент в `apps/docs/src/content/docs`):

- `index.mdx`;
- `guides/{installation, importing, editing, scrobbler}.md`;
- `quickstart/navidrome.md`;
- `reference/configuration.md`.

Деплой — отдельный workflow [`.github/workflows/astro.yml`](../../.github/workflows/astro.yml) (по тегам `v*`, изменениям путей docs или ручному запуску) на GitHub Pages. В `Makefile` — `make docs.dev`.

---

## 5. Инвентарь и процесс разработки

### 5.1 Размер кодовой базы

| Область | Файлов | Строк |
| --- | --- | --- |
| Go (все `.go`, включая 22 `_test.go`) | 130 | 20 063 |
| Web TS/TSX/CSS (`apps/web/app` + `apps/web/api`) | — | 9 242 (по `wc`) |
| Go-тестовые файлы | 22 | — |
| Фронтенд-тесты | 0 | — |

Крупнейшие Go-файлы: `internal/catalog/submit_listen_test.go` (1053), `engine/long_test.go` (1159), `internal/db/sqlite/track.go` (720), `internal/db/sqlite/album.go` (636), `internal/db/sqlite/artist.go` (634), `internal/utils/utils.go` (375), `internal/catalog/catalog.go` (349), `engine/engine.go` (358), `engine/routes.go` (227), `imagecache/imagecache.go` (271).

Go-тесты по пакетам: `engine` (3), `engine/handlers` (5: `artist_countries`, `delete`, `merge`, `redirects`, `stats_cache`), `imagecache` (1), `internal/catalog` (6: `artist_country`, `artist_country_internal`, `catalog`, `duration`, `redirect`, `submit_listen`), `internal/db` (1: `period`), `internal/db/sqlite` (2: `artist_country`, `redirects`), `internal/mbz` (1: `artist`), `internal/summary` (1), `internal/utils` (1).

### 5.2 Makefile

[`Makefile`](../../Makefile) (`make help` — источник актуального списка):

- установка: `make doctor` (`scripts/doctor.sh`), `make setup` (= `deps tools hooks.install`), `make go.deps`, `make web.deps` (pnpm install всего workspace), `make tools` (ставит `golangci-lint` v2.16.0 и `lefthook` v2.3.3 в `./bin`), `make hooks.install`;
- проверки (read-only): `make check` = `go.check` (`go.vet`, `go.lint`, `go.test`, `CGO_ENABLED=1`, `-timeout 60s` по умолчанию) + `web.check` (`web.typecheck`, `web.lint`) + `fmt.check` (`go.fmt.check`, `web.fmt.check`);
- фиксы: `make fix`, `go.lint.fix`, `go.fmt.fix`, `web.lint.fix`, `web.fmt.fix`;
- разработка/сборка: `go.dev` (`go run cmd/api/main.go`), `go.build` (`-ldflags='-s -w' -o koito`), `web.dev`, `web.build` (сборка + gzip), `build`, `docs.dev`, `clean`;
- переменные: `GO_PKG` (по умолчанию `./...`), `GO_RUN` (фильтр `-run`), `GO_TEST_FLAGS`, `WEB_BUILD`, `DOCS_DIST`.

### 5.3 CI/CD

| Workflow | Триггеры | Содержимое |
| --- | --- | --- |
| [`ci.yml`](../../.github/workflows/ci.yml) | push в `main`, pull_request, workflow_call | **Go**: setup-go по `go.mod`, `libvips-dev`, `make tools`, `go build -v ./...`, `make go.vet`, `make go.lint`, `make go.fmt.check`, `make go.test GO_TEST_FLAGS="-timeout 120s -coverprofile=coverage.out -covermode=count"`, загрузка `coverage.out` артефактом. **Web**: pnpm, Node из `.nvmrc`, `make web.deps`, `make web.typecheck`, `make web.lint`, `make web.fmt.check`, `make web.build`. Тестов фронта нет. |
| [`docker.yml`](../../.github/workflows/docker.yml) | теги `v*` | Вызывает `ci.yml`; buildx собирает и пушит `ghcr.io/<owner>/koito` с тегами `v<version>`, `v<major>.<minor>`, `v<major>`, `sha-<short>`, `latest`; платформы `linux/amd64`, `linux/arm64`; версии Node/Go берутся из `.nvmrc`/`go.mod`; контекст — корневой `Dockerfile`. |
| [`astro.yml`](../../.github/workflows/astro.yml) | теги `v*`, изменения `apps/docs/**`, ручной запуск | Сборка `@koito/docs` и деплой на GitHub Pages. |

### 5.4 Линтеры, форматтеры, хуки

- [`.golangci.yml`](../../.golangci.yml): набор `standard` + `bodyclose`, `copyloopvar`, `errorlint`, `misspell`, `nilerr`, `unconvert`, `whitespace`; форматтеры `gofmt`, `goimports`; исключения для тестов.
- `apps/web/oxlint.config.ts`, `apps/web/oxfmt.config.ts` — конфигурация `oxlint` / `oxfmt`; TypeScript 6, `react-router typegen` перед `tsc`.
- [`lefthook.yml`](../../lefthook.yml): pre-commit — lint/format, pre-push — `go vet`/typecheck.
- `.env` в корне подключается Makefile (`include .env`) — на момент обзора файл присутствует (содержимое не анализировалось).

---

## 6. Сводка внешних интеграций

| Направление | Кто вызывает | Протокол/URL | Состояние |
| --- | --- | --- | --- |
| MusicBrainz | бэкенд (`internal/mbz`, `catalog`, `lbz_submit_listen`) | HTTP JSON, `https://musicbrainz.org/ws/2/...` | Опционально отключается env; запросы через rate-limit очередь |
| CoverArtArchive | бэкенд (`internal/images`) | `HEAD`/`GET` `https://coverartarchive.org/.../front` | Опционально отключается env |
| Deezer | бэкенд (`internal/images`) | `GET https://api.deezer.com/...` | Опционально отключается env |
| Last.fm | бэкенд (`internal/images`) | `GET http://ws.audioscrobbler.com/2.0/` | Требует API-ключ |
| Subsonic | бэкенд (`internal/images`) | `GET <KOITO_SUBSONIC_URL>/rest/...` | Включается заданием URL |
| ListenBrainz relay | бэкенд (`lbz_submit_listen`) | `KOITO_LBZ_RELAY_URL` | Опционально (env) |
| GitHub API | фронтенд (`AppProvider`) | `https://api.github.com/repos/gabehf/koito/releases/latest` | Проверка обновлений при загрузке |
| Google Fonts | фронтенд (`root.tsx`, `app.css`) | внешние CSS-шрифты | Загружаются браузером |

---

## 7. Открытые вопросы и наблюдения

Только зафиксированные факты и вопросы для последующих исследований; предложений по рефакторингу здесь нет.

1. **Единственный пользователь в ряде мест зашит числом `1`.** `NowPlayingHandler` читает `memkv` по ключу `"1"`, `SummaryHandler` передаёт `userId=1`, импортёры пишут с `UserID: 1`, при этом `SubmitListen` пишет now-playing по ключу `strconv.Itoa(int(userID))`. Вопрос: насколько последовательно userID проводится через API/БД и где ещё встречаются константы?
2. **Кэш статистики инвалидируется вручную в 10 местах.** Сейчас вызовы `invalidateStatsCache()` есть в `post_listens`, `lbz_submit_listen`, `delete*`, `merge*`. Вопрос: все ли пути мутаций покрыты (например, `DeleteListenByIDHandler`, `PurgeAllDataHandler`, `AddTrackArtistsHandler`, `UpdateTrackHandler`, `Patch`-хендлеры, импортёры)?
3. **`memkv` — глобальный синглтон с TTL и janitor.** Ключи now-playing и `stats_*` живут в одном пространстве имён; очистка кэша статистики идёт по префиксу. Вопрос: где ещё используется `memkv` и достаточно ли текущей модели TTL при росте числа пользователей?
4. **Обратная зависимость `internal/db/sqlite → internal/catalog`.** Хранилище импортирует доменный пакет `catalog` (зачем именно — требует отдельного чтения `internal/db/sqlite`). Вопрос: какие именно символы `catalog` используются в SQLite-слое и насколько это осознанная граница слоёв?
5. **`internal/importer → engine/handlers`.** Импортёр ListenBrainz зависит от HTTP-структур `engine/handlers`; `importer` также зависит от `engine` в обратном направлении через вызов `RunImporter` из `engine`. Вопрос: где ещё импортёр делит типы с HTTP-слоем?
6. **`internal/utils → internal/mbz`.** Утилитарный пакет тянет MBZ-клиент. Вопрос: какие функции utils используют mbz и можно ли считать это случайной связью.
7. **Неиспользуемые/слабозадействованные части конфигурации.** `cfg.AllowedHosts()`/`AllowAllHosts()` читаются только для предупреждения при старте (`engine/engine.go:213`), host-check middleware не найден. Вопрос: планировалась ли проверка `Host` и что означает `KOITO_ALLOWED_HOSTS` в документации?
8. **Остатки PostgreSQL.** В `go.mod` есть `github.com/jackc/pgx/v5` и `dockertest`, но пакетов PostgreSQL в дереве нет; `KOITO_DATABASE_URL` при непустом значении приводит к ошибке загрузки конфига. Вопрос: почему зависимости остались и используются ли они тестами/транзитивно.
9. **`HealthHandler` не используется.** Файл [`engine/handlers/health.go`](../../engine/handlers/health.go) существует, а маршрут `/health` реализован замыканием в `routes.go`. Вопрос: есть ли ещё «мёртвые» хендлеры/функции.
10. **Старый `apps/web/Dockerfile`.** Файл использует `node:20-alpine`, `npm ci` и `package-lock.json`, тогда как проект — pnpm-workspace на Node 24. Вопрос: используется ли он внешними сборками или подлежит проверке на актуальность (без предложений — только статус).
11. **Дублирование источников шрифтов.** `root.tsx` подключает Google Fonts Inter, а `app.css` импортирует Jost и League Spartan. Вопрос: какие семейства реально используются в темах и насколько это влияет на загрузку.
12. **Фронтенд без тестов и с разрозненным доступом к данным.** В `apps/web` нет тестовых файлов и скрипта `test`; данные грузятся четырьмя способами (`clientLoader`, `useFetcher`, `useQuery`, прямой `fetch` в эффектах/модалках). В `api.ts` есть пустая `getExport()` и несогласованный `updateUser`. Вопрос: какие эндпоинты реально вызываются из UI, а какие — только из API-клиентов/импортёров.
13. **SPA-режим при наличии `entry.server.tsx`.** `react-router.config.ts` задаёт `ssr: false`, но серверная точка входа с `renderToPipeableStream` присутствует. Вопрос: используется ли она в текущей сборке (`build/server` формируется `react-router build`) и как это соотносится с раздачей статики Go-сервером.
14. **Проверка `NowPlaying` и `Summary` вне multi-user контекста.** См. п. 1; также `SummaryHandler` не использует пользователя из контекста, а `NowPlayingHandler` — `db.TrackStore` без `userID`. Вопрос: как задумана модель пользователей в API (сессии/API-ключи есть, но данные привязаны к `user_id=1`).
15. **Непроверенные в рамках обзора зоны:** точные форматы ответов всех хендлеров, поведение `internal/importer` на реальных файлах экспорта, детали relay-пересылки ListenBrainz, содержимое `.env`, `scripts/doctor.sh`, `apps/docs` контент и конфигурация `astro.yml` (прочитан поверхностно). Всё это стоит проверить при следующем шаге исследования.
