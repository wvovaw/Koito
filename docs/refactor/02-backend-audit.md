# Аудит backend-архитектуры Koito

> Формат: read-only аудит по текущему состоянию кода (без изменений исходников).
> Объём: 130 Go-файлов, 20 063 строки (`find . -name '*.go' | wc -l`, `wc -l`).
> Все утверждения подкреплены ссылками `file:line`; спорные места вынесены в раздел E.

## Оглавление

- [A. Факты и карта границ](#a)
  - [A.1. Пакеты и объём](#a1)
  - [A.2. Фактический граф импортов](#a2)
  - [A.3. Слои «как есть»](#a3)
  - [A.4. Точка сборки и жизненный цикл](#a4)
  - [A.5. Модель данных и миграции](#a5)
  - [A.6. HTTP-поверхность и аутентификация](#a6)
  - [A.7. Внешние интеграции, очередь и кэш](#a7)
  - [A.8. Глобальное состояние](#a8)
  - [A.9. Тесты](#a9)
- [B. Нарушения и риски](#b)
  - [B.1. Сводная таблица](#b1)
  - [B.2. Архитектурные нарушения границ](#b2)
  - [B.3. Безопасность и авторизация](#b3)
  - [B.4. HTTP-контракт, ошибки и ответы](#b4)
  - [B.5. Конкурентность, ресурсы, таймауты](#b5)
  - [B.6. Данные, транзакции и мультиюзерность](#b6)
  - [B.7. Производительность и дублирование](#b7)
  - [B.8. Тестируемость и глобальное состояние](#b8)
- [C. Целевая архитектура и границы](#c)
- [D. Приоритизированный план рефакторинга](#d)
- [E. Что проверить и уточнить](#e)

---

<a id="a"></a>
## A. Факты и карта границ

<a id="a1"></a>
### A.1. Пакеты и объём

| Пакет | Назначение по коду | Размер (файлов / строк) |
| --- | --- | --- |
| `cmd/api` | точка входа | 1 / ~30 |
| `engine` | сборка HTTP-сервера, маршруты, импорт при старте | `engine/routes.go` 227, `engine/engine.go` 358 |
| `engine/handlers` | HTTP-обработчики, часть бизнес-логики, кэш статистики | 39 файлов, крупнейший `lbz_submit_listen.go` 334, `handlers.go` 253 |
| `engine/middleware` | аутентификация, контекст пользователя, логгер/recovery | `authenticate.go` 167 |
| `internal/db` | интерфейсы хранилища, типы опций, периоды/таймфреймы | 659 строк, `db.go` 138 |
| `internal/db/sqlite` | реализация хранилища на SQLite + миграции goose | 14 файлов, `track.go` 720, `album.go` 636, `artist.go` 634, `sqlite.go` 301 |
| `internal/catalog` | оркестрация сохранения/обогащения каталога, импорт прослушиваний | 11 файлов, `associate_artists.go` 348, `catalog.go` 349, `images.go` 279 |
| `internal/importer` | импорт внешних экспортов | 4 файла, `listenbrainz.go` |
| `internal/export` | выгрузка данных | `export.go` |
| `internal/images` | провайдеры изображений (Deezer, Subsonic, LastFM, CAA) | 8 файлов + mock |
| `internal/mbz` | клиент MusicBrainz, mock/error caller | 271 строка + тест |
| `imagecache` | скачивание/ресайз/кэширование обложек через libvips (`bimg`) | `imagecache.go` 271 |
| `internal/summary` | генерация сводки (WIP-генерация картинки закомментирована) | `summary.go`, `image.go` |
| `queue` | rate-limited очередь HTTP-запросов | `queue.go` |
| `internal/cfg` | глобальная конфигурация из env (`sync.Once`) | `cfg.go` |
| `internal/logger` | глобальный `zerolog.Logger` + контекст | `logger.go` |
| `internal/memkv` | глобальный in-memory TTL-store | `memkv.go` |
| `internal/models` | доменные/транспортные структуры с JSON-тегами | 11 файлов |
| `internal/utils` | JSON-ответы, парсинг ID, генерация строк | `utils.go` |
| `db/migrations_sqlite` | embedded SQL-миграции goose (001–005) | 6 файлов |

Фактические зависимости верхнего уровня (из `go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./...`):

- `cmd/api` → `engine`
- `engine` → `engine/handlers`, `engine/middleware`, `internal/catalog`, `internal/cfg`, `internal/db`, `internal/db/sqlite`, `internal/images`, `internal/importer`, `internal/logger`, `internal/mbz`, `internal/models`, `internal/utils`
- `engine/handlers` → `engine/middleware`, `imagecache`, `internal/catalog`, `internal/cfg`, `internal/db`, `internal/export`, `internal/images`, `internal/logger`, `internal/mbz`, `internal/memkv`, `internal/models`, `internal/summary`, `internal/utils`
- `engine/middleware` → `internal/cfg`, `internal/db`, `internal/logger`, `internal/models`, `internal/utils`
- `internal/catalog` → `imagecache`, `internal/cfg`, `internal/db`, `internal/images`, `internal/logger`, `internal/mbz`, `internal/memkv`, `internal/models`, `internal/utils`
- `internal/db/sqlite` → `internal/catalog`, `internal/cfg`, `internal/db`, `internal/models`, `internal/utils`, `db/migrations_sqlite`
- `internal/importer` → `engine/handlers`, `internal/catalog`, `internal/cfg`, `internal/db`, `internal/export`, `internal/logger`, `internal/mbz`, `internal/models`, `internal/utils`
- `internal/export` → `internal/db`, `internal/logger`, `internal/models`
- `internal/mbz` → `internal/cfg`, `internal/logger`, `queue`
- `internal/images` → `internal/cfg`, `internal/logger`, `internal/utils`, `queue`
- `imagecache` → `internal/cfg`, `internal/images`
- `internal/utils` → `internal/mbz`, `internal/models`
- `queue` не зависит от внутренних пакетов.

<a id="a2"></a>
### A.2. Фактический граф импортов

Ключевые наблюдения по графу:

1. **Обратная зависимость хранилища на бизнес-слой:** `internal/db/sqlite` импортирует `internal/catalog` (`internal/db/sqlite/sqlite.go:13`) и вызывает `catalog.BuildImageList` в 15+ местах маппинга строк в модели: `internal/db/sqlite/album.go:74,233,495,545`, `internal/db/sqlite/artist.go:112,355,384,443,480`, `internal/db/sqlite/track.go:61,542,699`, `internal/db/sqlite/listen.go:195`, `internal/db/sqlite/search.go:70,118`, `internal/db/sqlite/redirects.go:297`, `internal/db/sqlite/artist_country.go:156`. Функция `BuildImageList` помечена как кандидат на переезд в модели (`internal/catalog/images.go:180`, TODO).
2. **Импортер зависит от HTTP-слоя:** `internal/importer/listenbrainz.go:16` импортирует `engine/handlers` и использует `handlers.LbzSubmitListenPayload` (`internal/importer/listenbrainz.go:74`).
3. **HTTP-слой исполняет роль application-слоя:** `engine/handlers` импортирует почти все внутренние пакеты, включая `catalog`, `export`, `summary`, `memkv`, `imagecache`, `images`, `mbz` (см. граф выше). Инвалидация кэша, singleflight, запуск relay, генерация сводки и выгрузка живут в обработчиках.
4. **Инфраструктура тянет глобальную конфигурацию:** `internal/db/sqlite/sqlite.go:27` (`cfg.ConfigDir()`), `internal/catalog/associate_artists.go:66,191` и `internal/catalog/catalog.go:261` (`cfg.ArtistSeparators()`), `internal/catalog/images.go:196` (`cfg.ConfigDir()`), `internal/mbz/mbz.go:53-56` (`cfg.MusicBrainzUrl()`, `cfg.UserAgent()`, `cfg.MusicBrainzRateLimit()`), `internal/images/imagesrc.go:58-62` (настройки провайдеров в `Initialize`).
5. **`internal/utils` зависит от `internal/mbz` и `internal/models`** — утилитарный пакет знает про MusicBrainz-типы (используется в парсинге/хелперах), это ещё один «смешанный» слой.

Циклов импортов компилятор Go не допускает, но логические циклы и инверсия зависимостей присутствуют: `sqlite` → `catalog` → `db` (порт), а `catalog` и `sqlite` делят `cfg` и `utils`.

<a id="a3"></a>
### A.3. Слои «как есть»

Фактически код разбит не по слоям, а по техническим пакетам:

```text
cmd/api
  └─ engine (router + lifecycle + startup importer)
       ├─ engine/handlers  ← HTTP + бизнес-оркестрация + кэш + часть IO
       ├─ engine/middleware
       ├─ internal/importer ──► engine/handlers  (обратная связь)
       ├─ internal/catalog  ──► db, mbz, images, imagecache, cfg, memkv
       ├─ internal/export   ──► db
       ├─ internal/db
       │    └─ internal/db/sqlite ──► catalog, cfg, migrations
       ├─ internal/mbz ──► queue, cfg
       ├─ internal/images ──► queue, cfg
       └─ imagecache ──► images, cfg
```

- Доменного слоя в строгом смысле нет: `internal/models` — это структуры с JSON-тегами (`internal/models/album.go:6-10` и др.), одновременно используемые как ответы API и как результат запросов.
- Порты хранилища объявлены как набор крупных интерфейсов в `internal/db/db.go:11-138` (`ArtistStore`, `AlbumStore`, `TrackStore`, `TrackRedirectStore`, `ListenStore`, `UserStore`, `ImageStore`, `ExportStore`, `DB`). Это уже шаг к инверсии зависимостей, но интерфейсы сгруппированы по сущностям, а не по сценариям, и содержат методы с деталями SQLite/пагинации/таймфреймов.
- Транзакции и SQL-детали протекают в опции (`db.Timeframe`, `db.GetItemsOpts`, `db.Period` — `internal/db/opts.go`, `internal/db/types.go`, `internal/db/period.go`).

<a id="a4"></a>
### A.4. Точка сборки и жизненный цикл

- `cmd/api/main.go` вызывает `cfg.Load`, `logger`, `engine` (см. импорт `cmd/api`: `engine`, `log`, `os`, `strings`).
- `engine/engine.go` собирает зависимости и запускает сервер; при старте проверяет/создаёт каталог импорта (`engine/engine.go:105-111`), поднимает импорт (`engine/engine.go:240-243`, `engine/engine.go:304-350`), а также фоновые задачи (обогащение изображениями, странами и т.п. — вызовы в `engine/engine.go`, функции в `internal/catalog`).
- При старте `engine` создаёт `mbz.NewMusicBrainzClient()` (через `cfg`) и `images.Initialize(...)`; оба используют глобальное состояние/`sync.Once`.
- `engine/engine.go:304-350` — импорт файлов из `cfg.ConfigDir()/import` при старте с recover (`engine/engine.go:317`), вызываются `importer.Import*`.
- Конфигурация читается один раз через `sync.Once` (`internal/cfg/cfg.go:94-110`), логгер — тоже (`internal/logger/logger.go:14-25`). Это не позволяет подменять окружение в тестах и запускать два экземпляра с разным конфигом в одном процессе.

<a id="a5"></a>
### A.5. Модель данных и миграции

- Единственное хранилище — SQLite (`modernc.org/sqlite`), DSN с WAL, FK и `busy_timeout=5000` (`internal/db/sqlite/sqlite.go:27`). PostgreSQL явно запрещён проверкой `DATABASE_URL_ENV` (`internal/cfg/cfg.go:120-124`); флаг `sqliteEnabled` — наследие.
- Миграции goose встроены в бинарь (`db/migrations_sqlite/migrations.go`), применяются из `internal/db/sqlite/sqlite.go:38-43` (и в `NewInMemory` — `internal/db/sqlite/sqlite.go:71-76`).
- Схема (миграции 001–005):
  - Сущности: `artists`, `artist_aliases`, `releases`, `release_aliases`, `tracks`, `track_aliases`, связи `artist_releases`, `artist_tracks`.
  - Пользователи: `users` (роль `admin/user`), `api_keys` (открытый столбец `key TEXT UNIQUE`, `user_id`), `sessions` (`id` UUID, `expires_at`, `persistent`).
  - Прослушивания: `listens` с `id AUTOINCREMENT`, `track_id`, `listened_at`, `user_id`, `client`, `UNIQUE (track_id, listened_at)` (`db/migrations_sqlite/003_listen_ids.sql`). В комментарии миграции прямо сказано, что ключ не расширен до `(user_id, track_id, listened_at)` — отдельное изменение.
  - Редиректы: `track_redirects` с `target_track_id ON DELETE CASCADE` и уникальностью нормализованной тройки (`db/migrations_sqlite/004_track_redirects.sql`).
  - Страна артиста: `artists.country`, `artists.country_source` (`db/migrations_sqlite/005_artist_country.sql`).
  - Представления `artists_with_name`, `releases_with_title`, `tracks_with_title` — join с primary-алиасом; триггер `trg_delete_orphan_releases` удаляет релиз после удаления последней связи `artist_releases` (`db/migrations_sqlite/001_initial_schema.sql`, пересоздан в `002_unique_mbid.sql`).
- В `internal/db/sqlite/sqlite.go:64` для `NewInMemory` и, по комментариям в коде, в рабочем режиме используется ограничение одного соединения (`internal/db/sqlite/listen.go:66-71` прямо описывает обходы `MaxOpenConns(1)`), из-за чего любые вложенные запросы во время открытого `*sql.Rows`/транзакции опасны взаимоблокировкой (см. B.6).
- Модель данных поддерживает несколько пользователей структурно (`users`, `api_keys`, `sessions`, `listens.user_id`), но большинство запросов прослушиваний не фильтруют по `user_id` (см. B.6).

<a id="a6"></a>
### A.6. HTTP-поверхность и аутентификация

- Маршруты собраны вручную в `engine/routes.go:33-173` (~100 эндпоинтов).
- CORS настроен только для web-API и только на `GET`, `OPTIONS`, `HEAD` (`engine/routes.go:39-42`); для ListenBrainz API — отдельный CORS (`engine/routes.go:155-159`).
- Группы web API (`engine/routes.go:49-153`):
  - публичные: `/config` и логин/логаут и т.п.;
  - группа с `middleware.Authenticate(db, middleware.AuthModeLoginGate)` (`engine/routes.go:52-53`);
  - группа с `middleware.Authenticate(db, middleware.AuthModeSessionOrAPIKey)` (`engine/routes.go:104-105`).
- ListenBrainz-совместимый API `/apis/listenbrainz/1` — `AuthModeAPIKey` (`engine/routes.go:154-162`), валидация токена отдельным обработчиком.
- Режимы аутентификации перечислены в `engine/middleware/authenticate.go:27-33`; `LoginGate` пропускает запросы без пользователя, если `cfg.LoginGate()` выключен (`engine/middleware/authenticate.go:58-60`).
- Cookie сессии: `HttpOnly`, `Path: /`, `Secure: false`, `SameSite` не задан (`engine/handlers/auth.go:63-71`). Сессия скользяще продлевается на 30 дней при каждом запросе (`engine/middleware/authenticate.go:119-126`).
- Раздача фронтенда: `fileServer` использует `filepath.Join(webBuildDir, strings.TrimPrefix(r.URL.Path, path))` (`engine/routes.go:176-190`); статика и `/image/{image_id}/{filename}` (лимит тела 5 MiB, `engine/routes.go:45-47`).
- Параметры запросов парсятся общим `OptsFromRequest`/`TimeframeFromRequest` (`engine/handlers/handlers.go:19-106`), лимиты: default 100, maximum 500 (`engine/handlers/handlers.go:16-17`); часовой пояс — гигантская map в `parseTZ` (`engine/handlers/handlers.go:110-252`).
- Ответы формируются вручную: `utils.WriteJSON`/`WriteError` (`internal/utils/utils.go:308-319`), многие обработчики пишут заголовки/статусы вручную и анонимные struct'ы (например, `engine/handlers/get_listen_activity.go:119-125`).

<a id="a7"></a>
### A.7. Внешние интеграции, очередь и кэш

- MusicBrainz-клиент `internal/mbz/mbz.go`: интерфейс `MusicBrainzCaller` (`internal/mbz/mbz.go:30-38`), реализация через `queue.NewRequestQueue` (`internal/mbz/mbz.go:53-56`). Есть mock/error-caller (`internal/mbz/mock.go`).
- Провайдеры изображений (`internal/images`): глобальный `imgsrc` + `sync.Once` (`internal/images/imagesrc.go:33-34`, `Initialize` в `imagesrc.go:55`), клиенты Deezer/Subsonic/LastFM/CAA. `imagecache` скачивает и ресайзит через `bimg` (`imagecache/imagecache.go`).
- Очередь запросов `queue/queue.go`: буферизованный канал на 100 задач (`queue/queue.go:44`), `Enqueue` блокируется при заполнении (`queue/queue.go:48-54`), воркер запускает каждую задачу в отдельной горутине после `rate.Limiter.Wait` (`queue/queue.go:57-75`), `Shutdown` закрывает канал (`queue/queue.go:77-81`).
- Кэш:
  - `internal/memkv` — глобальный `Store` с TTL 10 минут и janitor'ом (`internal/memkv/memkv.go:20-36`), `DeletePrefix` (`internal/memkv/memkv.go:71-82`), `Close` закрывает канал без защиты от повторного вызова (`internal/memkv/memkv.go:115-117`).
  - статистика кэшируется в `engine/handlers/stats.go:46,123` (TTL 30 минут) и инвалидируется вручную вызовами `invalidateStatsCache()` в 10+ обработчиках (`engine/handlers/stats_cache.go:9-14`, `engine/handlers/merge.go:48,90,140`, `delete*.go`, `post_listens.go:60`, `lbz_submit_listen.go:250`).
  - слушания «сейчас играет» хранятся в том же `memkv` под ключом `"1"` (жёстко зашитый пользователь, `engine/handlers/now_playing.go:25-27`).
  - `imagecache.GetImage` создаёт локальный `singleflight.Group` на каждый вызов (`imagecache/imagecache.go:96-97`).

<a id="a8"></a>
### A.8. Глобальное состояние

| Глобал | Где | Последствия |
| --- | --- | --- |
| `globalConfig` + `sync.Once` | `internal/cfg/cfg.go:94-110` | конфиг нельзя перечитать/подменить в тестах; пакеты читают его напрямую |
| `logger` + `once` | `internal/logger/logger.go:14-25` | логгер уровня процесса |
| `memkv.Store` + `init()` | `internal/memkv/memkv.go:21-25` | общий кэш статистики/now-playing, сложно изолировать |
| `images.imgsrc` + `once` | `internal/images/imagesrc.go:33-34,55` | провайдеры картинок инициализируются один раз |
| `sfGroup` | `engine/handlers/lbz_submit_listen.go:79` | singleflight на весь процесс для submit-listen |
| `artistCountryBackfillActive` | `internal/catalog/artist_country.go:23` | HTTP-ответ (`artist_countries.go`) читает глобальный флаг фоновой задачи |
| `goose` глобальные `SetBaseFS`/`SetDialect` | `internal/db/sqlite/sqlite.go:38-42,71-76` | глобальное состояние библиотеки миграций |
| `webDir`/`webBuildDir`/`webPublicDir` | `engine/routes.go:26-30` | пути фронта относительно cwd |

<a id="a9"></a>
### A.9. Тесты

- 22 тестовых файла (`*_test.go`): `engine/engine_test.go`, `engine/import_test.go`, `engine/long_test.go` (1159 строк), обработчики (`artist_countries`, `delete`, `merge`, `redirects`, `stats_cache`), `imagecache/images_test.go`, `internal/catalog/*_test.go` (включая `submit_listen_test.go` 1053 строки, `artist_country_test.go` 396, `catalog_test.go` 381), `internal/db/period_test.go`, `internal/db/sqlite/artist_country_test.go`, `redirects_test.go`, `internal/mbz/artist_test.go`, `internal/summary/summary_test.go`, `internal/utils/utils_test.go`.
- Моки есть для MusicBrainz (`internal/mbz/mock.go`) и изображений; для БД мока нет — тесты используют `sqlite.NewInMemory()` с `MaxOpenConns(1)` (`internal/db/sqlite/sqlite.go:53-75`).
- Тесты зависят от глобальной конфигурации через `cfg.Load` (`internal/catalog/catalog_test.go:280`, `testing_init/testing_init.go` меняет cwd на корень репозитория при импорте пакета).
- `internal/summary/image.go:1` содержит закомментированный WIP-код с `//nolint:unused`.
- Запуск `./bin/golangci-lint run` дал 0 замечаний: текущий конфиг не ловит описанные ниже классы проблем (глобалы, errcheck на критичных путях, сложность и т.п.).

---

<a id="b"></a>
## B. Нарушения и риски

<a id="b1"></a>
### B.1. Сводная таблица

| ID | Severity | Проблема | Ключевые ссылки |
| --- | --- | --- | --- |
| B-01 | high | `sqlite` зависит от `catalog` — инверсия слоёв, дублирование маппинга | `internal/db/sqlite/sqlite.go:13`, `internal/catalog/images.go:180` |
| B-02 | high | Бизнес-логика в HTTP-обработчиках и импортёр, зависящий от `handlers` | `internal/importer/listenbrainz.go:16,74`, `engine/handlers/*.go` |
| B-03 | high | IDOR: удаление API-ключа без проверки владельца | `engine/handlers/apikeys.go:56-84`, `internal/db/sqlite/user.go:210-213` |
| B-04 | high | Сессионная cookie без `Secure`/`SameSite`; 30-дневное скользящее продление | `engine/handlers/auth.go:63-71`, `engine/middleware/authenticate.go:119-126` |
| B-05 | high | LBZ relay запускается до декода/аутентификации/валидации | `engine/handlers/lbz_submit_listen.go:94-111` |
| B-06 | high | Возможные deadlock'и SQLite при `MaxOpenConns(1)`: вложенные запросы в tx и незакрытые `rows` | `internal/db/sqlite/track.go:252-296`, `internal/db/sqlite/images.go:43-79`, `internal/db/sqlite/listen.go:66-71` |
| B-07 | high | Неатомарная запись сущностей (commit до сохранения алиасов) | `internal/db/sqlite/album.go:212-219`, `internal/db/sqlite/artist.go:150-169` |
| B-08 | medium/high | Утечка/искажение HTTP-ответов: заголовки до ошибок, запись после ошибки, ручная сборка JSON | `engine/handlers/export.go:15-30`, `engine/handlers/lbz_submit_listen.go:240-242,253-255`, `engine/handlers/lbz_validate.go:28-34`, `engine/handlers/get_first_activity.go:20-22`, `engine/handlers/now_playing.go:26-38`, `internal/utils/utils.go:308-311` |
| B-09 | medium/high | OOM/зависания на изображениях: нет таймаута и лимита размера скачивания/чтения | `imagecache/imagecache.go:61-76,96-120,184-190` |
| B-10 | medium | Паники в `internal/images`: индексация `[0]` без проверок длины и nil-deref после ошибки HEAD | `internal/images/imagesrc.go:82,102,117,145-153` |
| B-11 | medium | Ошибки внешних клиентов/очереди: двойная отправка в канал, отсутствие `return` на non-2xx, блокирующий `Enqueue`, гонка `Shutdown` | `internal/images/deezer.go:72-82`, `internal/images/subsonic.go:72-82`, `queue/queue.go:48-54,77-81` |
| B-12 | medium | LBZ relay: `defer Close` в цикле, повторное использование запроса с телом, запуск горутины на каждый запрос | `engine/handlers/lbz_submit_listen.go:103-104,259-323` |
| B-13 | medium | CORS не разрешает POST/PATCH/DELETE и заголовки для web API | `engine/routes.go:39-42` |
| B-14 | medium | Неконсистентная обработка ошибок БД/валидации, утечка `err.Error()` клиенту | `engine/handlers/merge.go:43-46,86-89,136`, `engine/handlers/auth.go:164-167`, `engine/handlers/get_summary.go:26` |
| B-15 | medium | Кэш статистики: ручная инвалидация, глобальный `memkv`, нет дедупликации одинаковых запросов | `engine/handlers/stats.go:46,123`, `engine/handlers/stats_cache.go:9-14`, `engine/handlers/lbz_submit_listen.go:79,232-238` |
| B-16 | medium | `imagecache.GetImage`: `singleflight.Group` локальный → дедупликации фактически нет | `imagecache/imagecache.go:96-97` |
| B-17 | medium | Мультиюзерность заявлена схемой, но не поддержана запросами; жёсткие `userID=1` | `db/migrations_sqlite/003_listen_ids.sql`, `engine/handlers/now_playing.go:25-27`, `engine/handlers/get_summary.go:26`, `internal/db/sqlite/listen.go:227-235` |
| B-18 | medium | Timezone в `GetActiveDays` не влияет на бакеты дней (UTC-нарезка), ошибки `rows.Err` не проверяются | `internal/db/sqlite/listen_activity.go:211-235` |
| B-19 | medium | Удаление сущностей: нет транзакций/проверки остатков и `ErrNotFound`; каскад может удалять историю прослушиваний | `internal/db/sqlite/album.go:316-319`, `internal/db/sqlite/artist.go:249-252`, `db/migrations_sqlite/001_initial_schema.sql` |
| B-20 | medium | N+1 запросы: генерация summary, `GetListensPaginated` (обходные структуры `listenRow`) | `internal/summary/summary.go:35-120`, `internal/db/sqlite/listen.go:66-78` |
| B-21 | medium | Параметры запросов: `limit>500` сбрасывается на 100; разбор `period` в `OptsFromRequest` — мёртвый код | `engine/handlers/handlers.go:19-75,30-32` |
| B-22 | medium | `parseTZ` — огромная map в обработчике вместо выделенного справочника/валидации, плюс дублирование парсинга query | `engine/handlers/handlers.go:110-252` |
| B-23 | low/medium | Сущности БД/модели с JSON-тегами отдаются наружу напрямую; нет DTO/валидаторов/OpenAPI | `internal/models/album.go:6-10`, `internal/db/types.go:23-41`, `engine/handlers/get_top_artists.go:29` |
| B-24 | low/medium | Статический `fileServer` собирает путь через `filepath.Join(webBuildDir, TrimPrefix(...))`, игнорируя переданный `root` | `engine/routes.go:176-190` |
| B-25 | low/medium | `utils.WriteJSON` игнорирует ошибку `Encode`; нет единого error-middleware | `internal/utils/utils.go:314-319` |
| B-26 | low/medium | Дублирование кода в `handlers`/`sqlite`: алиасы, interest, totals, парсинг LBZ (~100 строк) | `internal/catalog/submit_listen.go`, `internal/importer/listenbrainz.go`, `internal/db/sqlite/{album,artist,track}.go` |
| B-27 | low | `GetFirstListenUnix` без `QueryRowContext` (нет отмены по контексту) | `internal/db/sqlite/listen.go:227-235` |
| B-28 | low | `memkv.Close` без `sync.Once` (повторное закрытие паникует), `queue.Shutdown` закрывает канал при работающих задачах | `internal/memkv/memkv.go:115-117`, `queue/queue.go:77-81` |
| B-29 | low | WIP-код в `internal/summary/image.go` и мёртвые комментарии/заглушки | `internal/summary/image.go:1-32` |

<a id="b2"></a>
### B.2. Архитектурные нарушения границ

**B-01. `sqlite` → `catalog` (high).**
`internal/db/sqlite/sqlite.go:13` импортирует `internal/catalog`, а маппинг строк в модели вызывает `catalog.BuildImageList` в `album.go`, `artist.go`, `track.go`, `listen.go`, `search.go`, `redirects.go`, `artist_country.go` (перечислено в A.2). Это делает БД-адаптер зависимым от пакета оркестрации, который сам зависит от `db`-портов и инфраструктуры (`mbz`, `images`, `memkv`, `cfg`). Любое изменение логики каталога ломает/пересобирает слой БД. TODO в `internal/catalog/images.go:180` подтверждает, что функция должна переехать к моделям.

**B-02. Бизнес-логика в HTTP и зависимость импортёра от handlers (high).**
`internal/importer/listenbrainz.go:16,74` импортирует `engine/handlers` исключительно ради DTO `LbzSubmitListenPayload`, а в `engine/handlers/lbz_submit_listen.go` лежит бизнес-логика приёма слушаний (валидация, дедупликация, relay, invalidate). `engine/handlers` импортирует `catalog`, `export`, `summary`, `memkv`, `imagecache`, `images`, `mbz` — то есть обработчики управляют инфраструктурой напрямую. Это мешает тестировать сценарии без HTTP и переиспользовать `SubmitListen` из импортёра/CLI без копирования парсинга LBZ (~100 строк, см. B-26).

**B-24. Статика и рабочая директория (low/medium).**
`fileServer` (`engine/routes.go:176-190`) получает `root http.FileSystem`, но фактически игнорирует его и строит путь от глобального `webBuildDir` относительно cwd (`engine/routes.go:184,188`). Это ломает встраивание/тестирование с другим `workDir` и требует отдельной проверки на path traversal при нетипичных URL (см. E).

**B-08/B-14. Границы ошибок и HTTP-контракта (medium/high).**
Единого слоя преобразования ошибок нет:
- `utils.WriteError` вставляет сообщение в JSON через `fmt.Sprintf` без экранирования кавычек/переводов строк (`internal/utils/utils.go:309-311`), при этом вызывается `http.Error` (сам добавляет перевод строки и `text/plain`).
- `ExportHandler` выставляет `Content-Disposition` и `Content-Type` до проверки пользователя и до начала выгрузки (`engine/handlers/export.go:15-30`); при ошибке после старта потока клиент получает обрезанный/испорченный JSON с кодом 200. `export.ExportData` пишет потоково (`internal/export/export.go:48-118`).
- `LbzValidateTokenHandler` при неавторизованном запросе делает `w.WriteHeader(401)` и затем `utils.WriteJSON(w, 200, ...)` (`engine/handlers/lbz_validate.go:28-34`) — статус и тело противоречат друг другу, второй `WriteHeader` игнорируется.
- `FirstActivityHandler` не делает `return` после `WriteError` (`engine/handlers/get_first_activity.go:20-22`), затем пишет JSON поверх ошибки.
- `NowPlayingHandler` не делает `return` после `WriteJSON`/`WriteError` (`engine/handlers/now_playing.go:26-38`), возможна двойная запись.
- `LbzSubmitListenHandler` выставляет `Content-Type` после `WriteHeader` (`engine/handlers/lbz_submit_listen.go:240-242,253-255`) — заголовок не попадает в ответ.
- В обработчиках `merge` и др. текст внутренней ошибки уходит клиенту: `"Failed to merge artists: "+err.Error()` (`engine/handlers/merge.go:43-46`, аналогично `:86-89`, `:136`). В `UpdateUserHandler` любая ошибка стора (включая валидационную) превращается в 500 (`engine/handlers/auth.go:164-167`).

<a id="b3"></a>
### B.3. Безопасность и авторизация

**B-03. IDOR при удалении API-ключа (high).**
`DeleteApiKeyHandler` получает текущего пользователя, но передаёт в стор только `apiKeyID` (`engine/handlers/apikeys.go:56-84`). `Sqlite.DeleteApiKey` выполняет `DELETE FROM api_keys WHERE id = ?` без `user_id` (`internal/db/sqlite/user.go:210-213`). Любой аутентифицированный пользователь может удалить чужой ключ по ID. Сравните с `UpdateApiKeyLabel`, где `AND user_id = ?` присутствует (`internal/db/sqlite/user.go:202-207`).

**B-04. Атрибуты сессионной cookie (high).**
`http.SetCookie` задаёт `HttpOnly`, но `Secure: false` (`engine/handlers/auth.go:63-71`) и не задаёт `SameSite`. При работе по HTTPS за reverse proxy браузер всё равно отправит cookie по HTTP, если есть такой путь/мисконфигурация. Сессия продлевается на 30 дней при каждом запросе (`engine/middleware/authenticate.go:119-126`), а `persistent`-флаг в `sessions` при этом не пересматривается. `POST /logout` не требует аутентификации (маршрут в `engine/routes.go`; обработчик `LogoutHandler` в `engine/handlers/auth.go`).

**B-05. LBZ relay до валидации (high).**
`LbzSubmitListenHandler` читает тело, сразу запускает `go doLbzRelay(requestBytes, l)` при включённом relay и только потом декодирует JSON (`engine/handlers/lbz_submit_listen.go:94-111`). Невалидный JSON, неавторизованный пользователь (проверка `u == nil` ниже по коду) или запрос с превышением лимитов всё равно ретранслируются во внешний ListenBrainz с токеном relay. Это открытый прокси-вектор и нарушение границы доверия.

**B-05b. Публичная группа `LoginGate` (medium).**
`AuthModeLoginGate` пропускает запросы без пользователя, если `cfg.LoginGate()` выключен (`engine/middleware/authenticate.go:58-60`); в эту группу входят read-эндпоинты истории/статистики (`engine/routes.go:52-53`). Это задокументированное поведение, но оно означает, что при выключенном login gate вся история прослушиваний публична, включая данные других пользователей (см. B-17).

**B-13. CORS (medium).**
`AllowedMethods: []string{"GET", "OPTIONS", "HEAD"}` (`engine/routes.go:39-42`) и отсутствие `AllowedHeaders`: браузерный SPA с другого origin не сможет выполнять `POST/PATCH/DELETE` и передавать `Authorization`/`Content-Type`. Для встроенного фронтенда на том же origin не мешает, но для внешних клиентов/развёртываний ломает API.

**B-10. Паники в провайдерах изображений (medium).**
`imagesrc.go` обращается к `opts.Aliases[0]` / `opts.Artists[0]` без проверки длины (`internal/images/imagesrc.go:82,102,117,153`); пустой список приведёт к панике в горутине фонового обогащения. В CAA-ветке после `http.DefaultClient.Head` при ошибке логирование не прерывает выполнение и далее читается `resp.StatusCode` (nil-deref) (`internal/images/imagesrc.go:145-153`); тела HEAD-ответов не закрываются (`internal/images/imagesrc.go:130-149`).

**B-09. Неограниченные загрузки изображений (medium/high).**
`DownloadImage` использует `http.Get` без таймаута и без ограничения размера (`imagecache/imagecache.go:61-76`); `compressImage` читает весь поток в память `io.ReadAll` (`imagecache/imagecache.go:184-190`). Ошибочный/злонамеренный URL (или внешний провайдер) может привести к зависанию горутины или OOM. `replace_image.go` вызывает `resolveImage` для пользовательской загрузки — стоит проверить лимит тела на этом маршруте отдельно (E).

<a id="b5"></a>
### B.5. Конкурентность, ресурсы, таймауты

**B-06. Deadlock-риски SQLite (high).**
Из-за `MaxOpenConns(1)` (см. комментарий `internal/db/sqlite/listen.go:66-71`) любой запрос к `s.db` при открытой транзакции/строках может заблокировать сам себя:
- `UpdateTrack` открывает `tx` (`internal/db/sqlite/track.go:252-258`), а внутри вызывает методы на пуле: `s.GetTrack` (`:278`), `s.AddArtistsToTrack` (`:284`), `s.AddArtistsToAlbum` (`:290`), каждый из которых открывает своё соединение/транзакцию;
- `GetUserUploadedImageIDs` выполняет два `QueryContext` подряд без `rows.Close()` и без `rows.Err()` между ними (`internal/db/sqlite/images.go:43-79`), первая `rows` остаётся открытой до сборки второй; при одном соединении это блокировка;
- обходные решения с `listenRow` и «сначала собрать строки, потом запросы» (`internal/db/sqlite/listen.go:66-78`) подтверждают системную природу проблемы.

**B-11. Очередь, внешние клиенты и гонки (medium).**
- В `deezer.go`/`subsonic.go` при не-2xx ветке нет `return` после отправки ошибки в `done`, поэтому ниже отправляется второй результат в канал ёмкостью 1 — горутина навсегда блокируется на второй отправке (`internal/images/deezer.go:72-82`, `internal/images/subsonic.go:72-82`).
- `queue.RequestQueue.Enqueue` блокирует вызывающего при заполненном канале и не принимает `context.Context` (`queue/queue.go:48-54`); `Shutdown` закрывает канал без ожидания уже запущенных горутин и допускает гонку с `Enqueue` (`queue/queue.go:77-81`).
- В `mbz.getEntity` запрос создаётся через `http.NewRequest`, а не `NewRequestWithContext` (`internal/mbz/mbz.go:60-64`), так что отмена контекста не прерывает HTTP-вызов; ожидание результата также не select-ит по `ctx.Done()`.
- `imagecache.GetImage` создаёт `singleflight.Group` локально внутри вызова (`imagecache/imagecache.go:96-97`) — конкурирующие запросы не дедуплицируются (B-16).

**B-12. LBZ relay и ресурсы (medium).**
`doLbzRelay` запускает горутину без ограничения конкурентности на каждый запрос (`engine/handlers/lbz_submit_listen.go:103-104`). Внутри цикла `defer resp.Body.Close()` (`:277-322`), поэтому тела не закрываются до выхода из цикла (утечка соединений при ретраях). Повторный `client.Do(req)` использует один и тот же `*http.Request` после чтения ответа/тела запроса; поведение при ретраях зависит от `GetBody` и требует проверки (E). `http.Client` создаётся на каждый вызов.

**B-15/B-16. Кэширование (medium).**
- Статистика отдаётся из глобального `memkv.Store` (`engine/handlers/stats.go:46,123`), инвалидация — ручные вызовы в каждом write-обработчике (`stats_cache.go:9-14` и перечисленные места). Любой новый путь записи (например, прямой вызов catalog/store, импорт, фоновая задача) может оставить кэш устаревшим.
- При промахе нет `singleflight`: множественные одновременные запросы одинаковой статистики одновременно генерируют тяжёлый отчёт (thundering herd).
- `sfGroup` для submit-listen — глобальный (`lbz_submit_listen.go:79`), ключ строится из payload (`buildCaolescingKey`); при `shared` запросам возвращается `0` как результат (`:232-238`), а бизнес-эффект (например, дублирование/потеря отдельных слушаний при коалесцировании разных частей батча) требует проверки (E).

**B-18. `GetActiveDays` (medium).**
`internal/db/sqlite/listen_activity.go:211-235`: `tz` используется только для вычисления верхней границы `eodUnix`, а группировка идёт по `(listened_at / 86400) * 86400`, то есть по UTC-суткам; для не-UTC таймзоны число «активных дней» будет неверным. `rows.Err()` не проверяется (`:230-234`), ошибка возвращается с текстом `"GetListenStreak: %w"` (`:224`).

**B-27/B-28. Мелкие ресурсные риски (low).**
- `GetFirstListenUnix` использует `QueryRow` без контекста (`internal/db/sqlite/listen.go:227-235`).
- `memkv.Close` закрывает канал без `sync.Once` (`internal/memkv/memkv.go:115-117`); `queue.Shutdown` (`queue/queue.go:77-81`) не ждёт запущенные `go job(...)`.

<a id="b6"></a>
### B.6. Данные, транзакции и мультиюзерность

**B-07. Неатомарные сохранения (high).**
`SaveAlbum` коммитит транзакцию (`internal/db/sqlite/album.go:212`), а затем отдельным вызовом сохраняет алиасы (`:216-219`, `SaveAlbumAliases` с собственной транзакцией `:238-273`). `SaveArtist` аналогично: commit в `internal/db/sqlite/artist.go:150`, алиасы после — `:164-167` (`SaveArtistAliases` `:173-208`). При ошибке сохранения алиасов сущность уже создана, операция не откатывается, а вызывающий код получает ошибку и может повторно создать дубликат. Похожая структура у `SaveTrack`/`SaveTrackAliases` (`internal/db/sqlite/track.go:142-233`).

**B-17. Мультиюзерность заявлена, но не реализована (medium).**
Схема хранит `listens.user_id`, `sessions.user_id`, `api_keys.user_id` (`db/migrations_sqlite/001_initial_schema.sql`), но:
- уникальность прослушивания — `UNIQUE (track_id, listened_at)` без `user_id` (`003_listen_ids.sql`), два пользователя не могут иметь одинаковую запись;
- запросы статистики/ленты слушаний не фильтруют по `user_id` (в `internal/db/sqlite/listen.go` фильтр есть только у `DeleteListen`/`DeleteListenByID`, `:29-30,46,61`; `GetListensPaginated`, `GetFirstListenUnix`, `GetActiveDays`, графики и счётчики — без `user_id`);
- `NowPlayingHandler` читает ключ `"1"` (`engine/handlers/now_playing.go:25-27`), `SummaryHandler` передаёт `userId=1` (`engine/handlers/get_summary.go:26`);
- `cfgs`/экспорт привязаны к пользователю частично (`ExportData` принимает пользователя, `internal/export/export.go:48`, но данные читаются из общих таблиц).

**B-19. Удаление и каскады (medium).**
`DeleteAlbum`/`DeleteArtist` — одиночные `DELETE` без транзакции и без проверки существования/`ErrNotFound` (`internal/db/sqlite/album.go:316-319`, `internal/db/sqlite/artist.go:249-252`). По миграции `artist_releases.artist_id` — `ON DELETE CASCADE`, а триггер `trg_delete_orphan_releases` удаляет освободившийся релиз, от которого каскадно удаляются `tracks` и затем `listens` (`db/migrations_sqlite/001_initial_schema.sql`, `002_unique_mbid.sql`, `003_listen_ids.sql`). Удаление последнего артиста/релиза может стереть историю прослушиваний; вопрос намеренности — в E. Нет проверки, что операция удалила строку (0 rows → nil error), в отличие от `Get*`, которые оборачивают отсутствие в `db.ErrNotFound` (`album.go:19-68`, `artist.go:18-56`, `track.go:19-55`).

**B-20. N+1 запросы (medium).**
`summary.GenerateSummary` после получения топов в цикле делает по два отдельных запроса на каждый элемент (`internal/summary/summary.go:40-74` и далее по коду) — 30+ запросов на одну сводку при `MaxOpenConns(1)` последовательно. В `sqlite` есть обходные промежуточные структуры ради того, чтобы не держать `rows` открытыми (`internal/db/sqlite/listen.go:66-78`).

**B-21/B-22. Разбор параметров (medium).**
`OptsFromRequest`:
- при `limit > 500` сбрасывает лимит на 100 (`engine/handlers/handlers.go:30-32`), а не ограничивает до 500 — клиент, передавший 501, получает меньше данных, чем ожидает;
- разбирает `period` в локальную переменную `period` (`:41-51`), но не кладёт её в возвращаемые `GetItemsOpts.Timeframe` (используется `TimeframeFromRequest`, которая берёт сырую строку `q.Get("period")` — `:78-106`); первый разбор — мёртвый код и нормализация регистра не применяется;
- `parseTZ` содержит огромную вручную поддерживаемую map в HTTP-обработчике (`:110-252`) и читает cookie без валидации; дублирует парсинг query в каждом вызове.

**B-26. Дублирование (low/medium).**
Почти одинаковые `Save*Aliases`, `SetPrimary*Alias`, `GetAll*Aliases`, `Get*Interest`, подсчёты (`CountListens`/`CountTimeListened` в `internal/db/sqlite/counts.go:11-72` и агрегаты в `album.go`/`track.go`/`artist.go`), а также парсинг ListenBrainz-пейлоада в `engine/handlers/lbz_submit_listen.go` и `internal/importer/listenbrainz.go`.

<a id="b7"></a>
### B.7. Производительность и дублирование

- Каталогизация изображений: `imagecache` и `catalog/images.go` дублируют сборку URL/путей (`internal/catalog/images.go:196` и `imagecache/imagecache.go:232`), оба зависят от `cfg.ConfigDir()`.
- `get_top_*`/`get_listens` возвращают `internal/models` и `db`-структуры с JSON-тегами напрямую (`internal/models/album.go:6-10`, `internal/db/types.go:23-41`, `engine/handlers/get_top_artists.go:29`); изменение схемы БД/маппинга меняет публичный JSON-контракт.
- Большие функции в `engine/handlers/handlers.go` (253 строки), `lbz_submit_listen.go` (334), `engine/routes.go` (227) — высокая связность и сложность сопровождения.

<a id="b8"></a>
### B.8. Тестируемость и глобальное состояние

- Инициализация `cfg`/`logger`/`images`/`memkv` одноразовая (`sync.Once`/`init`): тесты вынуждены использовать реальные env и менять cwd (`internal/catalog/catalog_test.go:280`, `testing_init/testing_init.go`), нельзя параллельно запускать сценарии с разной конфигурацией.
- Интерфейсы `db` большие (`internal/db/db.go:11-138`), поэтому моков нет — тесты поднимают настоящий SQLite in-memory с `MaxOpenConns(1)` (`internal/db/sqlite/sqlite.go:53-75`), что маскирует/воспроизводит deadlock-поведение и замедляет тесты.
- `golangci-lint` с текущим конфигом не обнаруживает ошибок вроде игнорирования `err` (0 issues), что говорит о слабом наборе включённых линтеров.

---

<a id="c"></a>
## C. Целевая архитектура и границы

Предлагаемая схема — «луковица» с явными портами и composition root в `cmd/api`/`engine`:

```text
cmd/api (composition root: config, logger, db adapter, providers, services, router)
  │
  ├── transport/http (router + handlers + middleware + dto)
  │       └── application (use cases / services) ──► domain + ports
  ├── application
  │       ├── catalog / listen submission / catalog editing
  │       ├── stats & analytics / summary
  │       ├── auth & users & api keys
  │       ├── images & image cache orchestration
  │       └── import / export
  │       └── ports: repositories, MusicBrainz, ImageProviders, ImageStore,
  │                 Cache, Clock, FileStore, Exporter
  ├── domain (entities, value objects, domain errors, pure rules:
  │           artist parsing, listen validation, period/timeframe)
  └── adapters
          ├── sqlite repositories (models ↔ entities, migrations, tx/unit-of-work)
          ├── mbz HTTP client (queue + http client)
          ├── images providers + imagecache filesystem + image processor (libvips до этапа 7)
          ├── memkv cache adapter
          └── fs/exporter/importer readers
```

Правила зависимостей:

1. **Transport не знает адаптеров и БД.** Обработчики принимают application-сервисы/порты, декодируют DTO, валидируют вход, вызывают use case и формируют DTO ответа. Никаких `catalog`, `sqlite`, `memkv`, `mbz` в `handlers`.
2. **Application зависит только от domain и портов.** Оркестрация (`SubmitListen`, `MergeArtists`, `GenerateSummary`, `Import*`, `Export*`) живёт здесь; транзакционная граница — в use case через порт `TxManager`/`UnitOfWork` или методы репозитория с явной транзакцией.
3. **Адаптеры зависят от портов/domain, но не от transport/application.** `sqlite` реализует порты; маппинг строк в domain-сущности и вычисление URL изображений — в адаптере/domain, без вызовов `catalog`. Конфигурация передаётся в конструкторы (DSN, пути, таймауты, rate limits), а не берётся из глобального `cfg`.
4. **Модели и DTO разделены.** Persistence-модели/domain-сущности не имеют JSON-тегов транспорта; ответы API — отдельные DTO с явной версией контракта. Ошибки домена типизированы: `ErrNotFound`, `ErrConflict`, `ErrValidation`, `ErrForbidden`, `ErrUpstream`; HTTP-маппинг ошибок централизован в middleware/хелпере (JSON-экранирование через `encoding/json`).
5. **Кэш — порт с согласованной инвалидацией.** Инвалидация выполняется в application-слое (или через события домена/декоратор репозитория), а не разрозненно в обработчиках. Singleflight живёт в application/кэш-адаптере как долгоживущий объект, а не в локальной переменной функции. Ключи кэша включают пользователя/таймфрейм/фильтры; TTL и лимиты конфигурируемы.
6. **Внешние вызовы — через явные клиенты с контекстом, таймаутами и лимитами.** Очередь принимает `context.Context`, поддерживает отмену/graceful shutdown, ограничение конкурентности и повтор с пересозданием запроса/тела. Скачивание изображений ограничено по размеру и времени, тело ответа всегда закрывается, провайдеры валидируют входные слайсы.
7. **Конфигурация и логирование — явные зависимости.** Composition root создаёт `Config` (структуры с методами/полями), `Logger`, `Clock`, `DB`, провайдеров и сервисы и передаёт их по конструкторам. Глобальные `sync.Once`-синглтоны (`cfg`, `logger`, `memkv`, `images`) убираются; для тестов достаточно собрать граф с in-memory адаптерами.
8. **Явная модель ошибок и транзакций в SQLite.** Unit of work с одним соединением/транзакцией либо гарантия отсутствия вложенных запросов (все репозитории принимают `Querier`/`Tx`), консистентный `sql.ErrNoRows` → `db.ErrNotFound`, проверка `rows.Err()` и закрытие `rows` до следующего запроса. Транзакции охватывают сущность + алиасы + связи.
9. **Мультиюзерность — осознанное решение.** Либо API/статистика явно scoped по `user_id` (фильтры в репозиториях, уникальность `listens` с `user_id`, миграция), либо продукт явно объявляется single-user и лишние поля/эндпоинты убираются/документируются. Сейчас схема и запросы противоречат друг другу.
10. **Централизованный HTTP-контракт.** Единый формат ошибок, DTO, валидация query/body, явные статусы, тесты на контракт; CORS настраивается с полным набором методов/заголовков; статика — через `http.FileServer` с переданным `workDir`/`root` без ручного `filepath.Join`.

Целевые пакеты (ориентир по миграции, без обязательного переименования всех):

- `internal/domain/...` — сущности, ошибки, парсинг артистов, периоды/таймфреймы.
- `internal/application/...` — сервисы (`catalog`, `listens`, `stats`, `auth`, `images`, `importer`, `exporter`), их порты в `internal/application/ports` или рядом.
- `internal/adapters/sqlite`, `internal/adapters/mbz`, `internal/adapters/images`, `internal/adapters/cache`, `internal/adapters/fs`.
- `internal/transport/http` — `router.go`, `handlers/`, `middleware/`, `dto/`, `errors.go`.
- `internal/platform/config`, `internal/platform/logger`.
- `cmd/api/main.go` — единственная сборка.

---

<a id="d"></a>
## D. Приоритизированный план рефакторинга

Порядок выбран так, чтобы сначала закрыть риски безопасности/потери данных, затем развязать зависимости и только потом делать крупные перемещения кода. Каждый этап завершается зелёными тестами и отдельным PR/коммитом.

### Этап 0. Базовая страховка (1–2 дня)

1. Зафиксировать текущее поведение характеризационными тестами:
   - submit-listen (LBZ + REST): дубликаты, частичный батч, now-playing, ошибки валидации;
   - merge/delete/redirects и влияние каскадов на `listens`;
   - API-ключи (создание/список/удаление, включая чужой ключ как ожидаемый 403/404);
   - импорт/экспорт round-trip, summary.
2. Включить в линтер минимально полезные проверки (`errcheck`, `govet`, `staticcheck`, `bodyclose`, `rowserrcheck`, `contextcheck`, `gosec` — по возможности) и зафиксировать baseline.
3. Проверить/добавить тест на `MaxOpenConns(1)`: `UpdateTrack`, `GetUserUploadedImageIDs`, `GenerateSummary` не должны зависать.

Критерий: тесты ловят все перечисленные B-риски или явно помечают известные баги как ожидаемые.

### Этап 1. Срочные исправления безопасности и корректности (1 неделя)

1. **API-ключи:** передавать `userID` в `DeleteApiKey` и фильтровать `WHERE id = ? AND user_id = ?`; возвращать `ErrNotFound`/404 для чужого ключа; тест IDOR (`engine/handlers/apikeys.go:56-84`, `internal/db/sqlite/user.go:210-213`).
2. **Сессии/cookie:** `Secure` по конфигу/при HTTPS, `SameSite=Lax/Strict`, политика `persistent`; закрыть `POST /logout` аутентификацией или CSRF-защитой; пересмотреть 30-дневное продление (`engine/handlers/auth.go:63-71`, `engine/middleware/authenticate.go:119-126`).
3. **LBZ:** декодировать/валидировать/аутентифицировать запрос до relay; убрать безусловный relay при ошибках; ограничить число relay-горутин; переписать `doLbzRelay` с закрытием тела в каждом цикле и пересозданием запроса на ретрай; починить `WriteHeader`/`Content-Type` (`engine/handlers/lbz_submit_listen.go:94-111,240-255,259-323`).
4. **Ответы/ошибки:** убрать `return`-баги (`get_first_activity.go:20-22`, `now_playing.go:26-38`, `lbz_validate.go:28-34`), выставлять заголовки экспорта после проверки auth и начинать поток только после успешной подготовки либо документировать частичную ошибку; `WriteError` через `json.NewEncoder`; не отдавать `err.Error()` клиенту (`merge.go`); маппить валидационные ошибки `UpdateUser` в 400/409 (`auth.go:164-167`).
5. **SQLite deadlock/атомарность:** переписать `UpdateTrack` без вызовов пуловых методов внутри tx; закрывать `rows` в `GetUserUploadedImageIDs` (или объединить в один UNION/два независимых запроса с закрытием); обернуть `SaveAlbum`/`SaveArtist`/`SaveTrack` + алиасы в одну транзакцию; закрыть `rows`/проверить `rows.Err` везде.
6. **Изображения/провайдеры:** ограничить размер и время загрузки (`http.Client{Timeout}`, `io.LimitReader`), проверять длину слайсов и `resp != nil`/`err` перед `StatusCode`, закрывать `Body` у HEAD; добавить `return` после non-2xx в Deezer/Subsonic; починить `queue` (`ctx`, `Shutdown`, закрытие канала) и `memkv.Close` через `sync.Once`.
7. **CORS/статикa:** полный набор методов/заголовков для web API; `fileServer` уважает `root`/`workDir`; проверить path traversal.

Критерий: все high-пункты B (B-01/B-02 — частично, B-03–B-07, B-09) закрыты или имеют явные регрессионные тесты; высокие пункты B-08/B-10/B-11 закрыты.

### Этап 2. Разрыв циклов и инъекция зависимостей (1–2 недели)

1. Вынести `BuildImageList`/URL-логику в domain/отдельный пакет (или в адаптер), убрать `internal/db/sqlite` → `internal/catalog`; sqlite начинает зависеть только от `domain`/портов и своих мапперов (`internal/catalog/images.go:180`).
2. Вынести DTO ListenBrainz (`LbzSubmitListenPayload` и т.п.) в отдельный пакет (например, `internal/lbz` или `internal/transport/dto`), переписать `internal/importer/listenbrainz.go` на application-сервис/общий парсер; убрать зависимость importer → handlers (`internal/importer/listenbrainz.go:16,74`).
3. Ввести конфиг-структуру и передавать её в конструкторы `sqlite`, `mbz`, `images`, `imagecache`, `catalog`, `logger`; убрать прямое чтение `cfg.*` из этих пакетов (`internal/db/sqlite/sqlite.go:27`, `internal/catalog/*.go`, `internal/mbz/mbz.go:53-56`, `internal/images/imagesrc.go:58-62`). Глобальный `cfg.Load` оставить только в composition root, а тестам дать явный конструктор конфига.
4. Аналогично убрать глобальные `memkv.Store`, `images.imgsrc`/`sync.Once`, `logger`-глобал и `goose`-глобалы: создавать в composition root/адаптере; для goose использовать отдельные инстансы или изолированную обёртку.
5. Перенести `artistCountryBackfillActive` из пакетного глобала в состояние сервиса, которое передаётся в handler (`internal/catalog/artist_country.go:23`).

Критерий: `go list` показывает отсутствие импорта `catalog` из `sqlite`, `handlers` из `importer`; пакеты `db/sqlite`, `catalog`, `mbz`, `images` не читают `cfg`; тесты не меняют cwd и могут параллельно создавать граф зависимостей (кроме тестов, явно требующих FS).

### Этап 3. Выделение application-слоя (2–3 недели)

1. Ввести `internal/application` с сервисами:
   - `CatalogService` (ассоциация артистов/альбомов/треков, `SubmitListen`, merge/delete/redirects, обогащение по MBZ);
   - `StatsService`/`AnalyticsService` (сводка, топы, activity, countries, interest, кэш и инвалидация);
   - `AuthService` (пользователи, сессии, API-ключи, login gate);
   - `ImageService` (получение/загрузка/удаление/обновление изображений, кэш);
   - `ImportExportService` (импортёры/экспорт).
2. Каждый сервис принимает порты: репозитории (узкие интерфейсы по сценариям), `MusicBrainzClient`, `ImageProvider`, `ImageCache`, `Clock`, `TxManager`.
3. Обработчики становятся тонкими: только разбор/валидация запроса, вызов сервиса, сериализация DTO и ошибок. Бизнес-логика из `lbz_submit_listen.go`, `merge.go`, `replace_image.go`, `stats.go`, `get_summary.go`, `artist_countries.go` уходит в сервисы.
4. Единая инвалидация кэша: сервисы статистики и записи согласуют кэш (декоратор/события), `memkv` больше не трогается из HTTP-обработчиков. Убрать `invalidateStatsCache` из обработчиков.
5. `singleflight` для submit-listens и генерации статистики — долгоживущий компонент сервиса/кэша с корректной семантикой коалесцирования (не терять разные слушания из батча).

Критерий: в `engine/handlers` нет импортов `catalog`, `memkv`, `imagecache`, `mbz`, `summary`, `export`, `images` (кроме, возможно, DTO изображений через порт); сценарии покрыты юнит-тестами с fake-портами без HTTP и без SQLite.

### Этап 4. Репозитории, транзакции и модель данных (2–3 недели)

1. Разделить `db.DB` на узкие порты по сценариям (или оставить интерфейсы, но добавить `TxManager`/`Querier`); убрать протекание SQLite-специфичных опций в application.
2. Ввести единый `UnitOfWork`/транзакционные методы для составных операций (save artist/album/track + aliases + associations; merge; delete; import batch). Убедиться, что внутри tx не вызываются методы пула.
3. Консистентная ошибка `ErrNotFound` (включая delete/update), `ErrConflict` (уникальные MBID/алиасы), проверка `RowsAffected`; закрытие `rows` и `rows.Err` во всех методах; `QueryRowContext` везде.
4. Решить вопрос мультиюзерности (см. E) и привести схему/запросы в соответствие: фильтры `user_id`, уникальность `listens` (миграция), scoped API-ключи/сессии/экспорт; либо явно удалить/задокументировать multi-user-поля.
5. Устранить N+1: батчевые запросы для summary/списков/топов (агрегаты одним запросом, `IN (...)`/CTE); отдельно оценить необходимость `MaxOpenConns(1)` и WAL-режима под нагрузкой, но не полагаться на одно соединение как на архитектурный обход.
6. Исправить `GetActiveDays` (группировка с учётом `tz`, проверка `rows.Err`), `OptsFromRequest` (клампинг лимита, единая нормализация `period`/timeframe), вынести `parseTZ` в конфигурируемый справочник/валидатор.

Критерий: нет вложенных запросов в tx; все ошибки БД типизированы; тесты на deadlock и мультиюзерный сценарий зелёные; summary выполняется фиксированным числом запросов.

### Этап 5. HTTP-слой и контракт (1–2 недели)

1. Ввести DTO пакета `transport/http/dto` (запросы/ответы) и мапперы из domain; прекратить отдавать `internal/models`/`db`-структуры напрямую.
2. Централизованный error middleware/хелпер: типизированные ошибки → статус/JSON; единый формат `{"error": ...}`; запрет утечки внутренних ошибок; корректный порядок заголовков/статусов; проверка ошибок записи.
3. Валидация query/body (лимиты, пагинация, ID, timezone) с едиными 400-ответами; убрать копипасту в обработчиках.
4. Привести CORS и auth-группы в порядок; задокументировать маршруты (OpenAPI или таблица) и контрактные тесты.
5. Починить статический сервер (использовать `root`, корректные пути/кэш-заголовки, защита от traversal).

Критерий: контрактные тесты по HTTP покрывают happy path + ошибки; в обработчиках нет ручной сборки JSON-ошибок и логики заголовков экспорта.

### Этап 6. Внешние интеграции, очередь и cleanup (1 неделя)

1. Единый HTTP-клиент/транспорт с таймаутами, `User-Agent`, лимитами тела; `NewRequestWithContext` везде; retry с пересозданием запроса и закрытием тела; context-aware очередь с ограничением конкурентности и graceful shutdown.
2. Провайдеры изображений: валидация опций, контекстные HEAD/GET, закрытие тел, лимиты размера/пикселей, единый интерфейс и ошибки.
3. Удалить мёртвый код (`internal/summary/image.go`), дублирование парсинга LBZ/алиасов/interest/counts, устаревшие env-флаги (`sqliteEnabled`).
4. Обновить/расширить тесты: fake-порты для сервисов, параллельные тесты, контрактные и интеграционные сценарии; поднять линтеры и зафиксировать правила в CI.

Критерий: внешние вызовы не блокируют shutdown, нет утечек тел/горутин, дублирование устранено, CI зелёный с расширенными проверками.

### Этап 7. Отказ от CGO/bimg/libvips (2–4 дня после PoC)

CGO в проекте нужен только из-за `bimg`/libvips в `imagecache/imagecache.go:17,184-215` (SQLite — `modernc.org/sqlite`, чистый Go; `go mod why github.com/h2non/bimg` указывает на `imagecache`). Освобождение от него упрощает сборку, CI, Docker и тесты; делать после стабилизации imagecache/провайдеров (этап 6).

1. Зафиксировать тестами/бенчмарками поведение `compressImage`/`GetImage`/`DownloadImage`: размеры `64/128/300/640/1000` и source `1200`, квадратный кроп, качество, `StripMetadata`, формат/MIME, обработка ошибок.
2. PoC замены за интерфейсом `ImageProcessor`: декод JPEG/PNG/GIF и WebP через `golang.org/x/image/webp`, размеры через `image.DecodeConfig`, ресайз/кроп через `golang.org/x/image/draw` или `disintegration/imaging`/`bild`. Отдельно решить кодирование WebP (проверенный pure-Go энкодер) или перейти на JPEG/PNG.
3. При смене формата обновить зашитые `.webp` в `internal/catalog/images.go:186-190`, MIME/путь кэша в `imagecache`, предусмотреть миграцию/перегенерацию существующего кэша (старые `source.webp` декодируются через `x/image/webp`) и проверить `Content-Type`/фронт.
4. Убрать `bimg` из `go.mod` (`go mod tidy`), удалить CGO-обвязку: `CGO_ENABLED=1`/`CGO_CFLAGS` и `build/cgo` в `Makefile`, `libvips-dev`/`libvips42`/`pkg-config` в `Dockerfile`, `.github/workflows/ci.yml`, `scripts/doctor.sh` и документации; проверить `CGO_ENABLED=0 make check`, сборку и статичность бинарника (`ldd`).
5. Если PoC показывает неприемлемое качество/скорость/поддержку форматов — явно зафиксировать отказ от этапа и оставить libvips.

Критерий: `go mod why github.com/h2non/bimg` пуст; `CGO_ENABLED=0` build/test/CI зелёные; Makefile/CI/Docker/doctor не требуют libvips; тесты imagecache/handler и бенчмарк подтверждают паритет; URL и кэш согласованы.

---

<a id="e"></a>
## E. Что проверить и уточнить

1. **Мультиюзерность:** планируется ли полноценная поддержка нескольких пользователей или проект остаётся single-user? От этого зависит, нужна ли миграция уникальности `listens` на `(user_id, track_id, listened_at)` и массовая фильтрация по `user_id` во всех запросах/кэшах/экспорте. Сейчас `user_id` частично пишется, но почти нигде не фильтруется (`db/migrations_sqlite/003_listen_ids.sql`, `internal/db/sqlite/listen.go`, `engine/handlers/now_playing.go:25-27`, `engine/handlers/get_summary.go:26`).
2. **Секреты и развёртывание:** хранятся ли API-ключи в открытом виде в `api_keys.key` (`db/migrations_sqlite/001_initial_schema.sql`) или хешируются в коде сохранения? Нужен ли `Secure` cookie всегда (HTTPS-only) или конфигурируемо; есть ли reverse proxy/TLS-терминация, влияющая на `SameSite`/`Secure`?
3. **Назначение `LoginGate`:** осознанно ли публичные read-эндпоинты истории/статистики при выключенном gate? Должны ли они фильтроваться по текущему пользователю?
4. **LBZ relay:** действительно ли relay должен выполняться до аутентификации/валидации? Нужно ли ретранслировать все запросы или только валидные/успешно принятые? Проверить поведение повторного `client.Do(req)` с уже прочитанным телом (есть ли фактическая потеря тела на ретрае) и требуемую политику ретраев/таймаутов.
5. **Семантика дедупликации submit-listen:** `singleflight` с ключом по payload возвращает `0` для shared-вызовов (`engine/handlers/lbz_submit_listen.go:232-238`); нужно подтвердить, что при батчах это не приводит к потере/некорректной обработке отдельных прослушиваний и что `now-playing` не искажает результат.
6. **Каскады удаления:** намерено ли удаление артиста/релиза/трека удаляет связанные `tracks` и `listens` через триггер `trg_delete_orphan_releases` и FK `ON DELETE CASCADE`? Нужна ли защита истории прослушиваний/soft-delete? Проверить `502` и `PurgeAllData` (`internal/db/sqlite/sqlite.go:279-298`).
7. **Триггер и каскад:** `PurgeAllData` удаляет `listens/tracks/releases/artists` — подтвердить, что очищаются все связанные таблицы (`track_redirects`, алиасы, связи) и что `artist_releases`-триггер не создаёт неожиданных побочных эффектов.
8. **Импорт и кэш:** импорт запускается только при старте (`engine/engine.go:304-350`) или возможен в рантайме? Если только при старте, влияние на `stats`-кэш минимально; если появится runtime-импорт — нужна явная инвалидация/сброс.
9. **Ограничения загрузки изображений:** проверить лимит тела/размера для `PUT/POST` изображения (`engine/handlers/replace_image.go`, `resolveImage` читает 512 байт для MIME, но не ограничивает остальной поток) и для `/image/{image_id}/{filename}` (там есть `RequestSize(5<<20)` для GET, но не для загрузки).
10. **Статика и cwd:** как деплой задаёт `workDir`/`webDir`? Должен ли `fileServer` работать при другом cwd и содержать ли защиту от `..` в URL (проверить `engine/routes.go:176-190`)?
11. **SQLite-режим:** нужен ли `MaxOpenConns(1)` постоянно или это обход багов? Планируется ли возврат Postgres или поддержка других СУБД (сейчас `DATABASE_URL_ENV` запрещён, `cfg.go:120-124`)?
12. **Тесты и моки:** допустимо ли ввести тестовые fake-репозитории и объект `Config` в конструкторах, или требуется сохранить совместимость с текущими интеграционными тестами через `NewInMemory`? Нужны ли тесты на path traversal/CORS/HTTP-контракт в CI?
13. **Формат изображений после отказа от libvips:** какой формат готовы отдавать — WebP через проверенный pure-Go энкодер или JPEG/PNG с миграцией URL/кэша? Есть ли требования к качеству/скорости/размеру файлов и допустима ли перегенерация кэша?
