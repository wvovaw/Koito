# 04. Стратегия тестирования backend (Go)

- Дата: 2026-12-19
- Ревизия: `6638864` (`ci: publish the docker image only on a version tag`), рабочее дерево чистое
- Предмет: инвентаризация существующих Go-тестов Koito, критические пробелы и план покрытия
- Ограничения исследования: исходный код не изменялся, зависимости не устанавливались, деструктивные команды не запускались; создан только этот документ

## Оглавление

1. [Методика и результаты запусков](#1-методика-и-результаты-запусков)
2. [Инвентаризация существующих тестов](#2-инвентаризация-существующих-тестов)
3. [Критические пробелы](#3-критические-пробелы)
4. [Стратегия тестирования](#4-стратегия-тестирования)
5. [Приоритизированный список первых тестов](#5-приоритизированный-список-первых-тестов)
6. [Рекомендации по тестируемости и рефакторингу](#6-рекомендации-по-тестируемости-и-рефакторингу)
7. [Приложение: покрытие маршрутов и функций](#7-приложение-покрытие-маршрутов-и-функций)

## 1. Методика и результаты запусков

Окружение: `go version go1.27.5-X:nodwarf5 linux/amd64`, `go.mod` объявляет `go 1.25.0` (`go.mod:3`). CGO обязателен для `bimg`/`libvips` в `imagecache`, поэтому запуск выполнялся с `CGO_ENABLED=1`.

Запущенные команды:

```bash
CGO_ENABLED=1 go test -count=1 -timeout 120s ./...
CGO_ENABLED=1 go test -cover ./...
```

Результат `go test ./...`: **все существующие тесты проходят**, падений и ошибок компиляции нет. В `imagecache` тесты не запускаются, потому что файл тестов полностью закомментирован (`imagecache/images_test.go:3-60`), в `internal/summary` тестовая функция фактически пуста (`internal/summary/summary_test.go:9-84`).

### 1.1. Покрытие по пакетам (`go test -cover ./...`)

| Пакет | Покрытие statements | Комментарий |
| --- | ---: | --- |
| `engine` | 66.9% | Интеграционный `TestMain` + `long_test.go` + `import_test.go` |
| `engine/handlers` | 12.0% | 5 тестовых файлов, покрыта малая часть HTTP-обработчиков |
| `engine/middleware` | 0.0% | Своих тестов нет; опосредованно работает в `engine` |
| `internal/catalog` | 61.7% | Основной объём тестов backend, `SubmitListen` и страны артистов |
| `internal/db/sqlite` | 13.5% | Только redirects и artist_country |
| `internal/mbz` | 41.9% | `GetArtist`, `SearchArtists`, парсинг стран и алиасов |
| `internal/db` | 1.1% | Один тривиальный тест `Period.IsZero`, остальное закомментировано |
| `internal/utils` | 15.7% | 3 теста строковых хелперов из ~25 функций |
| `internal/summary` | 0.0% | `TestGenerateSummary` пуст, `TestMain` некорректен |
| `imagecache` | 0.0% | `[no tests to run]`, весь файл тестов закомментирован |
| `internal/cfg` | 0.0% | Нет тестов |
| `internal/export` | 0.0% | Нет тестов |
| `internal/images` | 0.0% | Нет тестов; моки `MockFinder`/`ErrorFinder` не используются |
| `internal/importer` | 0.0% | Нет прямых тестов; покрыт через `engine/import_test.go` |
| `internal/logger` | 0.0% | Нет тестов |
| `internal/memkv` | 0.0% | Нет тестов |
| `queue` | 0.0% | Нет тестов |
| `cmd/api` | 0.0% | Нет тестов |
| `db/migrations_sqlite` | нет тестов | Только `//go:embed *.sql` (`db/migrations_sqlite/migrations.go`) |
| `internal/models`, `testing_init` | нет тестов | — |

**Важная оговорка к цифрам.** `go test -cover ./...` без `-coverpkg` измеряет только statements самого тестируемого пакета. Поэтому `internal/importer`, `internal/export`, `internal/cfg`, `internal/middleware`, `internal/memkv` показывают 0%, хотя часть их кода исполняется интеграционными тестами `engine` (например, импортёры вызываются из `engine/import_test.go:34,55,92`). Фактическое кросс-пакетное покрытие выше, но для точной картины нужен `-coverpkg=./...` (в этой инвентаризации не применялся, чтобы не создавать профиль покрытия в репозитории). Аналогично высокий процент `engine` (66.9%) — это в основном исполнение `engine.Run`/`routers` в `TestMain`, а не качество проверок.

### 1.2. Прочее

- `make go.test` использует `CGO_ENABLED=1 go test -timeout 60s ./...` (см. `Makefile`); `-race`, `-coverpkg`, fuzz и бенчмарки в таргетах отсутствуют.
- Активен только SQLite (`modernc.org/sqlite` + goose, `internal/db/sqlite/sqlite.go:10,26-81`). Упоминания `dockertest` и PostgreSQL есть только в закомментированных блоках (`engine/engine_test.go:63-79`, `internal/catalog/catalog_test.go:266-336`) и в фиктивном env `summary_test.go:20-21`. Конфиг прямо запрещает `KOITO_DATABASE_URL` (`internal/cfg/cfg.go:118-124`). Поднимать Postgres/dockertest для текущего кода не нужно.
- Все файлы тестов (21): `engine/engine_test.go`, `engine/import_test.go`, `engine/long_test.go`, `engine/handlers/{artist_countries,delete,merge,redirects,stats_cache}_test.go`, `imagecache/images_test.go`, `internal/catalog/{artist_country_internal,artist_country,catalog,duration,redirect,submit_listen}_test.go`, `internal/db/period_test.go`, `internal/db/sqlite/{artist_country,redirects}_test.go`, `internal/mbz/artist_test.go`, `internal/summary/summary_test.go`, `internal/utils/utils_test.go`.

## 2. Инвентаризация существующих тестов

### 2.1. Используемые паттерны

| Паттерн | Где | Что даёт | Ограничения |
| --- | --- | --- | --- |
| `testify/require` и `assert` | Почти все тесты | Читаемые проверки и остановка при setup-ошибке | — |
| `httptest` + `chi.NewRouter` + прямой вызов `handlers.*` | `engine/handlers/*_test.go` | Быстрые контрактные тесты HTTP-обработчиков; контекст пользователя подставляется вручную (`delete_test.go:18-21`) | Проверяется только малая часть маршрутов |
| In-memory SQLite с goose-миграциями | `sqlite.NewInMemory()` (`internal/db/sqlite/sqlite.go:50-81`), `newTestDB()` (`internal/catalog/catalog_test.go:250`), `newRedirectTestDB` (`internal/db/sqlite/redirects_test.go:14`) | Настоящие SQL-запросы и миграции без внешней БД; изоляция через уникальный URI | Медленнее чистых unit-тестов; `NewInMemory` зависит от `cfg` |
| SQL-seam'ы `Exec`, `RowExists`, `Count`, `QueryRow` | `internal/db/sqlite/sqlite.go:83-104` | Быстрая подготовка данных и прямые assertions в БД | Не входят в интерфейс `db.DB`, утекают детали схемы в тесты |
| Полный сервер в `TestMain` | `engine/engine_test.go:62-134` | `engine.Run` + реальный HTTP по случайному порту + вторая SQLite-соединение к тому же файлу | Дорого, зависит от `cfg.Load`, состояние общее на пакет, нельзя параллелить сценарии |
| Общие глобалы `session`, `apikey`, `sync.Once` | `engine/long_test.go:29-32,34+` | Экономит логин между тестами | Тесты зависят от порядка запуска и делят состояние; `-shuffle`/параллель опасны |
| Моки MBZ `MbzMockCaller` / `MbzErrorCaller` | `internal/mbz/mock.go`, `catalog_test.go`, `import_test.go` | Детерминированные ответы MusicBrainz и сценарии недоступности | `MbzMockCaller` покрывает не все методы; `GetRelease`/`GetTrack` и ошибки частично |
| Фикстуры импорта в `testdata` | `engine/testdata/*` (`import_test.go:26-33,47-53,73-79,114-120`) | Реальные форматы Maloja/Spotify/LastFM/ListenBrainz/Koito | Нет тестов битых/пустых файлов и окна импорта |
| Закомментированные/мёртвые тесты | `imagecache/images_test.go:3-60`, `internal/summary/summary_test.go:9-84`, `engine/long_test.go:613-628`, `internal/db/period_test.go:11-18`, `engine/engine_test.go:63-79`, `catalog_test.go:266-336` | — | Создают ложное ощущение покрытия (файл есть, тестов нет) |

### 2.2. Матрица `пакет/область → существующие тесты → пробелы → приоритет`

Приоритеты: **P0** — блокирующие/security-риски и полное отсутствие проверок критичного контракта; **P1** — важные пользовательские сценарии и ошибки; **P2** — краевые случаи, инфраструктура и расширение покрытия.

| Пакет / область | Существующие тесты | Пробелы | Приоритет |
| --- | --- | --- | --- |
| `engine` (интеграция) | `TestMain` (`engine_test.go:62`), `long_test.go`: getters, merge (+conflicts), aliases/search, stats, auth, delete listen, replace image, primary, update track artists, manual listen, now-playing; `import_test.go`: все импортёры | `TestListenActivity` закомментирован (`long_test.go:613-628`); нет health/ready 503, `/config`, `/export`, `/data`, `/summary`, `/first-activity`, `/listen-activity`, CRUD алиасов/артистов альбомов/треков, PATCH-эндпоинтов, rate limit; глобальное состояние и порядок тестов; много `t.Log` и слабых `assert.Contains` | P1 |
| `engine/handlers` | `delete_test.go` (user-scoping удаления), `merge_test.go` (конфликты), `redirects_test.go` (CRUD/merge redirect), `stats_cache_test.go` (инвалидация кэша), `artist_countries_test.go` (4 теста) | Большинство обработчиков без прямых тестов; валидация JSON/ID/query, коды 400/401/404/500, ошибки store, pagination/timeframe/tz, PATCH artist/album/track, CRUD алиасов и артистов альбома/трека, export, purge, image handlers, summary, first-activity, listen-activity; `OptsFromRequest`/`parseTZ`/`processActivity` не тестируются | P0/P1 |
| `engine/middleware` | Своих тестов нет; косвенно в `engine/long_test.go:462-506,630+` | Все 4 режима `Authenticate` (`authenticate.go:36-87`): cookie отсутствует/битый UUID/просрочен, API key без заголовка/неверная схема/неизвестный токен, `SessionOrAPIKey`, `LoginGate` вкл/выкл, ошибки store, refresh сессии, контекст пользователя | P0 |
| `engine/routes.go` | Косвенно все маршруты через `long_test`; `TestLoginGate` | Нет тестов таблицы маршрутов и middleware: rate limit `/login` (`routes.go:84-94`), CORS, `RequestSize` 5 MiB, health 503/200 (`routes.go:96-102`), статика/SPA fallback | P1 |
| `internal/db/sqlite` | `redirects_test.go` (4 теста), `artist_country_test.go` (8 тестов) | Пользователи, пароли, сессии, API-ключи (включая ownership `DeleteApiKey`), listens CRUD/пагинация/фильтры, artists/albums/tracks CRUD и merge, search, top/paginated, listen activity/streaks/active days, interest, export page, `PurgeAllData`, транзакции/откаты, миграции 001–005 на существующих данных; `validateUsername`/`validateAndNormalizePassword` | P0/P1 |
| `internal/db` (периоды) | `period_test.go`: `TestPeriodUnset` (1 assert) | `ListenActivityOptsToTimes` закомментирован (`period_test.go:11-18`); `TimeframeToTimeRange`, `OptsFromRequest`/`TimeframeFromRequest`/`parseTZ` (`handlers.go:19-223`), границы периодов, DST/таймзоны | P1 |
| `internal/catalog` | `submit_listen_test.go` (18 тестов), `artist_country_test.go` (7), `duration_test.go`, `redirect_test.go`, `catalog_test.go` (`ParseArtists`) | `PruneOrphanedImages`, `FetchMissingArtistImages`, `FetchMissingAlbumImages`, `BuildImageList`, `MigrateImageCache` (`images.go:23-235`); `SkipCacheImage`, `IsNowPlaying`/memkv; ошибки store/откат `SubmitListen`; негативные ветки ассоциаций; большинство `Get*Paginated`; `ParseArtists` только один набор | P1/P2 |
| `internal/importer` | Прямых нет; через `engine/import_test.go` (8 сценариев) | Битый JSON, отсутствующий файл, пустой файл, окно импорта `inImportTimeWindow` (`importer.go:34-46`), `finishImport` и перемещение файлов, throttle, частичный импорт, дубликаты, ownership | P1 |
| `internal/export` | Прямых нет; вероятно косвенно не покрыт | `ExportData` (`export.go:48-123`): пустой экспорт, пагинация >1000, курсор `ListenedAt`/`TrackID`, ошибки записи и БД, валидность JSON, round-trip с `ImportKoitoFile`; `ExportHandler` | P1 |
| `imagecache` | Тесты закомментированы (`images_test.go:3-60`) | `DownloadImage` (HTTP-статусы, не-image, таймаут), `SaveImage`, `GetImage` (генерация размеров), `ParseImageSize`, `DeleteImage`, `ForEachCachedImageID`, `BuildImagePath`; зависимость от `cfg.ConfigDir()` | P1 |
| `engine/handlers` (изображения) | Косвенно `TestArtistReplaceImage`/`TestAlbumReplaceImage` (`long_test.go:844-917`) — happy path | `resolveImage` (URL/файл/невалидный/не-изображение/ошибка скачивания), `Replace*ImageHandler` ошибки, `ImageHandler` (`image_handler.go:19-93`): невалидный UUID, отсутствие в кэше, redownload, 404/500, default SVG (`image_handler.go:95-116`) | P1 |
| `internal/mbz` | `artist_test.go`: `CountryCode`, `PrimaryAliases`, `GetArtist`, `SearchArtists` | `GetReleaseGroup`, `GetRelease`, `GetTrack`, `GetReleaseTitles`, не-2xx/битый JSON, `queue` (rate limit, shutdown, context) | P2 |
| `queue` | Нет | `NewRequestQueue`, `Enqueue`, `Shutdown`, ограничение rps/burst, отмена контекста, гонки | P2 |
| `internal/cfg` | Нет | `Load`/`loadConfig` (`cfg.go:94+`): env-парсинг, дефолты, запрет `DATABASE_URL` (`cfg.go:118-124`), валидация MusicBrainz rate limit (`cfg.go:141-143`), relay, import window, throttle, TZ, allowed origins/hosts, login gate; глобальный `sync.Once` мешает тестам | P1/P2 |
| `internal/images` | Нет; `MockFinder`/`ErrorFinder` не используются | `Initialize` на `sync.Once` (`imagesrc.go:33,51-69`), выбор провайдера, ошибки провайдеров, `ValidateImageURL`, отсутствие провайдеров | P2 |
| `internal/summary` | Файл есть, но тест пуст (`summary_test.go:9-84`) | `GenerateSummary` (`summary.go:35-148`): агрегаты, таймфреймы, пустой набор, ошибки store; `GenerateImage` (`image.go`); `SummaryHandler` | P1/P2 |
| `internal/memkv` | Нет | `Set`/`Get` TTL, истечение, `DeletePrefix`, `Close`/janitor, конкурентный доступ | P2 |
| `internal/utils` | 3 теста (`utils_test.go:11-50`) | `ParseIDParam`, `DecodeBody` (битый/пустой/лишние поля/размер), `NormalizeName`, `DateRange`, `GenerateRandomString`, `ParseUUIDSlice`, `Flatten*`, `MoveFirstMatchToFront`, `ParseBool`, `WriteJSON/WriteError` | P1 |
| `cmd/api`, `engine.ResetPassword` | Нет | `readEnvOrFile` (`cmd/api/main.go:34-52`), `ResetPassword` (`engine/reset_password.go:12-42`): нет админа, ошибка БД, генерация и обновление пароля | P2 |
| `db/migrations_sqlite` | Нет прямых | Миграции 001–005 только как часть `NewInMemory`; нет проверки уникальности MBID, listen IDs, redirect-таблицы, `artist_country`, обновления существующей БД | P1 |
| `internal/logger`, `internal/models` | Нет | Логгер/контекст; модели содержат в основном теги и простые методы | P2 |

## 3. Критические пробелы

### 3.1. Аутентификация, сессии и API-ключи (P0)

1. **Нет ни одного теста middleware.** `Authenticate` (`engine/middleware/authenticate.go:36-87`) реализует 4 режима, а `validateSession` (`:89-128`) и `validateAPIKey` (`:130-159`) — разбор cookie `koito_session`, UUID, refresh сессии на 30 дней, заголовок `Authorization: Token ...`. Не проверены:
   - отсутствие/битый UUID cookie → 401;
   - неизвестная сессия → 401; ошибка БД → 401 (а не 500);
   - `RefreshSession` при каждом запросе;
   - ключ без заголовка (`nil, nil`), неверная схема, несуществующий токен;
   - `AuthModeSessionOrAPIKey` (fallback с cookie на ключ);
   - `AuthModeLoginGate` при `LoginGate()==true/false`;
   - проброс `UserContextKey` вниз по цепочке.
2. **Риск удаления чужого API-ключа.** `DeleteApiKeyHandler` извлекает `user` из контекста, но вызывает `store.DeleteApiKey(ctx, apiKeyID)` без `user.ID` (`engine/handlers/apikeys.go:56-84`, вызов на `:75`). В SQLite `DeleteApiKey` выполняет `DELETE FROM api_keys WHERE id = ?` без `user_id` (`internal/db/sqlite/user.go:210-213`), тогда как `UpdateApiKeyLabel` и `GetApiKeysByUserID` user-scoped (`user.go:183-208`). Любой аутентифицированный пользователь может удалить ключ другого пользователя, зная/перебирая ID. Нужен тест, воспроизводящий это (он должен стать красным), и исправление контракта на `DeleteApiKey(ctx, userID, id)` с `AND user_id = ?`. Сейчас многопользовательскость в схеме есть (`users` + `user_id` в `listens`/`api_keys`), а `TestDeleteListenHandlers` уже демонстрирует правильный паттерн ownership-теста (`engine/handlers/delete_test.go:61-96`).
3. **Auth-сценарии не проверены на уровне HTTP.** `TestAuth` (`engine/long_test.go:630-753`) и `TestLoginGate` (`:462-506`) покрывают только часть позитивных сценариев. Нет тестов: неверного пароля, отсутствующих полей, `RememberMe` (атрибуты/срок cookie), `Logout` с невалидной/чужой сессией, `UpdateUserHandler` (пустые поля, неверный старый пароль, ошибка БД), `GenerateApiKeyHandler` (пустой label, 401), `GetApiKeysHandler` (только свои ключи), `UpdateApiKeyLabelHandler` (чужой ключ), `DeleteApiKeyHandler` (см. выше), истечения сессии, rate limit на `/login` (`engine/routes.go:84-94`, 10 запросов/мин).
4. **Сброс пароля.** `engine.ResetPassword` (`engine/reset_password.go:12-42`) не покрыт: отсутствие админа, ошибка `UpdateUser`, генерация нового пароля и последующий логин с ним.
5. **Валидация пользователя.** `validateUsername` и `validateAndNormalizePassword` (`internal/db/sqlite/user.go:28-49`) не тестируются: длина в рунах, недопустимые символы, обрезка пароля >128, минимальная длина 8, хеширование bcrypt.

### 3.2. HTTP-обработчики: валидация и контракт (P0/P1)

Прямые тесты есть только для 5 областей: удаление listens (`delete_test.go`), конфликты merge (`merge_test.go`), redirects (`redirects_test.go`), инвалидация stats-кэша (`stats_cache_test.go`), страны артистов (`artist_countries_test.go`). Остальные обработчики либо не покрыты, либо проверяются только косвенно через сценарий в `long_test.go` без краевых случаев.

| Область / маршруты | Где код | Что не проверено |
| --- | --- | --- |
| `GET /config`, `GET /health` | `routes.go:50,96-102`, `server_cfg.go` | Ответ конфига; health 503 пока `ready=false`, 200 после; заголовки |
| `GET /artist/{id}`, `/aliases`, `/interest`; album/track аналоги | `routes.go:54-66`, `get_artist.go`, `get_album.go`, `get_track.go` | Невалидный ID, не найдено, ошибки БД, пагинация interest, пустые алиасы |
| `POST /artist/{id}/aliases`, `/album/{id}/aliases`, `/track/{id}/aliases`, `DELETE .../aliases`, `PATCH .../aliases/primary` | `post_artist.go`, `post_album.go`, `post_track.go`, `delete_artist.go`, `delete_album.go`, `delete_track.go`, `patch_artist.go` | Все ветки валидации и ошибок; частично затронуты в `TestAliasesAndSearch`/`TestSetPrimaryArtist` |
| `PATCH /artist/{id}`, `/album/{id}`, `/track/{id}` | `patch_artist.go`, `patch_album.go`, `patch_track.go` | Обновление MBID/various artists, невалидный UUID, пустое тело, 404, ошибки БД |
| `PATCH /album/{id}/artists/{artist_id}`, `PATCH/DELETE /track/{id}/artists...`, `AddTrackArtistsHandler`, `DeleteTrackArtistHandler` | `patch_album.go`, `post_track.go`, `delete_track.go` | Все ошибки и ownership/привязка; happy path частично в `TestSetPrimaryArtist`/`TestUpdateArtists_Track` |
| `POST /listens` | `post_listens.go:13-63` | 401 без пользователя, битый JSON, отсутствие `track_id`/`unix`, будущее время, ошибка `SaveListen`, клиент по умолчанию; success/будущее проверены косвенно |
| `DELETE /listens/{id}`, `DELETE /listens` | `delete.go` | Покрыты `delete_test.go`; нет ошибок `ParseIDParam` для legacy `track_id`/`unix`? (частично есть invalid id) и нечислового `track_id`/`unix` |
| `GET /listen-activity` | `get_listen_activity.go` | Весь обработчик и чистые функции `processActivity`/`normalizeToStep`/`addStep` (`:130-190`); начальный `TestListenActivity` закомментирован из-за флейка около полуночи (`long_test.go:613-628`); не проверены `month`/`year`/`range`/`artist_id`/`album_id`/`track_id`/`step`, ошибки парсинга, ошибки store для activity и streak, tz=UTC fallback |
| `GET /first-activity` | `get_first_activity.go` | Нет тестов |
| `GET /summary`, `SummaryHandler` | `internal/summary`, `get_summary.go` | Нет тестов |
| `GET /export` | `export.go`, `internal/export/export.go` | Нет тестов; `Content-Disposition`, ошибка `ExportData` после начала записи, 401 |
| `DELETE /data` | `delete.go` (`PurgeAllDataHandler`) | Нет тестов; очистка, инвалидация кэша, ошибки БД |
| `PATCH /artist/{id}/image`, `PATCH /album/{id}/image` | `replace_image.go` | Только happy path интеграционно (`long_test.go:844-917`); нет невалидного URL, не-изображения, ошибки скачивания, ошибки `Update*`, ошибки удаления старого файла, `resolveImage` upload-ветки |
| `GET /image/{image_id}/{filename}` | `image_handler.go` | Невалидный UUID → 404; отсутствие в кэше → redownload; `GetImageSource` `ErrNotFound`/ошибка; ошибка `DownloadImage` → default SVG или 404 для неверного размера; `defaultSVG` |
| `POST /submit-listens`, `GET /validate-token` | `lbz_submit_listen.go`, `lbz_validate.go` | Валидация запроса: пустой payload, >1000, >1 non-import, отсутствие `artist_name`/`track_name`, невалидный UUID, `playing_now`, singleflight, relay (`doLbzRelay`), ошибки каталога; валидация токена покрыта `TestValidateToken` (`long_test.go:398-430`) |
| `OptsFromRequest`, `TimeframeFromRequest`, `parseTZ` | `handlers.go:19-223` | Нет unit-тестов: `limit>500` сбрасывается на 100, а не ограничивается 500 (`handlers.go:30-33`) — поведение стоит зафиксировать тестом/спецификацией; `page<1`, period, month/year/week/from/to, неизвестная TZ, override-таблица, `time/tzdata` |
| `processActivity`/`normalizeToStep`/`addStep` | `get_listen_activity.go:130-190` | Нет тестов; логика бакетов по дням/неделям/месяцам/годам и таймзонам |
| Rate limit `/login` | `routes.go:84-94` | 429 после 10 запросов; отключение через `DISABLE_RATE_LIMIT` |

### 3.3. Слой хранения, миграции и транзакции (P0/P1)

Покрытие `internal/db/sqlite` — 13.5%, тесты есть только для redirects и стран артистов. Не покрыты:

- **Пользователи/сессии/ключи**: `SaveUser`, `UpdateUser` (пароль/роль/username), `GetUserByUsername`, `GetAdminUser`, `GetUserByApiKey`, `SaveApiKey`, `GetApiKeysByUserID`, `UpdateApiKeyLabel`, `DeleteApiKey`, `SaveSession`, `RefreshSession`, `DeleteSession`, `GetUserBySession` (`internal/db/sqlite/user.go`, `sessions.go`). Особенно важно: срок действия сессии, `persistent`, refresh, удаление чужого ключа/сессии.
- **Listens**: `SaveListen`, `DeleteListen`/`DeleteListenByID` (user-scoped, `internal/db/sqlite/listen.go:17-77`), `GetListensPaginated` (фильтры timeframe/artist/album/track, сортировка, границы страниц), `GetFirstListenUnix`, `GetListenActivity`, `GetListenStreak`, `GetLongestListenStreak`, `GetActiveDays` (`listen_activity.go:14-237`), `GetInterest` (`interest.go:15`), counts (`counts.go`). Сейчас `listen_activity.go` не покрыт вообще, а это основа `/stats`, `/listen-activity`, `/summary`.
- **Каталог**: CRUD/merge артистов, альбомов, треков; `AddArtistsToAlbum/Track`; `SetPrimary*`; алиасы; `Search*` (`search.go`), `GetTop*Paginated`; `GetExportPage` (`exports.go`); `PurgeAllData` (`sqlite.go:279`); `ImageHasAssociation`/`GetImageSource`/`GetUserUploadedImageIDs` (`images.go`).
- **Ошибки и транзакции**: `SaveAlbum`, `UpdateAlbum`, `SetPrimaryAlbumAlias`, `AddArtistsToAlbum`, `Merge*` и др. используют `BeginTx`/`Commit` (`internal/db/sqlite/album.go:172-212,242-273,280-313,353-397,401+`), но нет тестов на откат при ошибке в середине, на уникальные ограничения (`002_unique_mbid.sql`), на каскадное удаление, на отсутствующие сущности.
- **Миграции**: `001_initial_schema.sql` … `005_artist_country.sql` не имеют собственных тестов. `NewInMemory` проверяет только успешный прогон `goose.Up` на пустой БД (`sqlite.go:71-78`). Нет теста обновления БД, созданной до 003/004/005, сохранности данных, `003_listen_ids.sql` (автоинкремент/переиндексация listen ID), `005_artist_country.sql`.

### 3.4. Импорт и экспорт (P1)

- `internal/export/export.go` не имеет прямых тестов; `ExportData` (`:48-123`) разбит на страницы по 1000, ведёт курсор `ListenedAt`/`TrackID` и вручную пишет JSON. Нет проверок: пустой экспорт, несколько страниц, дублирование/пропуск записей на границе страницы, ошибка `GetExportPage`, ошибка `Write`, валидность итогового JSON и совместимость с `ImportKoitoFile` (`internal/importer/koito.go:22`).
- `internal/importer` имеет только интеграционные сценарии через `engine.RunImporter`:
  - `TestImportMaloja` (`engine/import_test.go:23`), `TestImportSpotify` (`:44`), `TestImportLastFM` (`:70`), `TestImportLastFM_MbzDisabled` (`:111`), `TestImportListenBrainz` (`:141`), `TestImportListenBrainz_MbzDisabled` (`:198`), `TestImportListenBrainz_MBIDMapping` (`:232`), `TestImportKoito` (`:256`).
  - Нет тестов на отсутствующий файл, битый JSON, пустой payload, частично валидные записи, `inImportTimeWindow` (`internal/importer/importer.go:34-46`), перемещение в `import_complete`/`finishImport` (`:14-31`), throttle (`cfg.ThrottleImportMs()`), повторный запуск импорта, ownership listens пользователем.

### 3.5. Конфигурация, глобальное состояние и изображения (P1/P2)

- `internal/cfg` — 0% и нет тестов, при этом `cfg.Load` использует глобальный `sync.Once` (`internal/cfg/cfg.go:94-110`). После первого вызова все последующие `Load` — no-op; тесты в одном процессе не могут проверить разные наборы env-переменных. Не покрыты дефолты, парсинг bool/int, ошибка при одновременном `DATABASE_URL` и дефолтном MusicBrainz URL + не-дефолтном rate limit (`cfg.go:141-143`), `ForceTZ`, `AllowedOrigins/Hosts`, `LoginGate`, `ImportWindow`, `ThrottleImportMs`.
- `internal/images.Initialize` также на `sync.Once` (`internal/images/imagesrc.go:33,51-69`), выбор провайдеров (Deezer/Subsonic/LastFM/CAA) и ошибки провайдеров не тестируются. Готовые `MockFinder`/`ErrorFinder` в `internal/images/mock.go:8-28` нигде не используются, а `ImageSource` не принимает `ImageFinder`-интерфейс, поэтому подменить источник без рефакторинга нельзя.
- `imagecache` полностью зависит от `cfg.ConfigDir()` через `BuildImagePath` (`imagecache/imagecache.go:232-234`) и `ForEachCachedImageID` (`:236-239`). Это мешает изолировать кэш в `t.TempDir()` и делает тесты хрупкими (общий каталог конфига).
- `internal/memkv` — глобальный `Store` (`internal/memkv/memkv.go:21-25`) с TTL и janitor; тестов нет. `statsCache` и `now-playing` используют его напрямую (`engine/handlers/stats.go:46,123`, `now_playing.go:26`, `catalog.go:119`). `Close()` закрывает канал `stopJanitor` без `sync.Once` (`memkv.go:122-124`) — потенциальная паника при повторном вызове.
- `internal/utils.DecodeBody` (`internal/utils/utils.go:369`) — общий вход для большинства JSON-обработчиков, но не тестируется; `ParseIDParam` (`:354`) — для всех `{id}`-маршрутов. Ошибки декодирования и граничные ID проверяются лишь косвенно.

### 3.6. Каталог, MBZ и очереди (P2)

- `internal/catalog` покрыт лучше остальных (61.7%), но `images.go` (Prune/FetchMissing/BuildImageList/MigrateImageCache) не покрыт; `SubmitListen` тестируется в основном на happy path и частичных данных, без ошибок store и отката; `AssociateArtists/Album/Track` не тестируются на ошибки `Get*`/`Save*` и гонки; `IsNowPlaying`/memkv не проверяется; `Get*Paginated` для альбомов/треков/артистов не тестируются.
- `internal/mbz` — 41.9%: проверены `CountryCode`, `PrimaryAliases`, `GetArtist`, `SearchArtists` (`internal/mbz/artist_test.go`). Нет `GetReleaseGroup`, `GetRelease`, `GetTrack`, `GetReleaseTitles`, ошибок HTTP-статусов/парсинга JSON, работы `queue` (rps/burst, отмена, shutdown). `internal/mbz/mock.go` не реализует эти методы в полном объёме, что ограничивает тесты каталога.
- `internal/summary`: `summary_test.go` содержит только `TestMain`, который вызывает `t.Run()` (где `t` — `*testing.M`), не проверяет ошибку `cfg.Load` (при этом передаёт `postgres://...`, что по `cfg.go:118-124` является ошибкой) и не вызывает `os.Exit`; `TestGenerateSummary` целиком закомментирован (`summary_test.go:33-84`). Соответственно `GenerateSummary`, `GenerateImage` и `SummaryHandler` не проверены.
- `internal/db/period_test.go:11-18`: `TestListenActivityOptsToTimes` закомментирован; активен только `TestPeriodUnset` с одной проверкой (`:21-24`).

## 4. Стратегия тестирования

### 4.1. Принципы и пирамида

Целевая пирамида для Koito с учётом небольшого размера проекта и SQLite-in-memory:

```
                 /\
                /  \        E2E/интеграция через engine (немного, медленно)
               /----\       HTTP contract-тесты handlers + chi + httptest (основной объём)
              /------\      Store-тесты SQLite (NewInMemory) + unit-тесты чистой логики
             /--------\     Fuzz/property и table-driven краевые случаи
```

| Уровень | Доля усилий | Что проверяет | Инструменты | Примеры |
| --- | --- | --- | --- | --- |
| Unit (чистая логика) | ~25% | Нормализация строк, парсинг параметров, таймзоны, `processActivity`, `ParseArtists`, `ParseImageSize`, MBZ-парсинг, TTL memkv, конфиг-парсинг | `testing`, testify, table-driven, `t.Run`, fuzz | `internal/utils`, `internal/mbz`, `engine/handlers` (чистые функции), `internal/db`, `internal/cfg` |
| Handler contract | ~35% | HTTP-коды, JSON-тело/заголовки, валидация, 401/400/404/500, ownership, инвалидация кэша, маршруты и middleware | `httptest.NewRequest/ResponseRecorder`, `chi.NewRouter`, `sqlite.NewInMemory`, stub-store, `httptest.NewServer` для внешних URL | `engine/handlers/*_test.go`, `engine/middleware/*_test.go` |
| Store / SQLite | ~25% | SQL-семантика, фильтры/пагинация/сортировка, транзакции и откаты, уникальность, каскады, миграции, user-scoping | `sqlite.NewInMemory`, `Exec`/`RowExists`/`Count` или публичные методы; при необходимости временная файловая БД в `t.TempDir()` | `internal/db/sqlite/*_test.go` |
| Интеграция через `engine` | ~10% | Сквозные сценарии: login → API key → submit listen → stats/now-playing → merge → export → import → purge; запуск фоновых задач без гонок | Полный HTTP-сервер, но лучше через экспортируемую функцию сборки роутера без `ListenAndServe`/файловой системы/сети | `engine/integration_test.go` (переработанный `long_test.go`) |
| Fuzz/property | ~5% | Устойчивость парсеров к произвольному вводу: `ParseArtists`, `DecodeBody`, `OptsFromRequest`, `ParseIDParam`, `NormalizeName`, URL-валидация изображений | `go test -fuzz=...`, seed-corpus в `testdata/fuzz` | `internal/catalog`, `internal/utils`, `engine/handlers` | — |

### 4.2. Правила написания тестов

1. **Изоляция состояния.** Каждый тест создаёт свой `sqlite.NewInMemory()` (или `t.TempDir()` для файловых сценариев) и закрывает его в `t.Cleanup`. Не переиспользовать глобальные `session`/`apikey` из `long_test.go:29-32`; логин и создание ключа делать helper'ом внутри теста/подтеста.
2. **Никаких реальных сетей и времени.** Для MusicBrainz и изображений — `httptest.NewServer`; для времени — инжектируемые часы/`clock` или явные фиксированные даты и `time.LoadLocation("UTC")`. Не использовать `time.Now()` в assertions (сейчас `TestStats` вынужден принимать `{1, 2}` из-за полуночи, `long_test.go:604-610`; `TestListenActivity` закомментирован по той же причине, `:615-616`).
3. **Проверять контракт целиком.** Для каждого обработчика минимум: happy path (код + тело), невалидный ID/JSON (400), отсутствие пользователя (401), не найдено (404), ошибка store (500) + отсутствие побочных эффектов в БД (например, при ошибке update старый алиас/изображение не меняются).
4. **Ownership как обязательный класс тестов.** Для всех операций с `user_id` (listens, api keys, sessions, export, purge) проверять, что пользователь B не может читать/менять/удалять данные пользователя A. Эталон — `engine/handlers/delete_test.go:61-96`.
5. **Использовать узкие интерфейсы как точки подмены.** `db.ArtistStore`, `db.AlbumStore`, `db.TrackStore`, `db.ListenStore`, `db.UserStore`, `db.ExportStore`, `db.ImageStore` (`internal/db/db.go:13-137`) уже позволяют делать stub-store: структура с внедрённым `db.DB`/нужным интерфейсом и переопределённым методом для возврата ошибки. Это дешевле, чем поднимать БД для каждого 500-сценария. Для MBZ — расширить `MbzMockCaller`/`MbzErrorCaller` (`internal/mbz/mock.go`).
6. **Не использовать `sync.Once`-глобалы в тестах конфигурации.** До рефакторинга — отдельные тестовые пакеты/подпроцессы для разных env или вынести чистую функцию `loadConfig(getenv, version)` и тестировать её до `cfg.Load`. После рефакторинга — передавать конфиг явно.
7. **Deterministic test data.** Общие seed-хелперы в `*_test.go` рядом с пакетом (не в production): `seedUser`, `seedArtistAlbumTrack`, `seedListen`. Для SQLite-тестов допустимы прямые `INSERT` (как в `redirects_test.go:14-40`), но для handler-тестов лучше публичные методы store/каталога, чтобы тест не ломался при изменении схемы.
8. **Понятные имена и subtests.** `TestX_<scenario>` + `t.Run("...", ...)`; в табличных тестах поле `name`. Избегать `t.Log` вместо assertions (сейчас в `long_test.go` много `t.Log` и `assert.Contains` вместо точных проверок).

### 4.3. Инструменты и инфраструктура

- **Уже есть**: `testify`, `httptest`, `chi`, in-memory SQLite + goose, `t.TempDir`, `t.Cleanup`, `httptest.Server`, fuzz-поддержка стандартного `testing` (Go 1.25+). Новые зависимости не требуются.
- **Желательно добавить в Makefile/CI** (не в рамках этой инвентаризации): таргет `go.test.race` для быстрых пакетов (`./engine/middleware/... ./engine/handlers/... ./internal/... ./imagecache/...`), `-shuffle=on` для выявления порядковой зависимости, опционально `-coverpkg=./... -covermode=atomic` для честного кросс-пакетного отчёта. Fuzz — отдельным nightly/локальным таргетом, не в каждом PR.
- **Хелперы**:
  - `newTestStore(t)` → `sqlite.NewInMemory()` + cleanup (сейчас дублируется в `catalog_test.go:250`, `redirects_test.go:14`, `artist_country_test.go:15`).
  - `newTestRouter(store, user)` для handler-тестов: `chi.NewRouter` + middleware-контекст пользователя + типовые маршруты, аналогично `delete_test.go:39-48`.
  - `stubStore` на основе встраивания интерфейса с полем `err error`/`fn` для имитации ошибок БД.
  - `testImageServer(t, bytes)` → `httptest.Server` с `Content-Type: image/jpeg`, как в закомментированном `images_test.go:7-14`.
  - `loginTestUser(t, router)` без глобального `sync.Once`.
- **Изоляция файловой системы**: после рефакторинга `imagecache`/`cfg` — временный `ConfigDir` через `t.TempDir()`; до рефакторинга — либо временный каталог, подставленный в `cfg.Load` в `TestMain`, либо тестировать файловые функции через пакет с собственным `TestMain`.
- **SQLite vs Postgres/dockertest**: активного Postgres-кода нет; `pgx`/`dockertest` в `go.mod` — мёртвый груз (см. поиск только по комментариям `engine/engine_test.go:63-79`, `catalog_test.go:266-336`). Стратегия: тестировать SQLite in-memory; для проверки миграций на файле — временный `t.TempDir()` и `goose.Up`. Если PostgreSQL когда-либо вернётся, сначала появится адаптер и контрактный набор store-тестов, который можно будет прогнать против обоих драйверов; сейчас инфраструктура под него не нужна. Мёртвые комментарии и зависимости стоит удалить отдельным рефакторингом.
- **Порог качества**: не гнаться за 100%; целевой минимум — 70–80% по `engine/handlers`, `engine/middleware`, `internal/db/sqlite` (с учётом `-coverpkg`), 60%+ по `internal/catalog`, `internal/export`, `internal/importer`, `internal/cfg`, `imagecache`; 0% в перечисленных критичных пакетах недопустим.

## 5. Приоритизированный список первых тестов

Ниже — конкретные файлы и сценарии в порядке выполнения. Первые 4 задачи — P0 (security/контракт), затем P1 (пользовательские сценарии и регрессии), затем P2 (инфраструктура и края).

### P0 — делать первыми

| № | Новый/изменяемый файл | Сценарии | Зачем |
| --- | --- | --- | --- |
| 1 | `internal/db/sqlite/user_test.go` | `validateUsername`/`validateAndNormalizePassword` (таблица: пустой, 1 символ, 32, 33, недопустимые символы, юникод; пароль 7/8/128/129); `SaveUser` (bcrypt-хеш, дубликат username), `GetUserByUsername`, `GetAdminUser`, `UpdateUser` (смена пароля/роли, неверный старый пароль), `SaveSession`/`GetUserBySession`/`RefreshSession`/`DeleteSession` (истечение, несуществующая сессия), `SaveApiKey`/`GetApiKeysByUserID`/`GetUserByApiKey`/`UpdateApiKeyLabel`/`DeleteApiKey` (включая **удаление чужого ключа по ID** — тест должен зафиксировать требуемую user-scoping семантику) | Закрывает P0-риск ownership и базовый слой auth |
| 2 | `engine/handlers/apikeys_test.go` | Через `httptest` + in-memory store: `Generate` (401/400 пустой label/201/ошибка store), `Get` (только свои), `Update` (чужой ключ не меняется, 400, ошибка), `Delete` (свой 204, чужой ключ остаётся, невалидный ID 400, 401) | Контракт API-ключей и регрессия на утечку владения |
| 3 | `engine/middleware/authenticate_test.go` | Таблица режимов `Authenticate`: cookie валидная/отсутствует/битый UUID/несуществующая/ошибка БД + `RefreshSession`; API key: нет заголовка, `Token <valid>`, `Bearer`, пустой токен, неизвестный ключ, ошибка БД; `SessionOrAPIKey` fallback; `LoginGate` true/false; проверка `GetUserFromContext` и что `next` не вызван при 401 | Сейчас 0% и полностью не проверено |
| 4 | `engine/handlers/auth_test.go` + `engine/reset_password_test.go` | `LoginHandler`: 400 (пустые поля/битый JSON), 401 неверный пароль, 200 + cookie (обычная/`remember_me`), ошибка БД; `LogoutHandler` (200/204, невалидная сессия); `MeHandler` (с user/без); `UpdateUserHandler` (смена пароля, неверный текущий, пустые поля, ошибка); `ResetPassword`: нет админа, ошибка get/update, успешная смена и логин новым паролем | Закрывает auth-контракт и CLI-сценарий |
| 5 | `engine/handlers/route_auth_test.go` | Собрать `chi` с `Authenticate` + маршрутами и проверить 401 для защищённых групп (включая `/export`, `/data`, `/user/apikeys`, `POST /submit-listens`); `/login` rate limit: 10 запросов проходят/11-й → 429; `LoginGate` off открывает GET-группу без cookie; `/health` 503 до `ready.Store(true)` и 200 после | Проверяет связку middleware/маршрутов, которой нет |
| 6 | `internal/export/export_test.go` + `engine/handlers/export_test.go` | `ExportData`: пустой экспорт (валидный JSON), 1 запись, >1000 записей/несколько страниц (курсоры, без дублей/пропусков), ошибка `GetExportPage`, ошибка writer; `ExportHandler`: 401, 200 + `Content-Disposition`, 500; round-trip: экспорт → `importer.ImportKoitoFile` в чистую БД → те же listens | Критичный пользовательский сценарий без тестов |

### P1 — следующий спринт

| № | Файл | Сценарии |
| --- | --- | --- |
| 7 | `engine/handlers/handlers_test.go` (или `request_opts_test.go`) | Таблица `OptsFromRequest`: default limit/page, `limit=500`, `limit=501` (зафиксировать ожидаемое поведение; сейчас сброс на 100 — `handlers.go:30-33`), `page=0/-1/abc`, period/week/month/year/from/to, artist/album/track id; `TimeframeFromRequest`; `parseTZ`: пусто, `UTC`, `Local`/`local`, IANA, override-имена, мусор |
| 8 | `engine/handlers/listen_activity_test.go` | Unit `processActivity`, `normalizeToStep` (день/неделя/месяц/год, понедельник как начало недели), `addStep` на фиксированных датах и TZ; `GetListenActivityHandler`: 200 (форма ответа `activity`+`streak`), невалидные `range/month/year/artist_id/album_id/track_id/step`, ошибка store для activity и streak, `tz` пустой → UTC; раскомментировать/переписать `TestListenActivity` детерминированно |
| 9 | `engine/handlers/catalog_crud_test.go` | `GetArtist/Album/Track` + `/artists`, `/aliases`, `/interest` (404, 400 invalid id, 500 stub); `PATCH /artist|album|track` (валидный, невалидный UUID MBID, пустое тело, 400/500); `POST/DELETE aliases`, `PATCH primary alias` для всех сущностей; `PATCH/DELETE` артистов альбома/трека; `POST /listens` (401, битый JSON, отсутствие полей, будущее время, 201, ошибка store); `DELETE /data`, `GET /config`, `GET /first-activity`, `GET /summary` |
| 10 | `internal/db/sqlite/listens_test.go` + `listen_activity_test.go` | `SaveListen`/`DeleteListen`/`DeleteListenByID` (ownership, идемпотентность); `GetListensPaginated` (фильтры artist/album/track, period/from/to/year/month/week, сортировка, page/limit, пустой результат); `GetFirstListenUnix`; `GetListenStreak`/`GetLongestListenStreak`/`GetActiveDays` на фиксированных датах и TZ; `GetInterest` (бакеты, пустой); `Count*`; ошибки на закрытой БД |
| 11 | `internal/db/sqlite/catalog_test.go` | CRUD/алиасы/primary/merge для artist/album/track с проверкой каскадов и транзакций; `SearchArtists/Albums/Tracks` (регистр, нечёткий поиск, пустой результат); `GetTop*Paginated`; `AddArtistsToAlbum/Track`; `Merge*` (перенос listens, redirects, изображений); откат при ошибке (например, через триггер/закрытое соединение или уникальное ограничение) |
| 12 | `internal/db/sqlite/migrations_test.go` | Применение миграций 001–005 на пустой БД; `002_unique_mbid` (уникальность MusicBrainz ID для artists/releases/tracks); `003_listen_ids` (наличие ID и автоинкремент); `004_track_redirects`; `005_artist_country`; сценарий «БД на схеме до 005 → миграция → данные сохранены» (через временный файл и `goose.UpTo`/повторный `Up`) |
| 13 | `engine/handlers/image_test.go` + `imagecache/imagecache_test.go` | Раскомментировать и переписать `images_test.go` в `imagecache`: `ParseImageSize`, `DownloadImage` (200/404/не-image/невалидный URL/ошибка сети), `SaveImage`, `GetImage` (source → desired, отсутствие), `DeleteImage`, `ForEachCachedImageID`, `BuildImagePath`; handler-тесты `ReplaceArtistImage`/`ReplaceAlbumImage` (400 invalid id, 404, невалидный URL, не-image, ошибка скачивания, ошибка update/delete, 200 + удаление старого), `ImageHandler` (невалидный UUID 404, нет кэша → `GetImageSource` 404/500, успешный redownload, default SVG, невалидный размер) |
| 14 | `external`/`catalog`: `internal/catalog/images_test.go`, `internal/catalog/submit_listen_errors_test.go` | `PruneOrphanedImages` (сирота vs ассоциированное), `FetchMissingArtistImages/AlbumImages` (mock finder, ошибки провайдера), `BuildImageList`, `MigrateImageCache` (legacy-структура → новая, пустая); `SubmitListen`: ошибка `AssociateArtists`/`AssociateAlbum`/`SaveListen` → ошибка и отсутствие частичных записей; `SkipCacheImage`; `IsNowPlaying` + TTL в memkv; `Associate*` на ошибки store |
| 15 | `internal/importer/importer_test.go` | `inImportTimeWindow` (все 4 комбинации start/end, границы включительно); каждый импортёр: отсутствующий файл, битый JSON, пустой payload, частично валидные записи, throttle=0/1ms (с инжектируемой задержкой), `finishImport` (перемещение в `import_complete`, повторный запуск); `ImportKoitoFile` с экспортом из теста №6 |

### P2 — расширение и инфраструктура

| № | Файл | Сценарии |
| --- | --- | --- |
| 16 | `internal/cfg/cfg_test.go` | `loadConfig` (чистая функция до рефакторинга): дефолты, все bool/int env, `DATABASE_URL` → ошибка, MusicBrainz URL/rate limit → ошибка, import window, throttle, timezone, allowed origins/hosts, login gate, relay; после рефакторинга — без `sync.Once`; отдельный subprocess-тест `cfg.Load` при необходимости |
| 17 | `internal/summary/summary_test.go` | Исправить `TestMain`/убрать; `GenerateSummary` на seed-данных (top artists/albums/tracks, минуты, plays, unique, new, avg/day, daycount=1), пустая БД, разные timeframe, ошибки store; `SummaryHandler` 200/500; `GenerateImage` (небольшой набор, наличие файла/размера, ошибки) |
| 18 | `internal/mbz/mbz_test.go` + `queue/queue_test.go` | `httptest.Server` для `GetArtist`, `SearchArtists`, `GetReleaseGroup`, `GetRelease`, `GetTrack`, `GetReleaseTitles`: 200, 404/500, битый JSON, таймаут, User-Agent/Accept; `queue`: порядок, rps/burst, отмена контекста, `Shutdown` без утечек, `-race` |
| 19 | `internal/utils/utils_test.go` + `internal/memkv/memkv_test.go` | `ParseIDParam` (валидный/0/отрицательный/нечисловой/большой), `DecodeBody` (валидный, битый JSON, пустое тело, лишние поля, неверные типы), `NormalizeName`, `DateRange`, `GenerateRandomString`, `ParseUUIDSlice`, `Flatten*`, `ParseBool`, `MoveFirstMatchToFront`; memkv: TTL, истечение, `DeletePrefix`, конкурентный доступ, `Close` (в т.ч. повторный) |
| 20 | `engine/integration_test.go` (замена/разбиение `long_test.go`) | 2–3 сквозных сценария без общих глобалов: `login → apikey → submit listen → stats/now-playing → merge → export → import → purge`; smoke-тест всех маршрутов (таблица method/path/ожидаемый код без/с аутентификацией); health/CORS/RequestSize/SPA fallback; проверка `-shuffle=on -race` |
| 21 | Fuzz-тесты | `FuzzParseArtists` (`internal/catalog`), `FuzzDecodeBody`/`FuzzParseIDParam` (`internal/utils`), `FuzzOptsFromRequest`/`FuzzParseTZ` (`engine/handlers`), `FuzzValidateImageURL` (`internal/images`); seed-corpus из существующих таблиц; запуск локально/nightly |

### Порядок и зависимости

1. №1–5 (auth/DB keys/middleware/routes) — сначала, потому что они либо вскрывают реальную уязвимость (№1–2), либо закрывают 0% критичного слоя (№3–5).
2. №6 (export) и №7–10 (handlers opts/activity/CRUD, listens) — дают основной прирост контрактного покрытия.
3. №11–12 (SQLite catalog/migrations), №13–15 (images, catalog, importer) — закрывают persistence и медиа-контур.
4. №16–21 — системное расширение и инфраструктура.

## 6. Рекомендации по тестируемости и рефакторингу

1. **Инжектируемая конфигурация вместо глобального `sync.Once`.**
   `internal/cfg/cfg.go:94-110` хранит единственный `globalConfig` и блокирует повторный `Load`. Для тестов и параллельных сценариев нужен либо конструктор `Config`/`LoadConfig(getenv) (*Config, error)` с передачей через `context`/параметры, либо хотя бы тестовый reset/инъекция в `TestMain` без гонок. Это же устранит зависимость `imagecache`/`sqlite`/`importer` от `cfg.ConfigDir()`: пути к кэшу изображений (`imagecache/imagecache.go:232-239`) и импорту (`internal/importer/importer.go:14-23`) лучше передавать через структуру/опции.
2. **Инжектируемый источник изображений.** `internal/images/imagesrc.go:33-69` использует `sync.Once` и глобальный `ImageSource`. Введите интерфейс `ImageFinder` (методы `GetArtistImage`, `GetAlbumImage`, `Shutdown`) и передавайте его в `catalog`/`engine`; существующие `MockFinder`/`ErrorFinder` (`internal/images/mock.go`) тогда реально заработают в тестах. `Shutdown()` сейчас вызывает `imgsrc.deezerC.Shutdown()` без проверки на `nil`, и провайдеры не имеют unit-тестов на ошибки/частичную конфигурацию.
3. **Экспортируемая сборка HTTP-роутера.** `bindRoutes` неэкспортирован (`engine/routes.go:32-174`) и вызывается только внутри `engine.Run` (`engine/engine.go:217-228`), который перед этим создаёт каталоги, подключает БД, создаёт дефолтного пользователя, пингует Subsonic и запускает фоновые backfill-горутины (`engine.go:74-284`). Стоит выделить `NewRouter(deps) http.Handler` (или экспортировать `BindRoutes`) с передаваемыми `db.DB`, `mbz.MusicBrainzCaller`, `ready`, конфигом и без побочных эффектов; тогда handler/middleware-тесты можно гонять через полный `httptest.NewServer` без `engine.Run` и реального порта.
4. **Часы и внешние зависимости как параметры.** В `get_listen_activity.go`, `handlers.go` (`parseTZ`), `stats.go`, `catalog.go`, `reset_password.go` время и `time.Now()` берутся напрямую; из-за этого `TestStats` и `TestListenActivity` имеют флейки около полуночи (`long_test.go:604-616`). Введите `now func() time.Time` (или небольшой интерфейс `Clock`) с дефолтом `time.Now`, чтобы тесты были детерминированными и не зависели от TZ машины.
5. **User-scoping на уровне API и интерфейсов.** Исправить `DeleteApiKeyHandler`/`DeleteApiKey` (см. §3.1): принимать `userID` и проверять `AND user_id = ?`, аналогично `UpdateApiKeyLabel` (`internal/db/sqlite/user.go:203-208`) и удалению listens (`internal/db/sqlite/listen.go:38-77`). Все новые методы с пользовательскими данными должны сразу иметь параметр `userID`; для регрессий добавить общий набор ownership-тестов.
6. **Расширить и сделать явными тестовые seam'ы для SQLite.** Сейчас `Exec`/`RowExists`/`Count`/`QueryRow` (`internal/db/sqlite/sqlite.go:83-104`) — неэкспортируемые части DB-интерфейса, используемые только тестами. Это нормальный временный приём, но лучше:
   - вынести общие тестовые хелперы в `_test.go` (например, `newTestDB(t)` в `internal/db/sqlite`) и переиспользовать их в `catalog`/handler-тестах при возможности;
   - добавить способ имитировать ошибки/откат (обёртка `db.DB`/узкого store-интерфейса, закрытие `*sql.DB` в тесте, временный файл БД);
   - проверить миграции на файловой БД через `goose` отдельно от `NewInMemory`.
7. **Отвязать тесты от `sync.Once` и порядка.** В `engine/long_test.go:29-32,34-58` глобальные `session`, `apikey`, `loginOnce`, `apikeyOnce` делают тесты неупорядоченными и небезопасными для `-shuffle`/`-parallel`. Заменить на helper, который логинится/создаёт ключ в рамках конкретного теста (или на `t.Cleanup`), а `TestMain` разбить на отдельные интеграционные тесты с собственным сервером/роутером.
8. **Починить/убрать мёртвые и некорректные тесты.** `internal/summary/summary_test.go` (`TestMain` вызывает `t.Run()`, игнорирует ошибку `cfg.Load`, не вызывает `os.Exit`; `TestGenerateSummary` пуст) — переписать. `imagecache/images_test.go` — раскомментировать и адаптировать под новый API/DI. `internal/db/period_test.go:11-18`, `engine/long_test.go:613-628` — либо реализовать детерминированно, либо удалить, чтобы отчёт покрытия не вводил в заблуждение. Удалить закомментированные dockertest-блоки (`engine/engine_test.go:63-79`, `catalog_test.go:266-336`) и неиспользуемые `pgx`/`dockertest` из `go.mod` (отдельным коммитом).
9. **Мелкие дефекты, которые стоит покрыть тестами перед исправлением:**
   - `DeleteApiKey` без user-scoping (`engine/handlers/apikeys.go:75`, `internal/db/sqlite/user.go:210-213`);
   - `memkv.InMemoryStore.Close()` без `sync.Once` (`internal/memkv/memkv.go:122-124`) — повторный вызов/параллельный с janitor;
   - `images.Shutdown()` при `deezerC == nil` (`internal/images/imagesrc.go:71-73`);
   - `handlers.go:30-33`: `limit > 500` не ограничивается 500, а сбрасывается на 100 — подтвердить намерение тестом или исправить;
   - `summary_test.go:14-30`: `cfg.Load` с `DATABASE_URL` в `TestMain` возвращает ошибку, которую тест игнорирует;
   - `stmt`/`defer` в `images.ValidateImageURL`/`replace_image` — проверить поведение при не-изображениях (тестами).
10. **Структура тестового кода.** Держать тестовые хелперы в `*_test.go` рядом с пакетом; для общих сценариев (seed данных, создание пользователя/сессии/ключа) — небольшой `internal/testing`-пакет или дублировать 10–20 строк в пакете, чтобы не создавать production-зависимость от тестовых утилит. Не добавлять новые зависимости: стандартный `testing` + уже подключённые `testify`/`httptest`/`chi` достаточны.

## 7. Приложение: покрытие маршрутов и функций

### 7.1. HTTP-маршруты без прямых handler-тестов (помимо интеграционных сценариев `long_test.go`)

- `GET /config` — `routes.go:50`, `handlers/server_cfg.go`.
- `GET /health` (503/200) — `routes.go:96-102`.
- `GET /artist/{id}`, `/artist/{id}/aliases`, `/artist/{id}/interest` — `routes.go:54-56`.
- `GET /album/{id}`, `/album/{id}/artists`, `/album/{id}/aliases`, `/album/{id}/interest` — `routes.go:58-61`.
- `GET /track/{id}`, `/track/{id}/artists`, `/track/{id}/aliases`, `/track/{id}/interest` — `routes.go:63-66`.
- `GET /top/tracks|albums|artists`, `/artist-countries`, `/artist-countries/{country}/artists` — `routes.go:68-72` (последние два имеют тесты в `handlers/artist_countries_test.go`).
- `GET /listens`, `/redirects`, `/listen-activity`, `/first-activity`, `/now-playing`, `/stats`, `/search`, `/summary` — `routes.go:74-81` (прямые тесты только у части; `listen-activity`, `first-activity`, `summary` — нет).
- `POST /logout`, `POST /login` (rate limit), `GET /health` — `routes.go:83-102`.
- `DELETE /artist/{id}`, `/artist/{id}/aliases`; `POST /artist/{id}/merge`, `/artist/{id}/aliases`; `PATCH /artist/{id}`, `/artist/{id}/image`, `/artist/{id}/aliases/primary` — `routes.go:107-113`.
- `DELETE /album/{id}`, `/album/{id}/aliases`; `POST /album/{id}/merge`, `/album/{id}/aliases`; `PATCH /album/{id}`, `/album/{id}/image`, `/album/{id}/aliases/primary`, `/album/{id}/artists/{artist_id}` — `routes.go:115-122`.
- `DELETE /track/{id}`, `/track/{id}/aliases`, `/track/{id}/artists/{artist_id}`; `POST /track/{id}/merge`, `/track/{id}/aliases`, `/track/{id}/artists`; `PATCH /track/{id}`, `/track/{id}/aliases/primary`, `/track/{id}/artists/{artist_id}` — `routes.go:124-132`.
- `POST /listens`; `PATCH/DELETE /redirects/{id}`; `DELETE /listens/{id}` и `DELETE /listens` — `routes.go:134-139` (удаление listens покрыто `delete_test.go`; redirects — `redirects_test.go`).
- `GET/POST/PATCH/DELETE /user/apikeys...`; `GET/PATCH /user`; `GET /export`; `DELETE /data` — `routes.go:141-150`.
- `POST /apis/listenbrainz/1/submit-listens`, `GET /apis/listenbrainz/1/validate-token` — `routes.go:160-163` (частично через интеграционные импорты/валидацию токена).
- `GET /image/{image_id}/{filename}` — `routes.go:46-47`.
- Статика React-клиента и `/public` — `routes.go:166-226`.

### 7.2. Быстрая карта «функция → есть ли прямой тест»

| Область | Функции | Покрытие |
| --- | --- | --- |
| Config | `cfg.Load`, `loadConfig`, геттеры | 0%, нет тестов |
| DB interface/models | `db.*` интерфейсы, `Period.IsZero` | 1.1% (`internal/db/period_test.go`) |
| SQLite | redirects, artist_country | Есть тесты (13.5% пакета); остальное — нет |
| Catalog | `SubmitListen`, `ParseArtists`, `BackfillArtistCountries`, `BackfillTrackDurations`, redirect test | Есть (61.7%); `images.go`, большинство paginated/negative — нет |
| MBZ | `GetArtist`, `SearchArtists`, `CountryCode`, `PrimaryAliases` | Есть (41.9%); остальные методы и ошибки — нет |
| Handlers | delete listens, merge conflicts, redirects, stats cache, artist countries | Есть (12.0%); остальные — нет/косвенно |
| Middleware | `Authenticate`, `validateSession`, `validateAPIKey`, `WithRequestID`, `Logger` | 0%, нет тестов |
| Images | `Initialize`, `GetArtistImage`, `GetAlbumImage`, `ValidateImageURL`, клиенты | 0%, нет тестов; моки не используются |
| imagecache | `DownloadImage`, `SaveImage`, `GetImage`, `DeleteImage`, `ParseImageSize`, `ForEachCachedImageID`, `compressImage` | 0%, тесты закомментированы |
| Export | `ExportData`, `convertToExportFormat` | 0%, нет тестов |
| Importer | Maloja/Spotify/LastFM/ListenBrainz/Koito, `inImportTimeWindow`, `finishImport` | 0% прямых; только интеграционные happy path |
| Summary | `GenerateSummary`, `GenerateImage` (файл `image.go`) | 0%, тест пуст |
| Utils | `DecodeBody`, `ParseIDParam`, `NormalizeName`, `DateRange`, `RemoveNonAscii`, `UniqueIgnoringCase`, `RemoveInBoth` и др. | 15.7%, 3 теста |
| Memkv | `NewStore`, `Set`, `Get`, `Delete`, `DeletePrefix`, `Close` | 0%, нет тестов |
| Queue | `NewRequestQueue`, `Enqueue`, `Shutdown` | 0%, нет тестов |
| Engine | `Run`, `RunImporter`, `ResetPassword`, `bindRoutes`, `fileServer` | 66.9% интеграционно; `ResetPassword` не покрыт |

---

**Итог:** существующий набор тестов зелёный и хорошо покрывает каталог (`SubmitListen`) и базовые интеграционные сценарии, но критичные для безопасности и контракта слои — middleware/auth, ownership API-ключей, SQLite store вне redirects/artist_country, imagecache/images, export/importer (ошибки), config и summary — практически не покрыты. Первые шаги: P0-тесты и исправление user-scoping `DeleteApiKey`, затем контрактные тесты handlers/middleware и store-тесты SQLite, после чего — интеграционные сценарии без глобального состояния и fuzz-тесты парсеров.
