# Реестр принятых решений рефакторинга

Решения, принятые ведущим при приёмке задач. Источник задач и критериев приёмки —
[TASKS.md](TASKS.md).

## M0. Guardrails и страховка

### T01 — тесты sqlite: пользователи, сессии, API-ключи

- Каждый тест/подтест создаёт собственную in-memory БД `sqlite.NewInMemory()` и закрывает её
  через `t.Cleanup`; общие глобальные фикстуры и `t.Parallel()` не используются из-за
  глобального состояния goose в `NewInMemory`.
- Unexported-валидаторы `validateUsername`/`validateAndNormalizePassword` тестируются из
  `package sqlite`; проверки времени устойчивые (окна), без сравнения с `time.Now()` на точное
  равенство.
- Регрессия IDOR для чужого API-ключа в T01 не добавляется — она относится к T14.
- Наблюдение по production-коду (не исправлялось в T01, задача только тестовая):
  `bcrypt.GenerateFromPassword` отклоняет пароли длиннее 72 байт, хотя
  `validateAndNormalizePassword` допускает до 128 рун. Зафиксировано для последующей обработки.

### T02 — тесты API-ключей (handlers)

- Тесты идут через `httptest` + chi-роутер + изолированную in-memory SQLite; ошибки store
  моделируются обёрткой над `db.UserStore` с переопределением нужных методов.
- Проверяется изоляция чтения ключей текущего пользователя, но регрессия IDOR на удаление
  чужого ключа не добавляется — она относится к T14.
- В тестах ошибок проверяются код и текст сообщения через `Contains`, без привязки к
  `Content-Type`/формату `WriteError`, чтобы не конфликтовать с T10.

### T03 — тесты authentication middleware

- Тесты используют fake `db.UserStore` со счётчиками вызовов; `cfg.Load` инициализируется
  один раз в `TestMain` пакета `engine/middleware`, глобальный `LoginGate` меняется только
  последовательно и восстанавливается через `t.Cleanup`.
- Покрытие пакета `engine/middleware` — 63,2%, функции `authenticate.go` покрыты полностью.
- Зафиксировано текущее поведение (кандидаты на пересмотр в T15/T65): пустой API-токен
  передаётся в `GetUserByApiKey`, ошибка `RefreshSession` логируется и не отклоняет запрос.

### T04 — тесты auth handlers, reset password и маршрутов

- `route_auth_test.go` размещён как `engine/route_auth_test.go` (внутренний `package engine`),
  чтобы тестировать реальную таблицу маршрутов и middleware через unexported `bindRoutes` без
  изменений production-кода; используется существующий `TestMain` пакета `engine_test`.
- `ResetPassword` покрыт отдельным `engine/handlers/reset_password_test.go` с изолированным
  temp `KOITO_CONFIG_DIR` через `TestMain` пакета `handlers_test`.
- Тесты не закрепляют `Secure=false` cookie (изменится в T15) и текущий 500 для невалидных
  username/пароля в `UpdateUser` (маппинг меняется в T19); статусы login/logout/me/update,
  rate limit `/login`, health 503/200 и LoginGate off/on зафиксированы.

### T05 — тесты экспорта и round-trip импорта

- Пагинация/ошибки `ExportData` проверяются через fake `db.ExportStore`; round-trip
  `ExportData → ImportKoitoFile` использует файловую SQLite во временном `KOITO_CONFIG_DIR`,
  так как `GetExportPage` с вложенными запросами дедлочится на `NewInMemory()` с
  `MaxOpenConns(1)` (зафиксировано для T20).
- `ExportHandler` тестируется с fake store и writer'ом, откладывающим неявный 200; заголовки
  на 401/500 и формат `WriteError` не закрепляются (меняются в T19/T10).
- Наблюдение по production-коду: ошибки `out.Write` при записи `",\n"` и `raw` в
  `internal/export/export.go` сейчас игнорируются; тесты на эти ветки не добавлены.

### T06 — Frontend test spike (Vitest + RTL + MSW)

- Установлены devDependencies: `vitest`/`@vitest/coverage-v8` 5.1.2, `jsdom` 31.3.0,
  `@testing-library/react` 16.3.3, `@testing-library/dom` 10.4.2,
  `@testing-library/jest-dom` 8.0.0, `@testing-library/user-event` 14.6.15, `msw` 3.0.12;
  совместимость с Vite 8 / React 19 / TS 6 / Node 24.15 проверена.
- `apps/web/vitest.config.ts` отдельный, без `reactRouter()`; подключены `vanillaExtractPlugin()`,
  `resolve.tsconfigPaths`, `jsdom` (URL `http://localhost:3000`), `test/setup.ts`, coverage v8
  без порогов.
- MSW 3: используется актуальная опция `server.listen({ onUnhandledFrame: "error" })`
  (в MSW 3 переименована относительно старого `onUnhandledRequest`), хендлеры на wildcard
  `*/apis/web/v1/...` стабильно матчат относительные запросы в jsdom.
- `globals: false`, поэтому RTL `cleanup()` вызывается явно в setup; `color.js` глобально
  замокан из-за canvas/Image в jsdom.
- `test:coverage` генерирует `apps/web/coverage/`; игнор для него добавляется в T08.

### T07 — smoke boot/Home через MSW

- Smoke-тест `test/integration/home.test.tsx` рендерит Home через тестовый app shell
  `renderApp()` с реальными `AppProvider → ThemeProvider → QueryClientProvider`, `Sidebar`,
  `Outlet`, `Footer` и свежим `QueryClient` на тест; причина отдельного shell — module-level
  singleton `QueryClient` в `root.tsx`, который выносится в T27.
- Все запросы boot/Home замоканы через MSW wildcard-хендлеры и типизированные фикстуры из
  `api/api.ts`: `user`, `config`, `first-activity`, GitHub release, `stats`, `listen-activity`,
  `top/artists`, `top/albums`, `top/tracks`, `listens`, `now-playing`.
- Проверяются блокирующий boot AppProvider, shell/sidebar/footer, тема (`data-theme="yuu"`,
  `bgcolor` из vanilla-extract), данные всех блоков Home и отсутствие необработанных запросов
  (`onUnhandledFrame: "error"`); production-код не менялся.

### T08 — Make/CI для веб-тестов и baseline M0

- В `Makefile` добавлены цели `web.test` и `web.test.coverage`; `web.check` зависит от
  `web.test`, поэтому `make check` запускает Vitest. `lefthook.yml` не менялся.
- CI job `web` запускает `make web.test.coverage` и загружает артефакт `web-coverage` из
  `apps/web/coverage/`; в `.gitignore` добавлен `coverage/`.
- Пороги coverage в T08 не вводились (отложены до T119); фиксируется baseline.
- **Baseline M0 (зафиксировано):**
  - Go coverage: **25.3%** statements
    (`make go.test GO_TEST_FLAGS="-timeout 120s -coverprofile=coverage.out -covermode=count"` +
    `go tool cover -func=coverage.out | tail -n 1`);
  - oxlint: **54 warnings / 0 errors** (`pnpm --filter @koito/web lint`);
  - web coverage (справочно, 2 файла / 4 теста): statements 21.35% (467/2187),
    branches 18.09% (249/1376), functions 18.97% (122/643), lines 21.7% (437/2013).
- **GATE M0 пройден:** T01–T08 закрыты, `make check` зелёный, baseline записан.


## M1. Критические исправления и стабилизация контракта

### T09 — матрица решений HTTP-контракта

- Создан `docs/refactor/api-contract-decisions.md`: матрица всех операций из `engine/routes.go`
  и целевые решения для T10–T13, backend- и M3-задач.
- Уточнён подсчёт операций по коду: **68** уникальных API-операций (5 публичных/служебных,
  **24** LoginGate-чтения, 37 SessionOrAPIKey, 2 LBZ), а не 66/22 из раннего плана; счётчики в
  `TASKS.md` исправлены.
- Приняты решения: единый JSON-формат ошибок `application/json` `{"error":"..."}` (T10;
  исключения — health 503 и дефолтная SVG); коллекции всегда `[]`, `null` только для nullable
  скалярных/ссылочных полей; `now-playing` при `false` отдаёт только `currently_playing: false`
  без `track`; deprecated `DELETE /listens` сохраняется в M1 с `deprecated: true`; валидация
  query/body — строгий `400` (T69/T73), с переходным алиасом `page=0 → 1` до миграции UI;
  `limit` — `1..500`; multipart-валидация `image_url`/`image`.
- D05 подтверждено: чтения LoginGate при выключенном gate публичны осознанно (предупреждение
  о приватности фиксируется в контракте). D06 (хеширование API-ключей, `Secure`/`SameSite`
  cookie и политика сессий) остаётся на T15.
- Выявлено вне scope: лимит тела 5 MiB навешен только на `GET /image/...`, но не на
  multipart-загрузки изображений; зафиксировано для backend-задач.

### T10 — JSON-ошибки WriteError и 429 limiter

- `utils.WriteError` теперь выставляет `Content-Type: application/json`, статус через
  `WriteHeader`, затем пишет `{"error": ...}` через `json.NewEncoder` (корректное экранирование,
  один завершающий `\n`). Сигнатура и `WriteJSON` не менялись.
- Обработчик 429 в `engine/routes.go` переведён на `utils.WriteError(w, "too many requests", 429)`;
  health 503 (`not ready`) оставлен plain text как согласованное исключение.
- Добавлены табличные unit-тесты `TestWriteError` (Content-Type, статус, экранирование
  спецсимволов/unicode, валидность JSON, один `\n`) и проверки заголовка/тела 429 в
  `TestRouteAuth_LoginRateLimit`; существующие тесты от старого формата не зависели.

### T11 — bootstrap OpenAPI 3.1.0 и сверка с маршрутами

- Создан `api/openapi.yaml` (OpenAPI 3.1.0, source of truth): `info`, `servers: /`,
  `components.securitySchemes` (`cookieAuth` — cookie `koito_session`, `apiKeyAuth` — `Authorization:
  Token <key>`), схемы `Error`, `ImageList`, `User`, `ApiKey`, `ConfigResponse`, `LoginRequest`,
  `UpdateUserRequest`, `GenerateApiKeyRequest`, `UpdateApiKeyRequest` и 11 bootstrap-операций
  (публичные/служебные + auth + user/apikeys).
- Добавлен `engine/openapi_test.go` (package `engine`): парсит spec через `gopkg.in/yaml.v3`
  (перенесён из indirect в direct в `go.mod`), проверяет метаданные/схемы/security, уникальность
  `operationId`, структуру ответов/параметров, разрешение всех `$ref`, а также что каждая
  операция spec реально зарегистрирована в роутере (`chi.Walk` после `bindRoutes`, фильтр
  `/apis/...` и `/image/...`). На T11 зафиксировано 11 операций; T12/T13 должны поднять счётчик
  до 68 и усилить проверку до точного равенства.
- Уточнено: `ParseImageSize` принимает только 5 размеров (`64x64`…`1000x1000`), без
  `source.webp`; T09-документ поправлен. `GET /image` 404/500 в spec описаны как целевой
  `Error` JSON (T73), `PATCH/DELETE /user/apikeys/{id}` 404 — целевое T14.

### T12 — LoginGate-чтения в OpenAPI

- В `api/openapi.yaml` добавлены все 24 операции `AuthModeLoginGate` с `security` из трёх
  альтернатив (`cookieAuth`, `apiKeyAuth`, `{}`), `x-koito-auth-mode: login-gate`, описанием
  `KOITO_LOGIN_GATE`, параметрами и ответами (включая `401`). Итого 35 операций, 36 схем,
  16 общих параметров.
- Схемы `Artist`/`Album`/`Track`/`SimpleArtist`/`SimpleTrack`/`Alias`/`Listen`/`TrackRedirect`,
  ответы пагинации/рейтингов, `InterestBucket`, `ListenActivity*`, `FirstActivityResponse`,
  `StatsResponse`, `Summary`, `SearchResponse`, `ArtistCountries*` описаны по Go-моделям;
  `now-playing` — `oneOf` (`currently_playing: false` без `track` / `true` + required `track`).
  Массивы — `type: array`, `null` не закреплён; текущие nil-slice/ошибки помечены в description.
- Параметры `limit`/`page`/`period`/`year`/`month`/`week`/`from`/`to`/`tz`/ids/`buckets`/
  `step`/`range`/`q` вынесены в `components.parameters`; зафиксированы целевые ограничения T69
  и текущие отклонения (включая `page=0` алиас до T30/T58).
- `engine/openapi_test.go`: счётчик поднят до 35; добавлен подтест, проверяющий все 24
  LoginGate-операции (наличие, `x-koito-auth-mode`, три security-альтернативы, `401`) и что
  остальные операции не помечены login-gate.
- Уточнения T09 по коду: `GET /search` отдаёт `null` для `tracks` при пустом обычном поиске и для
  всех трёх массивов в `id:`-ветке; `GET /track/{id}` при невалидном id возвращает текст
  `invalid album id`; `artist_id`/`album_id`/`track_id` парсятся в `OptsFromRequest`, но store
  применяет их не во всех top/country-эндпоинтах. Отражено в spec/`api-contract-decisions.md`.

### T13 — полная OpenAPI-спецификация (68 операций)

- В `api/openapi.yaml` добавлены 31 недостающая SessionOrAPIKey-операция и 2 LBZ-операции;
  итого 48 paths, **68** операций, 63 схемы, 68 уникальных `operationId`, все `$ref` внутренние.
  Auth-группы: 5 public, 24 LoginGate, 37 SessionOrAPIKey, 2 LBZ.
- Описаны multipart `PATCH .../image` (`image_url`/`image`, без обещания лимита 5 MiB),
  `GET /export` (`KoitoExport`, `Content-Disposition`, `user` — строка username),
  `POST /track/{id}/merge` (200 `conflicting_listens`/`message` или 204), `DELETE /listens`
  с `deprecated: true`, LBZ-схемы (`payload` 1..1000, не-`import` ровно 1), пустые 204/201 без
  `content`, 201 `ApiKey` у создания ключа.
- `engine/openapi_test.go`: счётчик 68; точное равенство множеств операций spec и `chi.Walk`
  с diff; проверки всех auth-групп, `deprecated`, multipart, `Content-Disposition`, path-параметров
  (включая `$ref`) и соответствия `{...}`.
- Валидация: `npx --yes @redocly/cli@latest lint api/openapi.yaml` — valid, 4 warning
  (`info.license` и отсутствие 4XX у config/health/logout); PyYAML sanity и `make check` зелёные.
- Уточнения T09 по коду: `KoitoExport.user` — строка username; `PATCH .../image` возвращает
  `image` как UUID-строку, не `ImageList`; LBZ `import` допускает 1..1000 (ровно 1 — только
  не-`import`); `LbzValidateResponse` содержит `error` (`omitempty`); 401 `validate-token`
  неоднозначен (middleware `Error` vs handler `LbzValidateResponse`) — согласовать в T16/T18.
  Документ T09 поправлен в части экспорта/изображений/LBZ.


## M1. Backend

### T14 — IDOR API-ключей

- `db.UserStore.DeleteApiKey` теперь принимает `userID` (`DeleteApiKey(ctx, userID, id)`);
  SQL удаляет только `WHERE id = ? AND user_id = ?`. `UpdateApiKeyLabel` уже фильтровал по
  `user_id`, но теперь проверяет `RowsAffected`; обе операции возвращают обёрнутый
  `db.ErrNotFound` при 0 строках.
- `DeleteApiKeyHandler`/`UpdateApiKeyLabelHandler` передают `user.ID` и маппят `db.ErrNotFound`
  в `404` `{"error":"api key not found"}`; прочие ошибки остаются `500`, успех `204`.
- Для чужого и несуществующего ключа выбран `404` (не `403`), чтобы не раскрывать существование
  чужого ID — согласовано с OpenAPI T11/T13.
- Добавлены store- и handler-regression-тесты: чужой пользователь не может изменить/удалить
  ключ (метка/ключ не меняются), отсутствующий/повторно удалённый ключ даёт `ErrNotFound`/404,
  `GetApiKeysByUserID` не возвращает чужие ключи.

### T15 — сессии, cookie и CSRF logout

- Добавлен `KOITO_COOKIE_SECURE` (`auto` по умолчанию / `true` / `false`); неизвестное значение
  трактуется как `auto`. В `auto` cookie получает `Secure=true` при TLS (`r.TLS != nil`) или
  `X-Forwarded-Proto: https` (первый токен, case-insensitive); `true`/`false` принудительно.
- Login и clearing-cookie logout выставляют `SameSite=Lax`, `HttpOnly`, `Path=/`, вычисляемый
  `Secure`; logout сохраняет `MaxAge=-1`.
- Политика сессий: `remember_me=false` — 24 часа, `persistent=0`, не продлевается (SQL
  `RefreshSession ... AND persistent = 1`); `remember_me=true` — 30 дней, `persistent=1`,
  скользящее продление на 30 дней при запросах сохранено. Store- и handler-тесты обновлены.
- `POST /logout` остаётся публичным, но проверяет `Origin` (или `Referer` при отсутствии
  `Origin`): host должен совпасть с `r.Host` без учёта регистра и без сравнения схемы.
  Несовпадение/malformed/`Origin: null` → `403` `{"error":"cross-origin request forbidden"}`
  без удаления сессии и очистки cookie; запросы без обоих заголовков разрешены (не-браузерные
  клиенты), браузерная CSRF закрыта Origin/Referer + SameSite=Lax. OpenAPI обновлён (403,
  описания cookie/login/logout).
- **D06 решено:** хеширование API-ключей в M1 не выполняется: list-контракт и `ApiKeysModal`
  показывают/копируют ключ, поэтому переход на SHA-256 + одноразовый показ ключа — осознанный
  breaking-change в M2/T51 вместе с изменением API и UI. `ApiKey.key` в OpenAPI помечен как
  решение M1; хранение в T15 не менялось.

### T16 — валидация LBZ до relay и лимит relay-горутин

- `LbzSubmitListenHandler` теперь декодирует/аутентифицирует/валидирует весь запрос до любых
  побочных эффектов: дефолт `listen_type` → `single` до проверок, `payload` 1..1000, non-`import`
  ровно 1, `artist_name`/`track_name` для всех элементов (новая `validateLbzRequest`). При ошибке
  в любом элементе батча — `400`, ни одного сохранения и relay не запускается.
- Relay запускается только после успешной обработки всех payload (включая `playing_now`), через
  `startLbzRelay`; ошибки submit/валидации/auth не релеятся.
- Конкурентность relay ограничена семафором `maxConcurrentLbzRelays = 4` с неблокирующим
  захватом: при заполнении relay пропускается с warning, HTTP-запрос не блокируется; слот
  освобождается в goroutine через `defer`.
- Для тестов добавлен `cfg.SetLbzRelay`; новый `engine/handlers/lbz_submit_listen_test.go`
  покрывает 401, таблицу валидации, частичный `import`-батч (без сохранений и relay),
  дефолт `listen_type`, невалидные UUID, отсутствие relay на ошибках, успешный relay для
  `single`/`playing_now` и лимит 4 одновременных relay. Внутренности `doLbzRelay` оставлены
  для T17.

### T17 — надёжность LBZ relay и заголовки ответа

- `doLbzRelay` делегирует логику в тестируемую `doLbzRelayWithClient` (инъекция клиента
  и backoff-параметров). На каждую попытку создаётся новый `*http.Request` с `bytes.NewReader`,
  заново выставляются `Authorization: Token <token>` и `Content-Type: application/json`; тело
  полностью отправляется на ретраях.
- `resp.Body` закрывается явно в каждой итерации (2xx, не-2xx, ошибка `client.Do` при
  `resp != nil`); для лога не-2xx читается не более 64 KiB. Политика ретраев 5xx/backoff
  5s→40s/3m сохранена.
- В `LbzSubmitListenHandler` `Content-Type: application/json` теперь ставится до `WriteHeader`
  в success 200 и submit error 500; тела сохранены совместимыми с `long_test.go`
  (`{"status": "ok"}` / `{"status": "internal server error"}`).
- Добавлены `lbz_relay_test.go` (httptest/fake RoundTripper: ретрай 500→200 с полным телом,
  закрытие Body на всех ветках, 400 без ретрая, исчерпание ретраев, ошибка `client.Do`) и
  проверки заголовков/тела в handler-тестах. `api/openapi.yaml` обновлён под фактический
  контракт LBZ submit-listens.

### T18 — return-баги first-activity/now-playing/lbz-validate

- `FirstActivityHandler`: добавлен `return` после 500; ошибка store/отсутствие listens даёт один
  JSON `Error` 500, успех — 200 `{"time": RFC3339}`; добавлены тесты success/error/no-listens.
- `NowPlayingHandler`: `NowPlayingResponse.Track` стал `*models.Track` с `omitempty`; idle
  отдаёт ровно `{"currently_playing":false}` без `track`, playing — `currently_playing: true` +
  `track`; все ветки завершаются `return`, ошибки type assertion/GetTrack дают один 500 `Error`.
  `engine/long_test.go` обновлён под указатель; добавлены handler-тесты.
- `LbzValidateTokenHandler`: убран двойной `WriteHeader`/`WriteJSON`; при `u == nil` — один
  `401` `Error` JSON (`{"error":"unauthorized"}`), успех — 200 `LbzValidateResponse` без поля
  `error` (поле удалено из структуры и OpenAPI). 401 `validate-token` в spec теперь только
  `Error`; устаревшие пометки T18 убраны также у first-activity/now-playing.

### T19 — экспорт, merge-ошибки и статусы UpdateUser

- `ExportHandler` проверяет auth до заголовков; `lazyExportWriter` выставляет `Content-Type`/
  `Content-Disposition` и `200` только при первой записи. `ExportData` запрашивает первую
  страницу до opening JSON, поэтому ошибка store до вывода даёт чистый `500 Error` без
  export-заголовков; ошибка после старта потока логируется без дописывания `Error` JSON.
- `MergeArtists/Albums/TracksHandler` отдают generic `500` без `err.Error()`; исходная ошибка
  только логируется. Добавлен тест с fake store, проверяющий отсутствие утечки текста ошибки.
- Введены sentinel-ошибки `db.ErrInvalidInput` и `db.ErrConflict`. Валидация username/password
  оборачивает `ErrInvalidInput`; дубликат username в `UpdateUser` определяется через
  `*modernc.org/sqlite.Error` (`SQLITE_CONSTRAINT_UNIQUE`) + строковый fallback и оборачивается
  `ErrConflict`; транзакция откатывается. `UpdateUserHandler` маппит `ErrInvalidInput` → 400,
  `ErrConflict` → 409, остальное → 500; `err.Error()` клиенту не отдаётся.
- Store- и handler-тесты покрывают 400/409/500, неизменность данных при ошибках и откат;
  OpenAPI обновлён под фактическое поведение (export/merge/PATCH /user).
- `SaveUser` не менялся (дубликат username там не маппится в `ErrConflict`; вне scope T19).

### T20 — SQLite deadlock и rows в UpdateTrack/images

- `UpdateTrack` больше не вызывает пуловые методы (`GetTrack`, `AddArtistsToTrack`,
  `AddArtistsToAlbum`) внутри транзакции: `release_id` читается через `tx.QueryRowContext`
  (`sql.ErrNoRows` → `db.ErrNotFound`), артисты добавляются напрямую `tx.ExecContext` в
  `artist_tracks`/`artist_releases` с прежней семантикой. MBID/duration, `RemoveArtists` и
  `cleanOrphanedEntries(ctx, tx)` сохранены.
- `GetUserUploadedImageIDs` использует helper `collectUserUploadedImageIDs` с
  `defer rows.Close()` и проверкой `rows.Err()` для каждого из двух запросов; первый `rows`
  гарантированно закрыт до второго. Возвращается non-nil пустой slice.
- Добавлены `track_test.go` и `images_test.go` (на `NewInMemory` с `MaxOpenConns(1)`):
  `UpdateTrack` с add/remove артистов и MBID/duration без deadlock, missing track → `ErrNotFound`,
  `GetUserUploadedImageIDs` с artist/release upload, пустым результатом, отменённым контекстом
  и невалидным UUID. `go test -timeout 60s ./internal/db/sqlite/...` и полный `go test ./...`
  зелёные.

### T21 — атомарные SaveArtist/SaveAlbum/SaveTrack с алиасами

- `SaveArtist`/`SaveAlbum` сохраняют дополнительные `opts.Aliases` (`source="MusicBrainz"`,
  `is_primary=0`) в той же транзакции до `Commit`; пост-commit вызовы `Save*Aliases` удалены.
  `SaveTrackOpts` получил `Aliases []string` и `AliasSource string` (по умолчанию `"MusicBrainz"`);
  canonical alias (`"Canonical"`, primary) и дополнительные алиасы пишутся в одной tx.
- Импортёр `koito.go` передаёт алиасы трека в `SaveTrackOpts` с `AliasSource: "Import"` вместо
  отдельного `SaveTrackAliases` после создания.
- Добавлен helper `insertAliasesTx` (trim, `utils.Unique`, ошибка на пустой алиас,
  `INSERT OR IGNORE`, только `tx`); публичные `Save*Aliases` используют его с прежним поведением.
- Тесты `artist_test.go`/`album_test.go`/`track_test.go` и round-trip export проверяют успешное
  сохранение canonical/доп. алиасов (source/is_primary/trim/dedupe) и откат при пустом алиасе:
  не остаётся ни сущности, ни алиасов, ни связей. Deadlock на `MaxOpenConns(1)` не возникает.

### T22 — таймауты/лимиты и безопасность HTTP в изображениях

- `internal/images`: пакетный `http.Client{Timeout: 10s}` для `ValidateImageURL` и CAA HEAD;
  `caaHead` проверяет err/`resp != nil` и закрывает Body на всех ветках, CAA не читает
  `StatusCode` при ошибке. `GetArtistImage`/`GetAlbumImage` не индексируют пустые
  `Aliases`/`Artists`; Subsonic/LastFM пропускаются без артиста, Deezer получает весь slice.
- Провайдеры Deezer/Subsonic/LastFM: `queue` после non-2xx закрывает Body и делает `return`
  (устранена двойная отправка в `done` и вечная блокировка горутины), проверяет `resp == nil`,
  читает ответ через `readLimited` (`io.LimitReader`, лимит `1 MiB`); исправлены URL/`c.url`,
  `album.CoverArt` в цикле, пересоздание response между запросами.
- `imagecache`: `DownloadImage` использует `http.Client{Timeout: 30s}`, закрывает Body на всех
  ветках; `compressImage` читает через `readAllLimited` с лимитом `20 MiB` (покрывает download и
  upload). `images.Shutdown` защищён от nil `deezerC`.
- Добавлены httptest/roundtripper-тесты `internal/images/imagesrc_test.go` и
  `imagecache/imagecache_test.go`: статусы/Content-Type, закрытие Body, CAA fallback/ошибки,
  пустые слайсы, non-2xx/connection error у Deezer/Subsonic/LastFM, успешный download JPEG в
  temp config dir, превышение лимита. `go test -race` для images/imagecache зелёный.
- Вне T22: `queue/queue.go` (T23) и обработчики replace/image не менялись; лимит 20 MiB может
  отсекать очень большие исходники (осознанно).

### T23 — context-aware очередь и graceful Shutdown

- `queue.Enqueue(ctx, job)` и `RequestFunc` теперь принимают `context.Context`; отменённый ctx
  до/во время ожидания в заполненной очереди возвращает `ctx.Err()` в result-канал, задача не
  запускается; worker проверяет ctx до/после `limiter.Wait`, ошибка ожидания нормализуется.
- `Shutdown` идемпотентен (`mu`/`closed`), закрывает канал под Lock (без send-on-closed/гонок),
  дренажит уже принятые задачи (worker читает `range q.queue` до опустошения), ждёт dispatcher
  и все job-горутины; после Shutdown `Enqueue` возвращает `ErrQueueClosed` без паники/блокировки.
- Клиенты `internal/images/{deezer,subsonic,lastfm}` и `internal/mbz` переведены на
  `Enqueue(ctx, ...)`, HTTP-запросы используют `NewRequestWithContext`/`WithContext`, ожидание
  результата select-ит по `ctx.Done()`. В `mbz.go` заодно исправлен non-2xx без `return`/закрытия
  Body.
- Новый `queue/queue_test.go`: базовый результат, отмена ctx до/во время выполнения и в
  лимитере, заполненная очередь, ожидание in-flight и drain буфера при Shutdown, идемпотентность,
  `ErrQueueClosed`, конкурентный стресс Enqueue+Shutdown; `go test -race` для queue/images/mbz
  зелёный.
- Замечание: при остановке engine graceful drain может подождать уже поставленные MBZ-запросы
  с учётом rate limit; лимит тела ответа MBZ не добавлялся (вне T23).

### T24 — идемпотентный memkv.Close и тесты TTL

- `InMemoryStore.Close` использует `sync.Once` и дожидается завершения janitor через
  `janitorDone`; повторные/параллельные вызовы безопасны и не блокируются после первого
  закрытия. `janitor` закрывает `janitorDone` через `defer`. Публичный API и семантика
  `Set`/`Get` (`exp > 0`, 0/отрицательный = бессрочно) не менялись.
- Новый `internal/memkv/memkv_test.go`: Set/Get/перезапись/Delete, `DeletePrefix` только по
  префиксу, явный/default TTL и истечение через `Get`, 0/отрицательный expiration, повторный и
  параллельный (32 горутины) Close, работоспособность store после Close. `go test -race` зелёный.

### T25 — CORS web API и ListenBrainz

- Web CORS (`KOITO_CORS_ALLOWED_ORIGINS`) ограничен группой `/apis/web/v1` и больше не
  перехватывает preflight LBZ. При пустом списке CORS не включается.
- Методы web API: `GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS`; заголовки:
  `Authorization, Content-Type, Accept, X-Request-ID`; exposed: `Content-Disposition,
  X-Request-ID`. Для явных origin включён `AllowCredentials: true`; при наличии `*` — `false`
  (иначе браузер отвергает wildcard+credentials).
- LBZ CORS (`/apis/listenbrainz/1`): всегда `AllowedOrigins: *`, методы
  `GET, POST, HEAD, OPTIONS`, заголовки `Content-Type, Authorization`; preflight/actual
  проверены в том числе при одновременно заданных web origins.
- Для тестов добавлен `cfg.SetAllowedOrigins`; новый `engine/route_cors_test.go` покрывает
  preflight всех методов, отказ для чужого origin/method/header, actual GET `/config`,
  wildcard без credentials, пустые origins, LBZ preflight и authenticated GET `/validate-token`.
  Обновлено описание env в `apps/docs/.../configuration.md`.

### T26 — статический сервер: root/workDir, traversal, cache/gzip

- `bindRoutes` вычисляет `workDir` и вызывает `registerStaticRoutes`; `fileServer`/`publicServer`
  получают каталоги `filepath.Join(workDir, webBuildDir/webPublicDir)`, глобальный `webBuildDir`
  внутри обработчиков не используется. Доступ к файлам идёт через `os.OpenRoot(rootDir)` (Go 1.25),
  что защищает и от symlink-выхода за root.
- `safeRelPath` до обращения к ФС отклоняет `\x00`, `\`, сегменты `..` (включая encoded
  `%2e%2e`/`..%2f`), нормализует путь; traversal и отсутствующие public-файлы дают 404 без
  SPA-fallback. `publicServer` больше не мутирует `r.URL.Path`.
- Кэш: build-ассеты (`js/css/woff*/ttf/eot/png/jpg/jpeg/gif/webp/svg/ico`) —
  `public, max-age=31536000, immutable`; прочие существующие файлы — `no-cache`; SPA fallback
  `index.html` — `no-cache, no-store, must-revalidate`. Gzip: при наличии `<file>.gz` добавляется
  `Vary: Accept-Encoding`, с `Accept-Encoding: gzip` отдаётся `.gz` с `Content-Encoding: gzip` и
  `Content-Type` исходного файла. Public: изображения/иконки/svg/шрифты —
  `public, max-age=3600`, манифест/прочее — `no-cache`.
- Новый `engine/route_static_test.go` на `t.TempDir()` проверяет workDir/SPA fallback, cache,
  gzip, Content-Type, HEAD, unicode/пробелы, traversal для build/public. Удаление directory
  listing/redirect для каталогов — осознанное изменение (404/fallback).


## M1. Frontend

### T27 — API-обёртка, createQueryClient и AppProviders

- Создан `apps/web/api/client.ts`: `resolveApiUrl`/`getApiBaseUrl` (`VITE_API_BASE_URL` →
  `window.location.origin` → SSR fallback `http://localhost:3000`; абсолютные `http(s)` не
  меняются), `appendQueryParams` (пропуск `undefined`, сохранение существующего query/hash),
  `apiRequest`, `apiFetch`, `parseJsonResponse`, `HttpError` (status/body). Ошибки: JSON
  `{error}` → message, не-JSON/пустое тело → raw/HTTP status без `SyntaxError`; `204`/пустое
  тело → `undefined`.
- Все 28 `fetch` внутри `apps/web/api/api.ts` переведены на `apiRequest`/`apiFetch`; публичные
  экспорты/сигнатуры сохранены (мутации по-прежнему возвращают `Promise<Response>`), `imageUrl`
  остался относительным. Прямые `fetch` вне `api.ts` (AppProvider/loaders/components) не
  трогались — это T33/T57/T58.
- Созданы `createQueryClient()` (`staleTime: 30_000`, `retry: 1` по умолчанию, override через
  `QueryClientConfig`) и `AppProviders` (опциональный `queryClient`, порядок
  `AppProvider → ThemeProvider → QueryClientProvider`). В `root.tsx` убран module-level
  `QueryClient`; `App` использует `AppProviders`; `ErrorBoundary` оставлен для T34.
- `test/render.tsx` использует `createQueryClient`/`AppProviders`; unit-тесты
  `api/client.test.ts` и `AppProviders.test.tsx` покрывают URL/query/ошибки/204/представителей
  `api.ts` и фабрику QueryClient. `pnpm --filter @koito/web test` — 4 файла / 25 тестов; build и
  `make check` зелёные.

### T28 — reloadPage и изоляция color.js

- Созданы `app/utils/pageReload.ts` (`reloadPage(location = window.location)` — единственное место
  с `window.location.reload()`), `app/utils/color.ts` (`averageColor`/`toRgba` — единственный
  импорт `color.js` в приложении). Все 6 прямых reload в `MediaLayout`, `ImageReplaceModal`,
  `LoginForm`, `MergeModal`, `Account`, `AliasManager` заменены на `reloadPage()`;
  `MediaLayout`/`ChartLayout` используют `averageColor` + `toRgba` с `.catch(() => {})`,
  сохраняя fallback `(--color-bg)`. Логика инвалидации/reload не менялась (T36).
- Тесты: `pageReload.test.ts` (fake location), `color.test.ts` (мок color.js),
  `LoginForm.test.tsx` (мок `~/utils/pageReload`: успешный login 204 вызывает reloadPage один раз).
  Глобальный мок color.js в `test/setup.ts` оставлен. `pnpm --filter @koito/web test` — 7 файлов /
  30 тестов; build и `make check` зелёные.

### T29 — доступные имена и LoginForm labels

- `LoginForm`: исправлен `htmlFor="koito-remember"`; Username/Password получили `aria-label`.
  Дополнительно у чекбоксов MergeModal/ThemeHelper добавлены недостающие `id`, у основных
  инпутов/селектов (Account, AddListenModal, ApiKeysModal, AliasManager, UpdateMbzID,
  ImageReplaceModal, SearchModal, PeriodControls, WorldMapPage, SetVariousArtist, ComboBox,
  MergeComboBox) — понятные `aria-label`.
- `AsyncButton` получил опциональный `ariaLabel`, проброшенный в `aria-label`, и `type="button"`.
  `Modal` close-кнопка — `aria-label="Close"`; `MediaLayout` иконочные кнопки/ссылка
  MusicBrainz — явные `aria-label`; `RewindPage` стрелки — Previous/Next year;
  `ImageReplaceModal` suggested image — Use suggested image; `ApiKeysModal` — Copy/Delete API key;
  `AliasManager`/`ArtistManager` — Delete alias/Remove artist; `ActivityOptsSelector` — Toggle
  options. `ListensTable`/`SidebarItem` и др. уже имели доступные имена и проверены.
- Тесты: LoginForm (label Username/Password/Remember me + remember=true), `Modal.test.tsx`
  (портал, Close вызывает onClose, закрытое состояние), `AsyncButton.test.tsx` (ariaLabel/type).
  Vitest: 9 файлов / 35 тестов; `make check` зелёный.
- Вне scope: кликабельные `div`/ячейки (ThemeOption/ActivityGrid) не переводились в кнопки.

### T30 — chart loaders, единый контракт и пагинация

- Новый `routes/Charts/chartLoader.ts`: `normalizePage` (отсутствие/0/невалидное/отрицательное → 1),
  `loadChartPage` (URL с `page`, `apiFetch`, ошибка → `Response 500`), `shouldRevalidateChartSearch`
  (при смене только search на том же pathname route-loader не ревалидируется, чтобы не было
  дубля запроса).
- Все 4 loader’а (`AlbumChart`, `ArtistChart`, `TrackChart`, `Listens`) возвращают единый
  `{ data: PaginatedResponse<T> }`; типы исправлены (`Artist` у ArtistChart). `ChartLayout`
  типизирует `useFetcher<{ data: ... }>()` и читает `fetcher.data?.data ?? initialData`.
- `setPage` только вызывает `navigate`; effect на `location.search` делает единственный
  `fetcher.load` при реальном изменении search (на маунте не грузит повторно); Prev/Next и
  `page` считаются через `normalizePage`. `as any` заменён на `getFirstItemImage<T>` с
  type-guards (Ranked `item.image` и Listen `track.image`); градиент работает и для listens.
- `Charts.test.tsx`: табличный тест loader’ов (page 1/2/0/invalid, `{data}`, ошибка 500),
  интеграционный тест с `createRoutesStub` + MSW: ровно один запрос на маунт/Next, данные page 2,
  состояние Prev/Next, смена периода → один запрос с `period=week&page=1`. Фикстуры
  `current_page` исправлены с 0 на 1; Vitest 10 файлов / 41 тест; build и `make check` зелёные.

### T31 — PeriodControls и чистые функции дат

- Новый `app/utils/periods.ts`: `getYearLowerLimit` (год `firstActivity` или `now.year - 10`;
  исправлен баг с timestamp от `setFullYear`), `getYearOptions` (убывающий список от `now.year`
  до лимита), `getMonthOptions`/`getWeekOptions`, `getDateRange` (day/week/month/year/all_time/
  default, year+month с високосным февралём, year+week, year; опциональная locale). Все функции
  чистые: `Date` не мутируются, используются локальные конструкторы/копии.
- `PeriodControls` получает стабильный `now` через `useState(() => new Date())`, не вызывает
  `new Date()` в рендере и обработчиках; опции/диапазон считаются из helpers. Ушло предупреждение
  oxlint `react(purity)` для PeriodControls (52 → 51 warning).
- Тесты `periods.test.ts` (лимит/опции/диапазоны/високосный февраль/переходы месяцев/годов,
  отсутствие мутации `now`) и `PeriodControls.test.tsx` (yearOptions с firstActivity 2024,
  обновление URL). Vitest 12 файлов / 61 тест; build и `make check` зелёные.

### T32 — ImageDropHandler: явная цель загрузки и ошибки

- `ImageDropHandler` принимает явные `itemType: "artist" | "album"`, `id: number`,
  `onComplete: () => void`; вычисление id из `window.location.pathname` и `Function`/debug
  `console.log` удалены. `MediaLayout` передаёт `itemType` (`artist` для Artist, `album` для
  Album/Track) и `id={imgItemId}`: для Track это `album_id`, поэтому обложка трека идёт на
  `/album/{album_id}/image` (отдельного track-image endpoint нет). `ImageReplaceModal` уже
  получал те же type/id.
- `useEffect` зависит от `[itemType, id, onComplete]`, cleanup снимает listeners и защищает от
  setState после unmount; `onComplete` в MediaLayout — стабильная module-level ссылка.
  Ошибки non-2xx (JSON `error`/HTTP fallback) и сетевые показываются через `<p role="alert">`
  с фиксированным позиционированием; успех очищает ошибку и вызывает `onComplete`.
- `replaceImage` в `api.ts` принимает `string | number` id. `MediaLayout` попутно заменил
  `props.musicbrainzId != null` на truthy-проверку.
- Тесты `ImageDropHandler.test.tsx` (album/artist с произвольным URL, FormData, JSON/non-JSON/
  network ошибки, non-image, rerender dependencies, unmount) и `MediaLayout.test.tsx`
  (маппинг Artist/Album/Track, стабильность onComplete). Vitest 14 файлов / 72 теста; lint
  warnings 51 → 49; build и `make check` зелёные.

### T33 — AppProvider: ошибки конфигурации, retry и чистка контекста

- Из `AppContext` удалены неиспользуемые `configurableHomeActivity`/`homeItems` и сеттеры;
  остались `user`, `defaultTheme`, `currentVersion`, `updateAvailable`, `firstActivity`,
  `setUsername`; `contextValue` мемоизирован, `setUsername` через `useCallback`, версия вынесена
  на уровень модуля.
- Bootstrap-запросы `/user` и `/first-activity` переведены на `apiFetch` (проверка res.ok/JSON,
  ошибки/не-JSON → `user=null`/`firstActivity=undefined`, без падений); GitHub releases — через
  `apiFetch` с проверкой `tag_name`; при unmount/устаревших запросах setState защищён
  `active`/`requestId`.
- При ошибке `getCfg()` показывается error UI (`role="alert"` + кнопка `Retry`), дети не
  рендерятся; retry снова запрашивает конфиг (повторная ошибка возвращает alert, успех задаёт
  `default_theme || "yuu"` и рендерит приложение).
- Тесты `AppProvider.test.tsx`: успешный bootstrap + `setUsername`, retry после 500 (повторная
  ошибка/успех, счётчик запросов), `/user` 401/500 non-JSON → `null`, `/first-activity` 500 не
  ломает загрузку. Vitest 15 файлов / 77 тестов; oxlint warnings 49 → 45; build и `make check`
  зелёные.

### T34 — ErrorBoundary в общих провайдерах

- `ErrorBoundary` вынесен из `root.tsx` в `app/components/ErrorBoundary.tsx` и обёрнут в
  `AppProviders` (`AppProvider → ThemeProvider → QueryClientProvider`), поэтому Sidebar/
  SettingsModal/ApiKeysModal получают QueryClient; `root.tsx` реэкспортирует его.
- Исправлена картинка ошибки: `../yuu.jpg` → `/yuu.jpg` (публичный ассет). Содержимое
  ошибки/title/Sidebar/Footer сохранены.
- `test/integration/errorBoundary.test.tsx`: через `createRoutesStub` с бросающим компонентом и
  `ErrorBoundary` проверяет «Oops!»/текст ошибки/`src="/yuu.jpg"`, затем Settings → API Keys
  (локальный MSW-хендлер `/user/apikeys`) открывает ApiKeysModal без «No QueryClient set».
  Vitest 16 файлов / 78 тестов; oxlint 45; build и `make check` зелёные.
- ErrorBoundary использует собственный свежий QueryClient (через AppProviders), не разделяя
  клиент успешного App — осознанно.

### T35 — мутации в рендере, setLoading-гонки, мета и console.log

- `TopItemList` больше не мутирует `data.items` (`slice(startIndex - 1)`); `Artist.tsx` удалил
  мёртвый `aliases.splice`; удалён неиспользуемый `TopArtists.tsx`.
- Устранены `setLoading`-гонки (async/await + `try/catch/finally`) в Account, AddListenModal,
  ApiKeysModal, DeleteModal, ExportModal, ImageReplaceModal, LoginForm, MergeModal, AliasManager,
  ArtistManager, UpdateMbzID; loading теперь держится до завершения запроса/ошибки.
- `RedirectsPage`: `meta property="description"` → `name="description"`.
- Удалены отладочные `console.log` из app-кода (Album, DeleteModal, MergeModal, About,
  ThemeHelper, ThemeSwitcher, ActivityGrid, TopThreeAlbums, inline script root); осмысленные
  `console.error` оставлены. В `apps/web/app` `console.log` = 0.
- Тесты: `TopItemList.test.tsx` (non-mutation/slicing), `Artist.test.tsx` (loader aliases не
  мутируются), `RedirectsPage.test.tsx` (meta/empty state), LoginForm deferred loading/reject.
  Vitest 19 файлов / 86 тестов; oxlint 45 warnings без роста; build и `make check` зелёные.

### T36 — инвалидация query вместо reload

- `SetVariousArtist`: прямой fetch заменён на `setAlbumVariousArtists` (api.ts), добавлены
  loading/rollback при ошибке; после успеха `invalidateQueries({ queryKey: ["get-album", id] })`,
  без reload. `AliasManager`: после setPrimaryAlias вместо reloadPage — инвалидация
  `["aliases", { type, id }]` (refetch обновляет `displayData`).
- `MediaLayout` (image drop/upload callback), `ImageReplaceModal`, `MergeModal` (reversed merge)
  вместо reloadPage делают `queryClient.invalidateQueries()` + `useRevalidator().revalidate()`
  (и закрывают модалку); `replaceImageCallback` стабилен через `useCallback`.
  `reloadPage()` оставлен только для `LoginForm` (login) и `Account` (logout), где меняется
  auth/bootstrap-состояние AppProvider. Прямых `window.location.reload()` нет (только в
  `pageReload.ts`).
- Тесты: `SetVariousArtist.test.tsx` (PATCH + refetch GET, ошибка/rollback, без reload),
  `AliasManager.test.tsx` (invalidate/refetch, ошибка, без reload),
  `ImageReplaceModal.test.tsx` (revalidate + invalidate, закрытие), `MergeModal.test.tsx`
  (reversed merge), `MediaLayout.test.tsx` (revalidate/invalidate в onComplete, стабильность).
  Vitest 23 файла / 93 теста; oxlint 45 warnings; build и `make check` зелёные.
- Замечание: `SetVariousArtist` инвалидирует `["get-album", id]`, но route-loader данные
  страницы альбома этим ключом не покрыты (обновятся при revalidate/перезагрузке).

### T37 — удаление неиспользуемых web-зависимостей

- Из `apps/web/package.json` удалены `@recharts/devtools` и `react-is` (dependencies) и
  `vite-tsconfig-paths` (devDependencies); grep подтвердил отсутствие импортов/настройки
  (используется нативный `resolve.tsconfigPaths`). Lockfile обновлён через pnpm remove
  (`pnpm-lock.yaml` −46 строк; `react-is` остаётся транзитивно для recharts).
  `pnpm install --frozen-lockfile`, `pnpm --filter @koito/web build`, test (23 файла/93 теста),
  typecheck/lint/fmt и `make check` зелёные.

### T38 — удаление мёртвого frontend-кода

- После grep-аудита удалены компоненты `ActivityOptsSelector`, `MediaItemNote`, `PinnedItemGrid`,
  `PinnedItem`, `TopThreeAlbums`, `TopAlbums` (не `TopAlbumsCard`), дубль
  `primitives/MediaItemSkeleton`; иконки `ChartIcon`, `CheckCircleIcon`, `GraphIcon`, `HomeIcon`,
  `ImageIcon`, `MergeIcon`, `SearchIcon` (оставлен `MbzIcon`); `types/timeframe.ts` (пустой
  каталог удалён); неиспользуемые утилиты `getRewindYear`, `hexToHSL`, `blendColors`, `parseHex`,
  тип `hsl` из `utils.ts`; `THEME_KEYS` из `styles/themes.css.ts`; пустая `getExport()` из
  `api/api.ts`. Убраны закомментированные ссылки в `Home.tsx`/`ThemeHelper.tsx`.
- `getRewindStats`/интерфейс `timeframe` в api.ts оставлены (вне перечня T38). Проверки:
  test 23 файла/93 теста, typecheck, build, `make check`; oxlint 45 → 42 warnings.

### T39 — удаление неиспользуемых public-ассетов

- Grep-проверка по коду/CSS/JSX/manifest/тестам/докам подтвердила отсутствие ссылок на
  `apps/web/public/{chart,home,search}.svg`; файлы удалены. Остальные public-ассеты
  используются (`root.tsx` favicon/manifest/apple-touch, manifest PNG, `yuu.jpg`) и оставлены.
  `pnpm --filter @koito/web test` (23/93), build и `make check` зелёные.

### T40 — тесты API-слоя и media clientLoader

- MediaItems `clientLoader` (`Artist`/`Album`/`Track`) переведены с прямого `fetch` на `apiFetch`
  (T27); сообщения/статусы ошибок сохранены, Track берёт статус из `HttpError.status` с fallback
  500 и грузит альбом по `track.album_id`.
- Добавлен `api/api.test.ts`: покрыты все экспорты `api.ts` (URL/query/method/body/headers,
  FormData, merge/login/etc., API keys/redirects/aliases, `setAlbumVariousArtists`, `imageUrl`,
  `getRewindStats` без `undefined`), а в `client.test.ts` — пустой 200 и non-JSON success;
  media loaders покрыты MSW-тестом `MediaItems/loaders.test.ts` (200/ошибки, Track track→album и
  отсутствие запроса альбома при ошибке track).
- Фикстуры `artistAlpha`/`albumAlpha`/`trackAlpha` экспортированы для loader-тестов. Vitest
  25 файлов / 132 теста; oxlint 42 warnings; build и `make check` зелёные.
- Замечание: некоторые мутации в `api.ts` по-прежнему без `Content-Type: application/json`
  (зафиксировано тестами как фактическое поведение; менять в M2/T59).

### T41 — unit-тесты дат/URL/утилит и RewindPage

- `RewindPage.parseParams` экспортирован; `clientLoader` переведён с прямого fetch на `apiFetch`
  (`/apis/web/v1/summary`, query year/month; ошибка/сеть → `Response 500 "Failed to load summary"`),
  title сохранён. `RewindPage.test.tsx`: parseParams (defaults previous month/January yearly,
  year+month, year-only, month-only с границами), clientLoader (URL/query/title/ошибки), UI
  сценарий (месяцы/год, MONTHLY/YEARLY) через createRoutesStub + AppProvider.
- `utils.test.ts`: `timeSince` (fixed timers, just now/секунды/минуты/часы/дни/>суток),
  `timeListenedString`, `formatPlays`, `getRewindParams` (январь/июнь/декабрь). `countryName.test.ts`
  (legacy/обычные/lowercase/unknown/fallback), `worldMap.test.ts` (US/DE, name/path, кэш).
  `PeriodControls.test.tsx` дополнен month/week без year и сменой периода. Добавлены
  `rewindStatsFixture` и дефолтный MSW handler `/summary`.
- Vitest 29 файлов / 183 теста; oxlint 42 warnings; typecheck/build/`make check` зелёные.
- Особенности, зафиксированные тестами (не исправлялись): `timeSince` для 30с даёт "30 seconds
  ago" (just now только <1с); `RewindPage.isFuture` считает текущий месяц недоступным;
  yearly-сетка заканчивается на previous year; `navigateYear` меняет state без URL до выбора
  месяца.

## GATE M1

- Все секции M1 закрыты: `refactor/m1-api` (T09–T13), `refactor/m1-be` (T14–T26),
  `refactor/m1-fe` (T27–T41). `WriteError`/статусы/LBZ/экспорт согласованы, `api/openapi.yaml`
  покрывает 68 операций с exact route coverage, P0-баги фронта закрыты, `make check` зелёный
  (Go + web: Vitest 29 файлов / 183 теста; oxlint 42 warnings / 0 errors). Baseline M0: Go
  coverage 25.3%, oxlint 54; после M1 oxlint 42.

### T42 — разрыв зависимости sqlite → catalog

- `BuildImageList` перенесена из `internal/catalog` в `internal/models/images.go`
  (рядом с `ImageList`), туда же вынесены константы размеров изображений
  `models.ImageSizeXS..XL`; `imagecache.ImageSize*` оставлены алиасами на них, чтобы
  сохранить совместимость и не дублировать значения. Формат URL и поведение для
  `nil`/`uuid.Nil` (zero UUID) не изменены.
- Все вызовы в `internal/db/sqlite` переведены на `models.BuildImageList`, импорт
  `internal/catalog` из sqlite удалён; `internal/catalog` больше не содержит
  `BuildImageList`. Добавлены `internal/models/images_test.go` (nil/uuid.Nil/валидный
  UUID, все 5 размеров) и `internal/db/sqlite/arch_test.go` (парсит импорты пакета и
  запрещает `internal/catalog`). `go list` подтверждает отсутствие catalog в sqlite;
  `make check` зелёный.

### T43 — разрыв зависимости importer → handlers

- DTO ListenBrainz вынесены в новый пакет `internal/lbz` (`types.go`: `ListenType`,
  `SubmitListenRequest`, `SubmitListenPayload`, `TrackMeta`, `Artist`, `MBIDMapping`,
  `AdditionalInfo`); в `handlers` оставлены type/const-алиасы для совместимости.
- Общий маппер `lbz.ToSubmitListenOpts` (`parse.go`) переносит разбор payload в
  `catalog.SubmitListenOpts` с сохранением fallback-веток MBID, client, duration и
  маппинга артистов; время передаётся вызывающей стороной (`defaultTime` при нулевом
  `ListenedAt`), поля `MbzCaller`/`UserID`/`IsNowPlaying`/`SkipSaveListen`/
  `SkipCacheImage` заполняют handler/importer. `ImportListenBrainzFile` использует
  `internal/lbz`, импорт `engine/handlers` удалён.
- Добавлены `internal/lbz/lbz_test.go` (unmarshal, приоритеты/fallback, invalid UUID,
  время), `internal/importer/listenbrainz_test.go` (импорт строк, пропуск битого JSON,
  проброс ошибки SubmitListen) и `internal/importer/arch_test.go` (запрет импорта
  `engine/handlers`). `go list` подтверждает отсутствие handlers в importer; `make check`
  зелёный, oxlint 42 warnings.

### T44 — DI конфигурации

- Из production-файлов `internal/db/sqlite`, `internal/mbz`, `internal/images`,
  `internal/catalog`, `imagecache`, `internal/logger` убраны импорт/вызовы `internal/cfg`.
  Дизайн: `sqlite.New(configDir string)`; `mbz.Config{URL,UserAgent,RateLimit}` и
  `NewMusicBrainzClient(Config)`; `images.ImageSourceOpts` расширен `SubsonicURL`,
  `SubsonicParams`, `LastFMApiKey`, конструкторы клиентов принимают явные значения;
  `catalog.SubmitListenOpts`/`AssociateArtistsOpts`/`AssociateAlbumOpts` получили
  `ArtistSeparators` (при пустом значении сохраняется прежний дефолт `\s+·\s+`) и
  `ImageCache *imagecache.Cache`; `imagecache` ввёл `Cache` (`New(configDir)` + методы
  `DownloadImage`/`SaveImage`/`GetImage`/`DeleteImage`/`BuildImagePath`/
  `ForEachCachedImageID`); `logger.New(level)`/`Init(level)`, глобальный `Get()` оставлен
  до T46.
- Composition root (`engine`) собирает `sqlite`, `mbz`, `images`, `logger`,
  `imagecache`, handlers получают `*imagecache.Cache`; `lbz.ToSubmitListenOpts` и
  импортёры передают separators/cache. `internal/importer` пока читает cfg (вне T44).
- Добавлены тесты: `sqlite.New` в переданном dir, `imagecache` изоляция по dir,
  catalog separators (дефолт/кастом), mbz Config (URL/User-Agent/rate limit),
  logger.New/Init level и arch-тест `internal/catalog/arch_test.go`, запрещающий
  `internal/cfg` в production-файлах шести пакетов. `make check` и `go build ./...`
  зелёные, oxlint 42 warnings.

### T45 — внедрение image providers

- Из `internal/images` удалены глобальные `imgsrc`, `once`/`sync.Once`, `Initialize` и
  пакетные `GetArtistImage`/`GetAlbumImage`/`Shutdown`; добавлены порт `images.Provider`
  и `New(ImageSourceOpts) *ImageSource` с методами экземпляра (`GetArtistImage`,
  `GetAlbumImage`, `Shutdown`, nil-safe). CAA base URL вынесен в поле экземпляра,
  приоритеты subsonic → deezer/lastfm/CAA и логи сохранены. `ValidateImageURL`
  осталась чистой функцией.
- `catalog.SubmitListenOpts`/`AssociateArtistsOpts`/`AssociateAlbumOpts` получили
  `ImageProvider images.Provider`; `FetchMissingArtistImages`/`FetchMissingAlbumImages`
  принимают провайдера параметром; nil-провайдер безопасен. `imagecache` продолжает
  использовать чистую `ValidateImageURL`.
- `engine` создаёт `images.New(...)` в composition root, прокидывает провайдер в
  `bindRoutes` → `LbzSubmitListenHandler`, `RunImporter` и backfill-задачи, вызывает
  `Shutdown` при остановке. Импортёры принимают `ImportOptions{Store, Mbzc,
  ImageProvider, ImageCache}` и больше не создают `imagecache.New` внутри.
- Тесты: переписан `imagesrc_test.go` на экземплярный API (изоляция двух `New`,
  Shutdown, fallback), добавлен `catalog/images_test.go` с fake-провайдером
  (SubmitListen/AssociateArtists/FetchMissing, ошибка провайдера, nil), тест проброса
  провайдера в LBZ handler; arch-тест запрещает глобальный `imgsrc`/`sync.Once` и
  пакетные вызовы `images.*` в catalog. `make check` и `go build ./...` зелёные, oxlint
  42 warnings.

### T46 — удаление глобального logger и goose-глобалов

- `internal/logger`: удалены пакетная переменная `logger` и функции `Init`/`Get`; остались
  `New(level)` (экземплярный логгер), `Inject`, `NewContext`, `FromContext` (fallback без
  глобального состояния). `engine.initLogger` создаёт логгер через `logger.New(cfg.LogLevel())`;
  тесты используют явный `logger.New(...)`.
- `internal/db/sqlite`: `migrateDB` применяет embedded-миграции через изолированный
  `goose.NewProvider(goose.DialectSQLite3, db, migrations_sqlite.Files,
  goose.WithDisableGlobalRegistry(true))` + `provider.Up(context.Background())`;
  `goose.SetBaseFS`/`SetDialect`/пакетный `Up` удалены. `Provider.Close()` не вызывается,
  т.к. закрывает `*sql.DB`; БД закрывается при ошибках миграции.
- Добавлены arch-тесты `internal/logger/arch_test.go` (запрет `logger`/`Init`/`Get`) и
  расширение `internal/db/sqlite/arch_test.go` (запрет package-level `goose.*`);
  тесты sqlite покрывают версию схемы, идемпотентное переоткрытие, ошибки и параллельное
  создание 8 in-memory БД. `go test -race ./internal/db/sqlite ./internal/logger` и
  `make check` зелёные, oxlint 42 warnings.
- Замечание: `logger.New` по-прежнему выставляет `zerolog.TimeFieldFormat` (глобальная
  настройка zerolog) для сохранения формата времени; вне T46.

### T47 — внедрение cache и состояния backfill

- `internal/memkv`: удалены пакетные `Store` и `init()`; `InMemoryStore`/`NewStore`
  создаются явно. `engine` создаёт `cache := memkv.NewStore(10*time.Minute)` (закрывает
  через `defer cache.Close()`) и пробрасывает через `bindRoutes` в `StatsHandler`,
  `NowPlayingHandler`, `LbzSubmitListenHandler` и все мутирующие handler'ы
  (`PostListens`, delete/merge/purge) — `invalidateStatsCache(cache)` теперь принимает
  кэш. В `catalog.SubmitListenOpts` добавлен узкий `NowPlayingCache` (Set-интерфейс),
  nil-safe; handler передаёт общий cache, импортёры не пишут now-playing.
- `artistCountryBackfillActive`/`ArtistCountryBackfillRunning` удалены; введён
  `catalog.ArtistCountryBackfillState` (`NewArtistCountryBackfillState`, `Running`),
  `BackfillArtistCountries` принимает state и выставляет/сбрасывает active через defer;
  `GetArtistCountryCountsHandler` получает state из composition root.
- Тесты: изолированные cache в stats/now-playing/LBZ, проверка инвалидации только
  своего кэша, `now_playing_test.go` в catalog (запись/nil-safe/изоляция), тесты
  состояния backfill (active во время блокирующего fake MBZ, изоляция, сброс после
  завершения/ошибки), обновлены все handler/engine тесты. Arch-тесты запрещают
  package-level `memkv.Store`/`init()` и ссылки на удалённые глобалы.
  `make check`, `go build ./...`, `go test -race` по затронутым пакетам зелёные;
  oxlint 42 warnings.
- Замечание: handler'ы пока принимают конкретный `*memkv.InMemoryStore`; порты и
  `internal/application` — по плану T48+.

### T48 — каркас application-слоя и портов

- Создан `internal/application` с каркасами сервисов `CatalogService`, `StatsService`,
  `AuthService`, `ImageService`, `ImportExportService` и агрегатом `App`; бизнес-логика
  и handlers пока не переносились (T49–T53).
- Создан `internal/application/ports`: `Clock` + `SystemClock`, `TxManager` +
  `PassthroughTxManager` (прозрачный passthrough до T63/T64, явно помечен комментарием),
  `Cache` под memkv, агрегированные репозиторные порты (`CatalogRepository`,
  `StatsRepository`, `AuthRepository`, `ImageRepository`, `ImportExportRepository`) на
  основе существующих `db` интерфейсов, `MusicBrainzCaller` + DTO MusicBrainz (перенесены
  в ports; `internal/mbz` оставляет type-aliases и реализацию), `ImageProvider` и
  `ImageCache` с собственными opts/ImageInfo.
- В `engine/app.go` добавлен `buildApplication` — composition root собирает порты,
  адаптеры `imageProviderAdapter`/`imageCacheAdapter`, системные часы, passthrough
  TxManager и передаёт граф в `application.New`; `app` передаётся в `bindRoutes` как
  точка для T49–T53.
- Тесты: `ports_test.go` (Clock/TxManager), `application_test.go` (конструкторы/fake
  порты/сохранение зависимостей), `engine/app_test.go` (сборка графа и адаптеры),
  arch-тест `internal/application/arch_test.go` запрещает пакетам application/ports
  импортировать adapters/transport/глобалы (`engine`, `catalog`, `cfg`, `db/sqlite`,
  `export`, `imagecache`, `images`, `importer`, `logger`, `mbz`, `memkv`, `queue`,
  `summary`). `make check` и `go build ./...` зелёные, oxlint 42 warnings.
- Замечания для T49–T53: репозиторные порты пока агрегируют существующие `db`
  интерфейсы; при добавлении методов MBZ порт расширять в ports; для T52/T53 при
  необходимости добавить в `ImageCache`/`ImageProvider` методы `ParseImageSize`, `Dir`,
  `BuildImagePath`, `ForEachCachedImageID`, `ValidateImageURL`.

### T49 — CatalogService и тонкие handlers

- В `internal/application` перенесена и реализована логика CatalogService: submit listen +
  ассоциации артистов/альбомов/треков/сепараторы/redirect lookup, now-playing через
  `ports.Cache`, duration update по запросу/MBZ, `BackfillArtistCountries` (+ state active/
  iso/reset) и `BackfillTrackDurationsFromMusicBrainz`, merge artists/albums/tracks,
  delete artist/album/track/listen/purge, redirects list/update/delete, алиасы, track
  artists, update artist/album/track. Сервис работает через порты и сам инвалидирует
  stats-кэш (`ports.Cache.DeletePrefix`) после мутаций.
- `internal/catalog` оставлен только с image-функциями для T52 (`FetchMissing*`,
  `PruneOrphanedImages`, `MigrateImageCache`, `ImageSourceUserUpload`); логика
  catalog/associate/country/duration перенесена, интеграционные тесты адаптированы в
  `internal/application`.
- На `*application.CatalogService` переведены handler'ы: `post_listens`,
  `lbz_submit_listen` (транспорт/валидация/relay/singleflight остались в handler, cfg для
  relay/сепараторов), `merge`, `delete`/`delete_artist`/`delete_album`/`delete_track`,
  `redirects`, `post_artist`/`post_album`/`post_track`,
  `patch_artist`/`patch_album`/`patch_track`; `artist_countries` принимает
  `*application.ArtistCountryBackfillState`. Импортёры используют
  `ImportOptions.Catalog`; `lbz.ToSubmitListenOpts` возвращает
  `application.SubmitListenOpts`; `bindRoutes`/`engine` пробрасывают `app.Catalog`.
- Добавлены unit-тесты `catalog_service_test.go` с fake-портами (submit/associations/
  redirect/now-playing/MBZ duration, таблица мутаций, redirects, MBZ backfill/state,
  инвалидация кэша) и arch-тест `engine/handlers/arch_test.go`, запрещающий мигрированным
  handler'ам импортировать адаптеры/репозитории. `make check`, `go build ./...` и
  `go test -race` по application/engine зелёные; oxlint 42 warnings.
- Наблюдения: префикс stats-ключа пока продублирован в application и handlers (T50
  оставит один источник); инвалидация теперь может происходить чаще (на каждый listen в
  LBZ-батче и на alias/redirect-мутациях); логирование в перенесённой catalog-логике
  удалено из-за arch-запрета logger в application (при необходимости — logger-порт).
  Read-сценарии, now-playing read, image-логика и Koito-импорт остаются до T50–T53.

### T50 — StatsService и AnalyticsService

- `StatsService` реализует /stats: расчёт listens/tracks/albums/artists/time listened/
  active days/longest streak, кэш с ключом `stats_<query>_<timezone>` и TTL 30m,
  долгоживущий `singleflight.Group` (поле сервиса, повторная проверка кэша, ошибки не
  кэшируются, разные ключи не смешиваются). Префикс/ключ/инвалидация вынесены в общий
  helper application; CatalogService использует его же.
- `AnalyticsService` реализует top artists/albums/tracks, summary (логика перенесена из
  `internal/summary`, пакет удалён), listen activity (перенос `processActivity`/
  `normalizeToStep`/`addStep`, streak), countries + `BackfillActive` через общий
  `ArtistCountryBackfillState`, interest artist/album/track, item/alias/artists reads,
  now-playing (ключ `"1"`), search (включая `id:`), listens, first activity.
- Composition root: общий `BackfillState` передаётся в CatalogService и AnalyticsService;
  `Analytics` добавлен в `application.App`; `bindRoutes` больше не получает memkv напрямую.
- Мигрированы read-handler'ы: `stats`, `get_top_*`, `get_summary`, `get_listen_activity`,
  `get_listens`, `get_first_activity`, `artist_countries`, `get_artist`, `get_album`,
  `get_track`, `now_playing`, `search`; `stats_cache.go` удалён. Query/timeframe парсинг
  остался в `handlers.go` (пока использует db-типы для opts).
- Тесты: `stats_service_test.go` (cache hit/miss/TTL/ключи, singleflight, ошибки,
  invalidation), `stats_internal_test.go`, `analytics_service_test.go` (все read-сценарии),
  `engine/handlers/read_handlers_test.go` (статусы/ошибки), arch-тест расширен на
  read-handler'ы. `make check`, `go build ./...`, `go test -race ./internal/application/...
  ./engine/...` зелёные; oxlint 42 warnings.
- Наблюдения: singleflight использует контекст первого запроса (отмена лидера отменяет
  ожидающих — стандартное поведение); широкий `ports.StatsRepository` будет сужен в T63;
  `bindRoutes` можно дальше упрощать при T51–T53 (оставшиеся auth/image/export handler'ы).

### T51 — AuthService и хеширование API-ключей

- Реализован `application.AuthService`: `Login` (bcrypt, TTL 24ч/30д через `ports.Clock`),
  `Logout`, `AuthenticateSession`/`ValidateSession` (best-effort продление только
  persistent-сессий в репозитории), `AuthenticateAPIKey`/`ValidateAPIKey` (разбор
  `Token <key>`, SHA-256 hex перед lookup), `UpdateUser` (ErrInvalidInput/ErrConflict),
  `ListAPIKeys` (принудительно очищает `Key`), `CreateAPIKey` (48-символьный raw через
  crypto/rand, в БД SHA-256 hex, raw возвращается один раз), `UpdateAPIKeyLabel`,
  `DeleteAPIKey` (ownership/404), `HashAPIKey`.
- `internal/models.ApiKey.Key` стал `json:"key,omitempty"`; store не выбирает/не
  возвращает хеш в list/save, list отдаёт только metadata; создание возвращает raw key
  один раз. OpenAPI: `ApiKey` (metadata, без key) + `CreatedApiKey` (с key) для
  `POST /user/apikeys`; описания ownership/404/one-time reveal обновлены, контрактный
  тест обновлён.
- Legacy-совместимость: после goose-миграций `migrateDB` вызывает идемпотентный
  `hashLegacyAPIKeys` (конвертирует значения, не похожие на 64-hex SHA-256, в хеш;
  существующие сырые ключи продолжают работать). Добавлен тест миграции.
- `engine` создаёт default API key через `AuthService.CreateAPIKey` (в БД хеш, raw не
  логируется); `ResetPassword` использует `AuthService.UpdateUser`.
- Handlers `auth.go`/`apikeys.go` переведены на `AuthService` (без импорта db);
  middleware `Authenticate` принимает `Authenticator` и `loginGate func() bool` из
  composition root, без импорта db/cfg; cookie/CSRF/статусы/сообщения и login-gate
  поведение сохранены. Arch-тесты обновлены (`engine/handlers`, новый
  `engine/middleware/arch_test.go`).
- Frontend D06: `ApiKey` metadata и `CreatedApiKey`; `ApiKeysModal` показывает только
  label/id/created для списка, после создания выводит raw-ключ один раз в отдельном
  блоке с Copy и предупреждением (исчезает при закрытии/перезагрузке), не раскрывает
  старые ключи. Обновлены `apps/web/api/api.ts`, тесты и MSW; добавлен
  `ApiKeysModal.test.tsx`.
- Тесты: `internal/application/auth_service_test.go` (login/session/refresh/API key
  hash/list/ownership/login gate/update user), store миграция legacy, обновлены
  handler/middleware/engine/long/route/openapi/CORS тесты. `make check`, `go build ./...`,
  `go test -race` по application/sqlite/engine зелёные; web 31 файл / 188 тестов,
  oxlint 42 warnings; Redocly valid (3 warnings).
- Breaking change: клиенты, ожидавшие `key` в list-ответе, должны брать raw-ключ только
  из `POST /user/apikeys`; миграция при открытии хеширует любое значение в
  `api_keys.key`, не являющееся 64-hex.

### T52 — ImageService и тонкие image-handlers

- `application.ImageService` реализует замену изображений артиста/альбома (URL/upload,
  валидация, кэш, обновление БД, удаление старого, `ImageSourceUserUpload="User Upload"`),
  получение изображения (cache hit; miss → `GetImageSource` → долгоживущий
  `singleflight.Group` → `DownloadImage` → повторный `GetImage`; ошибка загрузки → default
  SVG; `ErrNotFound`), а также фоновые задачи `PruneOrphanedImages`,
  `FetchMissingArtistImages`, `FetchMissingAlbumImages`, `MigrateImageCache`.
  Ошибки с HTTP-сообщениями/статусами представлены `ImageError{Message, Internal}`.
- Порты расширены: `ImageProvider.ValidateImageURL`; `ImageCache.Dir`,
  `BuildImagePath`, `ForEachCachedImageID`, `ParseImageSize`; добавлен `ports.ImageSize`
  с `Width()`; адаптеры в `engine/app.go` обновлены.
- `engine/handlers/replace_image.go`/`image_handler.go` стали тонкими (только HTTP/
  multipart/ответы/заголовки), без импортов `db`/`catalog`/`imagecache`/`images`;
  `bindRoutes` больше не принимает `imageCache` (db оставлен для ExportHandler до T53);
  startup-задачи `engine` вызывают `app.Images.*`, `imageProvider.Shutdown` сохранён.
- `internal/catalog` удалён полностью; arch-проверки перенесены в
  `internal/application/arch_production_test.go` и `engine/handlers/arch_test.go`.
  Добавлены `image_service_test.go` (fake repo/provider/cache на все сценарии) и
  `engine/handlers/image_handlers_test.go` (multipart URL/upload, ошибки, default SVG,
  cache headers). `make check`, `go build ./...`, race по application/engine зелёные;
  web 31 файл / 188 тестов; oxlint 42 warnings.
- Замечания: логирование перенесённой catalog-логики опущено (arch-запрет logger в
  application); `PruneOrphanedImages` сохраняет исходное поведение — ошибка
  `ImageHasAssociation` трактуется как отсутствие ассоциации и удаляет файл (риск при
  временном сбое БД, зафиксировано тестом); `sqlite.GetImageSource` при отсутствии
  строки возвращает `("", nil)`, поэтому путь miss приводит к ошибке download/fallback
  SVG, как и раньше.

### T53 — ImportExportService и тонкий ExportHandler

- В `internal/application` реализован `ImportExportService`: `ExportData` (JSON-формат
  `KoitoExport` 1:1, пагинация `GetExportPage` limit 1000 по `lastTime`/`lastTrackId`,
  `exportedAt` через `ports.Clock`, обработка ошибок записи/маршалинга/стора) и импорт
  (`ImportDirectory`, `ImportSpotifyFile`, `ImportMalojaFile`, `ImportLastFMFile`,
  `ImportListenBrainzExport`/`File`, `ImportKoitoFile`, `finishImport`, окно импорта,
  throttle). LastFM/Spotify/Maloja/ListenBrainz используют `ListenSubmitter`
  (`CatalogService.SubmitListen`), Koito-импорт работает через
  `ports.ImportExportRepository`. Конфигурация (`ConfigDir`, throttle, import window,
  fetch images during import, artist separators) приходит явно через
  `ImportExportConfig` из composition root.
- Удалены `internal/importer` и `internal/export`; `internal/lbz` оставлен как DTO-пакет
  без импорта application, `ToSubmitListenOpts` перенесён в
  `internal/application/lbz.go`; `UpdateDirectory` ловит panic, ошибки файлов
  агрегируются через `errors.Join`, успешные файлы переносятся в `import_complete`.
- `engine/handlers/export.go` стал тонким (`ExportHandler(svc ExportService)`): lazy
  writer, заголовки/статусы и JSON-ошибки сохранены, импорты db/export удалены.
  `engine/app.go` передаёт `ImportExportConfig`/Clock/etc.; `engine/engine.go` startup
  вызывает `app.ImportExport.ImportDirectory(ctx)` (экспортируемый `RunImporter` удалён);
  `bindRoutes(r, ready, app)` больше не принимает db.
- Тесты: `importexport_test.go` (экспорт/пагинация/ошибки/Clock), `importexport_import_test.go`
  (все форматы, окно/throttle, skip/invalid, dispatch, finishImport, ошибки, фейковые
  сервисы), `importexport_internal_test.go`, `lbz_test.go` (перенесён маппинг LBZ),
  round-trip export→import на temp SQLite; обновлены engine/handler/arch-тесты.
  `make check`, `go build ./...`, `go test -race` по application/engine зелёные;
  oxlint 42 warnings.
- Замечание: формат агрегированных ошибок импорта отличается от прежних отдельных
  логов, но обработка всех файлов и перемещение сохранены.

### T62 — расширение unit- и handler-контрактных тестов

- Новые тесты: `engine/handlers/catalog_crud_test.go` (CRUD/мутации каталога, алиасы,
  primary, артисты трека, `POST /listens`, `DELETE /data`), `handlers_test.go`
  (`OptsFromRequest`/`TimeframeFromRequest`/`parseTZ`), `server_cfg_test.go`
  (`/config`, `HealthHandler`), `engine/middleware/middleware_test.go` (RequestID, Logger,
  фильтр пароля, recover panic → JSON 500), `application/analytics_activity_internal_test.go`
  (`normalizeToStep`/`addStep`/`processActivity`), `application/image_internal_test.go`.
- Расширены `read_handlers_test.go` (успех/ошибки/валидация всех read-хендлеров, top
  albums/tracks, search/id:, interest, listen-activity параметры/шаги/TZ, stats error,
  summary), `redirects_test.go`, `merge_test.go`, `artist_countries_test.go`,
  `delete_test.go`, `export_test.go` (частичная ошибка экспорта после старта) и тесты
  application-сервисов (ошибки портов, nil-ветки, StepYear, Associate fallback,
  UpdateAlbum various artists).
- Два минимальных исправления, найденных тестами: `analytics_activity.go` получил
  ветки `db.StepYear` в `normalizeToStep`/`addStep` (ранее year-шаг разворачивался в
  дневные бакеты); `middleware.RequestIDHook` читает `requestIDKey` вместо строки
  `"requestID"`.
- Покрытие: `internal/application` 89.8% → 93.6%, `engine/handlers` 50.9% → 97.8%,
  `engine/middleware` 51.1% → 100%, `engine` 76.8%. `make check`, `go build ./...`,
  `go test -race` (application/engine) и `-count=3 -shuffle=on` (application/handlers/
  middleware) зелёные; oxlint 42 warnings.
- Наблюдения (зафиксированы тестами, не исправлялись): `TestNowPlaying` в `engine`
  зависит от порядка тестов (`-shuffle=on ./engine` падает из-за общего состояния
  now-playing — вне T62); `matchArtistsByMBIDMappings` делает двойной `UpdateArtist` при
  nil `MbzID`; `OptsFromRequest` парсит `period` в неиспользуемую переменную и не
  клампит `limit <= 0`; fallback `Local`→UTC в `listen-activity` зависит от
  `Location.String()`; `GET /top/*` на ошибку store отдают 400, interest-хендлеры
  отдают текст ошибки — текущий контракт до T73; `RequestIDHook` пока не подключён к
  логгеру.

### T54 — генерация TypeScript-типов из OpenAPI

- В `apps/web/package.json` добавлены runtime `openapi-fetch@^0.17.0` и dev
  `openapi-typescript@^7.13.0`, скрипт `api:gen` (`openapi-typescript
  ../../api/openapi.yaml -o app/shared/api/generated/schema.d.ts`); lockfile обновлён.
- Сгенерирован `apps/web/app/shared/api/generated/schema.d.ts` (68 операций,
  `CreatedApiKey`/обновлённые схемы T51). Generated-каталог исключён из `oxlint` и
  `oxfmt`, чтобы стиль генератора не конфликтовал с форматтером и не добавлял warning'ы.
- В `Makefile` добавлена цель `api.gen.ts`; в CI web-job добавлены генерация типов и
  ранняя drift-проверка `git diff --exit-code -- .../schema.d.ts` (полноценный
  read-only `api.check` — T78). Повторный запуск генерации не меняет файл.
- Проверки: typecheck (TS 6.0.3), lint (42 warnings / 0 errors), fmt:check, test
  (31 файл / 188 тестов), build, `make check` зелёные; `openapi-fetch.createClient`
  импортируется. Коммит `f161cca`.

### T55 — единый типизированный API-клиент

- Создан `apps/web/app/shared/api/client.ts`: `createClient(options?)` оборачивает
  `openapi-fetch` (`Client<paths>`) с абсолютным base URL (`VITE_API_BASE_URL` →
  `window.location.origin` → `http://localhost:3000`; явный `baseUrl` имеет приоритет),
  инжектируемым `fetch`, `credentials: same-origin`, нормализацией сетевых/abort ошибок в
  `ApiError` (`status=0`, `aborted`, `cause`).
- `ApiError` + `unwrap(result)`/`toApiError`: 2xx JSON → типизированные данные,
  204/пустой 200 → `undefined`, 4xx/5xx JSON `{error}`/plain/legacy JSON-string/пустое
  тело → нормализованный `ApiError` (`status`,`body`,`message`); non-JSON 2xx и
  сетевые/abort ошибки не дают `SyntaxError`. JSON-мутации сериализуются в JSON с
  `Content-Type: application/json`; `FormData`/`Blob`/`URLSearchParams`/string
  передаются без изменений (boundary сохраняется). `paths`/`components`/`operations`
  и доменные алиасы (`Artist`, `Album`, `Track`, `Listen`, `ApiKey`, `CreatedApiKey`,
  `Config`, `User`, `Stats`, `SearchResponse`, `RewindStats`, DTO запросов и LBZ и т.д.)
  реэкспортированы из generated schema.
- Добавлен `client.test.ts` (13 smoke-тестов): base URL, path/query, headers/credentials,
  JSON POST/Content-Type, multipart FormData boundary, 204/пустой 200, JSON/plain/legacy/
  пустые ошибки, non-JSON 2xx, network reject, pre-abort/AbortError, cause. Vitest —
  32 файла / 201 тест; typecheck/lint (42 warnings)/fmt/build/`make check` зелёные.
- Замечания для T56–T58: `openapi-fetch` не бросает HTTP-ошибки — использовать
  `unwrap(await client.GET(...))`; для multipart `FormData` пока требуется приведение к
  `ImageUploadRequest` (отдельный helper вне T55); при другом origin для cookie-сессии
  нужен явный `credentials: "include"`.

### T56 — простые React Query-чтения на типизированный клиент

- В `shared/api/client.ts` добавлены singleton `apiClient = createClient()` и тип `Period`.
- На `apiClient.GET(...)` + `unwrap(...)` переведены чтения: `ArtistAlbums` (top albums
  с `period=all_time`, `limit=99`, `artist_id`), `AllTimeStats` (`/stats`),
  `InterestGraph` (switch по `artist|album|track` для `/interest`), `TopAlbumsCard`,
  `TopArtistsCard`, `TopTracks`, `ActivityGrid` (`/listen-activity`), `LastPlayed`
  (`/listens` и `/now-playing`, сужение union по `currently_playing`). Query keys,
  параметры, loading/error/empty UI и разметка сохранены.
- `ListensTable`/`TopItemList` обновлены по типам из generated client (в `TopItemList`
  временно `unknown` из-за legacy-форм route-загрузчиков до T58/T59).
- Мутация `deleteListen` в `LastPlayed` и `AliasManager`/`ApiKeysModal` чтения/мутации
  осознанно оставлены на старом `api/api.ts` до T57/T58/T59.
- Добавлен `migratedReadQueries.test.tsx` (6 тестов: ArtistAlbums данные/ошибка,
  TopArtistsCard query params, InterestGraph artist/album/track путь/параметры/ошибка).
  Vitest — 33 файла / 207 тестов; typecheck/lint (42 warnings)/fmt/build/`make check`
  зелёные. Коммит `8e58997`.
- Замечание: singleton `apiClient` фиксирует base URL при импорте модуля; тесты с
  кастомным `fetch` создают отдельный инстанс через `createClient({ fetch })`.

### T57 — прямые fetch на типизированный клиент

- `AppProvider` (`/user`, `/first-activity`, `/config`) переведён на `apiClient.GET` +
  `unwrap` с сохранением config error/Retry, обработки 401/non-JSON/null и контекста;
  `updateCheck` использует новый `fetchExternalJson` из `shared/api/client.ts` (URL
  GitHub не изменён, ошибки нормализуются в `ApiError`).
- `RewindPage.clientLoader` использует типизированный `GET /apis/web/v1/summary` с
  `params.query` (undefined month не отправляется), сохраняя title/parseParams/ошибку
  `Response 500`; `Rewind`/`RewindTopItem` отвязаны от legacy-типов.
- `WorldMapPage`: оба fetch (`/artist-countries`, `/artist-countries/{country}/artists`)
  переведены на `apiClient.GET` с `signal`; сохранены фильтрация пустых timeframe-
  параметров, порядок params, q/page/limit, abort/cleanup, таймер backfill, UI.
- `ArtistManager`: read album/track artists, PATCH primary, POST/DELETE track artists
  через generated client с сохранением queryKey/инвалидации/UI; неподдерживаемый тип
  возвращает ошибку. `SetVariousArtist`: GET/PATCH `/album/{id}` через `apiClient`+
  `unwrap`, сохранены queryKey/state/тексты. `ExportModal`: `GET /export` через
  `apiClient.GET(..., { parseAs: "blob" })` + `unwrap`, скачивание `koito_export.json`
  сохранено.
- Добавлены тесты `ExportModal.test.tsx`, `WorldMapPage.test.tsx`,
  `ArtistManager.test.tsx`, дополнен `updateCheck.test.ts`. Прямой `fetch` вне
  `shared/api` в production-коде `app` отсутствует (кроме legacy `apps/web/api/client.ts`,
  удаляемого T59); chart/media-загрузчики всё ещё используют старый `apiFetch` до T58.
  Vitest — 36 файлов / 214 тестов; typecheck/lint (42 warnings)/fmt/build/`make check`
  зелёные. Коммит `3e2fc8c`.
- Замечания для T58–T59: `ComboBox`/`SearchResponse` пока используют legacy
  `api/api.ts`; `SetVariousArtist`/`ArtistManager`/`WorldMapPage` сохраняют ручной
  `setLoading`/`useEffect` до T58; legacy-типы/функции в `api/api.ts` удаляются T59.


### T58 — лоадеры и мутации через React Query

- Route `clientLoader` в `MediaItems/{Album,Artist,Track}` и чартах заменены на
  `useQuery` с типизированным `apiClient` (Track грузит трек, затем альбом); `chartLoader.ts`
  оставлен только парсером query-параметров, `ChartLayout` использует `useQuery` вместо
  `useFetcher`, `RewindPage` читает summary через query без мутации DTO. `AppProvider`
  переведён на `useQuery` для user/config/first-activity/update-check; `QueryClientProvider`
  поднят в `AppProviders.tsx`.
- Убраны оставшиеся `useEffect(fetch)` и ручные `setLoading`: `RedirectsPage`,
  `WorldMapPage`, `About`, `ComboBox`, `MergeComboBox`, `SearchModal`. Общие типизированные
  операции вынесены в `shared/api/operations.ts` (search, merge, image upload, delete,
  listen, aliases, MBZ id, export).
- Мутации переведены на `useMutation` с инвалидацией query-кэша: API-ключи, алиасы,
  артисты, various artist, MBZ ID, login/logout/account, удаление, listen add/delete,
  merge/track merge, image replace/drop, export. Тесты компонентов обновлены под
  QueryClient/моки; `loaders.test.ts` проверяет маршруты через рендер с MSW.
- Проверки: `make check` зелёный; Vitest 36 файлов / 209 тестов; oxlint 0 errors,
  30 warnings; typecheck/fmt/build зелёные. Legacy `apps/web/api/*` остаётся до T59
  (type-only импорты в `MediaItem.tsx`/`AlbumDisplay.tsx` и старый `apiFetch` в
  `apps/web/api/client.ts`).


### T59 — удаление legacy API-слоя

- Удалены `apps/web/api/{api.ts,client.ts,api.test.ts,client.test.ts}` (старый god-file
  `api.ts`, `apiFetch`/`handleJson`/`HttpError`, ручные типы и их legacy-тесты); каталог
  `apps/web/api` удалён, `api/**` убран из `vitest.config.ts` (`include` и
  `coverage.include`).
- Оставшиеся импорты переведены на `~/shared/api/client` и generated-типы:
  `MediaItem`/`AlbumDisplay`/`MediaLayout.test` (тип `ImageList`/`Artist`),
  `ArtistLinks` (`SimpleArtist`), `TopItemList` (paginated-ветки без `unknown` и кастов),
  `RewindTopItem` (`RankedArtist`), `ChartLayout` (`PaginatedAlbumsResponse`).
  `test/mocks/fixtures/index.ts` переведён на доменные типы клиента (`duration` у
  треков, строковые `start_time` в activity).
- Grep: в production `apps/web/app` нет прямого `fetch(` вне `shared/api/client.ts`;
  импортов `api/api`, `api/client`, `handleJson`, `apiFetch`, `HttpError` в `apps/web`
  нет. Единственный прямой `fetch(` остался в `apps/web/test/infra.test.tsx` — это
  инфраструктурный тест самого MSW.
- Проверки: `make check` зелёный; Vitest 34 файла / 160 тестов (уменьшение из-за
  удаления legacy-тестов `api/*`), oxlint 0 errors / 29 warnings; typecheck/fmt/build
  зелёные.


### T60 — тесты API-клиента/операций и медиа-маршрутов

- Новый `app/shared/api/operations.test.ts` (29 тестов на MSW): `search`,
  `replaceImage` (multipart FormData для artist/album, boundary, неподдерживаемый тип),
  merge artists/albums/tracks (path target id, `merge_from_id`, `replace_image`,
  `create_redirect`, 204 и 200 conflict), listens (`unix` в секундах, `client`,
  delete), `deleteCatalogItem`, `updateMusicBrainzId`, aliases (CRUD, DELETE с телом,
  primary, ошибки типов).
- `app/routes/MediaItems/loaders.test.ts` переименован в `loaders.test.tsx` и
  расширен до 8 MSW-тестов с реальными `MediaLayout`/`AppProviders`: artist
  (загрузка/ошибка), album (ссылка на артиста `/artist/101`, ошибка), track (порядок
  track → album, ссылки на альбом/артиста, ошибки track/album и отсутствие запроса
  альбома при ошибке трека).
- `app/shared/api/client.test.ts` дополнен проверками проброса `ApiError` из
  `fetch` и `fetchExternalJson` (JSON, 204, non-JSON 2xx, non-JSON ошибка, сеть).
- Замечание: multipart с реальным `File` через сетевой слой в jsdom не проверяется
  (jsdom-`Blob` падает при чтении в `FormData`); покрыты поля FormData и существующие
  `File`-тесты `ImageDropHandler`/`client.test.ts`; смена сериализации FormData
  может потребовать отдельного browser-теста.
- Проверки: `make check` зелёный; Vitest 35 файлов / 193 теста; oxlint 0 errors,
  29 warnings; typecheck/fmt зелёные; production-код не менялся.


### T61 — сценарные тесты Rewind, поиска и настроек/темы

- Rewind: `routes/RewindPage.test.tsx` расширен 3 тестами (фиксированное время):
  рендер summary из fixture с Top Artist/Album/Track, переключение показа
  time listened, недоступные будущие месяцы/`Next year`, переходы по годам в
  `YEARLY` и возврат в `MONTHLY` с проверкой `?year=...&month=...`, пустой summary.
- Поиск: новый `components/modals/SearchModal/SearchModal.test.tsx` (5 MSW-тестов):
  typed `GET /search?q=...`, artists/albums/tracks и ссылки, переход на `/artist/:id`
  с закрытием модалки, `id:`-поиск, Escape/очистка/повторное открытие, клик вне
  модалки, ошибка 500 без результатов.
- Настройки/тема: новый `components/modals/SettingsModal.test.tsx` (4 MSW-теста):
  config/user, default-тема, вкладки залогиненного, переключение на Varia
  (`data-theme`, `localStorage`, `bgcolor`), Reset, Escape; сохранённая тема и
  custom-theme JSON с очисткой CSS-переменных; вкладка API Keys (список, создание
  ключа и инвалидация/обновление); out-сценарий (скрытие API Keys/Export, форма
  входа). Добавлены `searchResponseFixture`/дефолтный MSW-хендлер `/search` и очистка
  inline-style `documentElement` в `test/setup.ts`.
- Проверки: `make check` зелёный; Vitest 37 файлов / 205 тестов; oxlint 0 errors,
  28 warnings; typecheck/fmt зелёные; production-код не менялся. E2E/визуальные
  цвета вне рамок T61.

---

## GATE M2

- Все задачи M2 закрыты: backend `T42–T53`, `T62` (ветка `refactor/m2-be`) и
  API/frontend `T54–T61` повторно выполнены через субагентов в ветке `refactor/m2-fe`
  (T58–T61 пересобраны после сброса ручных коммитов; T54–T57 сохранены).
- Границы backend: `internal/catalog`, `internal/importer`, `internal/export` удалены;
  `go list ./...` не содержит этих пакетов; `internal/application` зависит от портов/
  моделей/stdlib и покрыт arch-тестами; handlers не вызывают store/адаптеры напрямую
  (остался только импорт `internal/db` в `handlers.go` ради типов query-opts до
  T69/T73; `cfg` в cookie/LBZ/static handlers — транспортная конфигурация до T73);
  `PassthroughTxManager` оставлен до T63/T64. Backend-проверки M2 и arch-тесты
  зелёные, `make check` зелёный.
- Границы frontend/API: один типизированный клиент `shared/api/client.ts` (+
  `operations.ts`), generated `shared/api/generated/schema.d.ts`, React Query для
  чтений/мутаций/инвалидации, route `clientLoader` заменены на `useQuery` (T58);
  старый `apps/web/api/*` удалён (T59); прямых `fetch(` в production `apps/web/app`
  вне `shared/api` нет (единственный `fetch(` в `test/infra.test.tsx` — тест MSW).
  Мутации на `useMutation` с инвалидацией; Vitest 37 файлов / 205 тестов; oxlint
  0 errors / 28 warnings (baseline M0 54 → M1 42 → M2 28).
- Технические замечания для M3: `RequestIDHook` исправлен, но не подключён к логгеру;
  `TestNowPlaying` в `engine` зависит от порядка тестов (`-shuffle=on ./engine` падает);
  `OptsFromRequest` не клампит `limit <= 0`/игнорирует `period`; `GetImageSource` при
  отсутствии строки возвращает `("", nil)`; `PruneOrphanedImages` при ошибке
  `ImageHasAssociation` удаляет файл; логирование перенесённой catalog-логики опущено
  из-за arch-запрета logger в application; `PassthroughTxManager` → T63/T64.
  Мультипарт с реальным `File` через сетевой слой в jsdom не проверяется (см. T60).


## M3

### T63 — repository-порты, Querier/TxManager/UnitOfWork

- В `internal/application/ports/repositories.go` введены узкие repository-порты по
  сущностям (`ArtistRepository`, `AlbumRepository`, `TrackRepository`,
  `TrackRedirectRepository`, `ListenRepository`, `UserRepository`, `ImageRepository`,
  `ExportRepository`, `DataRepository`); сервисные порты собраны из них,
  `StatsRepository`/`ImportExportRepository` сужены до реально используемых методов.
- `ports/tx.go`: `Querier`, `TxManager`, `UnitOfWork`, `Repositories`. В
  `internal/db/sqlite/tx.go` реализованы активная транзакция через `context`,
  `WithinTx` с commit/rollback/panic-rollback, вложенные транзакции через
  `SAVEPOINT`, `UnitOfWork()`/`Repositories()`. SQLite-репозитории переведены на
  `conn(ctx)`/`beginTx(ctx)` без обращений к пулу внутри tx.
- Composition root (`engine/app.go`, `engine/engine.go`) передаёт sqlite
  `TxManager` вместо `PassthroughTxManager`. Добавлены
  `internal/db/sqlite/tx_test.go` и `ports_test.go` (commit/rollback/panic,
  вложенные savepoint, откат метода, `UnitOfWork`, совместимость `*sql.DB`/`*sql.Tx`
  с `Querier`).
- Проверки: `make check` и `go test -race ./internal/db/sqlite/... ./internal/application/... ./engine/...`
  зелёные; Vitest 37 файлов / 205 тестов.


### T64 — атомарные составные операции через UnitOfWork

- В `CatalogService` через `withinTx`/UnitOfWork переведены: `SubmitListen` (создание
  артистов/альбома/трека, связей, обновление длительности и сохранение listen),
  `MergeArtists`/`MergeAlbums`/`MergeTracks`, `DeleteArtist`/`DeleteAlbum`/`DeleteTrack`,
  `PurgeAllData`. В `ImportExportService.ImportKoitoFile` весь импорт listen-записей
  выполняется одной транзакцией, файл переносится в `import_complete` только после
  commit.
- В sqlite `MergeAlbums` читает `artistsForRelease` через активную транзакцию, без
  обращений к пулу внутри tx.
- Тесты отката/атомарности: `TestSubmitListenRollsBackOnFailure`,
  `TestImportKoitoFileRollsBackOnMidImportFailure`,
  `TestMergeAlbumsRollsBackOnMidOperationFailure`,
  `TestMergeAlbumsNoDeadlockOnSingleConn`, `TestDeleteTrackRollsBackOnFailure`.
- Проверки: `make check` и `go test -race` по `internal/application`,
  `internal/db/sqlite`, `engine` зелёные; Vitest 37 файлов / 205 тестов.


### T65 — типизированные ошибки и аудит rows в sqlite

- Transport-facing `ErrNotFound`/`ErrConflict`/`ErrInvalidInput` вынесены в
  `internal/application/errors.go`; разрозненные объявления убраны. Handlers
  маппят `ErrNotFound` → 404, `ErrConflict` → 409 (`engine/handlers/errors.go`);
  удаление отсутствующего listen теперь 404.
- SQLite: проверки `RowsAffected` возвращают `ErrNotFound` для delete/update/alias/
  merge/redirect/session/listen; нарушения уникальности (MBID, username, API key) —
  `ErrConflict`; `GetImageSource`/`GetFirstListenUnix` возвращают `ErrNotFound` вместо
  `("", nil)`/`sql.ErrNoRows`; Update-методы проверяют существование и `RowsAffected`;
  тестовые `Exec`/`RowExists`/`Count`/`QueryRow` переведены на `*Context`.
- Аудит rows исправил: вложенные запросы при открытых `rows` на `MaxOpenConns(1)`
  (`GetExportPage`, `GetTopAlbumsPaginated`, `GetTopTracksPaginated`, `SearchAlbums`,
  `SearchTracks`, `artistsWithAliasesForTrack`), незакрытие rows на ранних выходах и
  игнорирование ошибки закрытия/`rows.Err()` (`Save*Aliases`, `SetPrimary*Alias`,
  `MergeTracks`, `AlbumsWithoutImages`, `GetExportPage`), отсутствие `rows.Err()` в
  `GetActiveDays`, неверный префикс ошибки; `hashLegacyAPIKeys` — безопасное закрытие.
- Тесты: расширены sqlite store-тесты на NotFound/Conflict, новые `listen_test.go`,
  тесты `GetImageSource`, handler-контракты 404/409, регрессия `MaxOpenConns(1)`.
- Проверки: `make check` и `go test -race` по sqlite/application/engine зелёные;
  Vitest 37 файлов / 205 тестов.


### T66 — single-user alignment по D01

- Явно зафиксирована single-user модель без multi-user изоляции и без миграций:
  добавлена константа `models.SingleUserID = 1` с документацией; импортёры
  используют её вместо магической `1`; now-playing переведён на единый глобальный
  cache-ключ из `SingleUserID` (раньше запись шла по `opts.UserID`, чтение — по `"1"`).
- Добавлены `docs/refactor/single-user-alignment.md` и комментарии в sqlite/application:
  чтения каталога/ленты/статистики installation-wide, ownership сохранён для API-ключей,
  сессий, удаления listens и экспорта.
- Тесты ownership/export: `TestGetExportPageFiltersByOwner`,
  `TestExportData_OnlyAuthenticatedUsersListens`, `TestSessionOwnership`,
  `TestListenReadsAreInstallationWide`, `TestSubmitListen_NowPlayingUsesSingleUserKey`;
  обновлены проверки импорта и handler-тест экспорта. Миграции и API-контракт не менялись.
- Проверки: `make check` и `go test -race` по application/sqlite/handlers зелёные;
  Vitest 37 файлов / 205 тестов.


### T67 — устранение N+1 в summary/списках/топах

- Устранены N+1: `AnalyticsService.GenerateSummary` (было 30+ запросов, стало
  фиксированные 16 через батчевые `GetArtistStats`/`GetAlbumStats`/`GetTrackStats`),
  `GetListensPaginated` (3 запроса через JOIN image и батч артистов),
  `GetTopAlbumsPaginated`/`AlbumsWithoutImages` (2), `GetTopTracksPaginated`/`SearchTracks`
  (2), `SearchAlbums` (2), `GetExportPage` (5), `ArtistsWithoutImages` +
  `FetchMissingArtistImages` (3 запроса на страницу backfill), `PruneOrphanedImages`
  (батчевый `ImagesWithAssociations`). `ListTrackRedirects` и раньше был одним запросом.
- Добавлен считающий `database/sql`-драйвер поверх `modernc.org/sqlite` и
  `internal/db/sqlite/query_count_test.go`: табличные тесты для списков/топов/поиска/
  экспорта (`N=1` и `N=5`), summary (16 запросов), image backfill (3), associations (1).
- Проверки: `make check` (golangci-lint 0 issues) и `go test -race` по
  sqlite/application/handlers/engine зелёные; Vitest 37 файлов / 205 тестов.


### T68 — GetActiveDays с таймзоной и rows.Err

- `GetActiveDays` группирует прослушивания по локальным календарным дням через
  `time.Unix(...).In(loc)` (при `nil` — UTC), конец сегодняшних суток считается от
  `now.In(loc)` и исключается через `listened_at < endOfToday`; корректны
  положительные/отрицательные/дробные смещения и DST-переходы. Сохранены
  `rows.Err()`, `rows.Scan` и `defer closeRows`; для детерминированных тестов
  выделен внутренний `getActiveDays(ctx, tz, now)`.
- `listen_activity_test.go`: табличные тесты UTC, `nil`, Tokyo (+9), New York
  (зима/лето), Kolkata (+5:30), Kathmandu (+5:45), -3:30, границы суток, DST
  spring/fall; тесты ошибки `rows.Err()` с проверкой закрытия и отменённого контекста.
- Проверки: `make check` и `go test -race` по sqlite/application/handlers/engine
  зелёные; Vitest 37 файлов / 205 тестов.
- Замечание: при большой истории запрос читает все `listened_at` до конца текущих
  суток вместо агрегации в SQL — цена точного учёта DST и дробных смещений.


### T69 — валидация query-опций, tz и единые 400

- `OptsFromRequest`: `limit` по умолчанию 100, явный — целое `1..500`, иначе 400
  (без молчаливого clamp); `page` по умолчанию 1, `0` оставлен переходным алиасом 1
  (UI ещё шлёт `page=0`), отрицательные/нечисловые → 400; `period` —
  `day|week|month|year|all_time` без учёта регистра, неизвестный → 400, отсутствие —
  пустой period; `year >= 1`, `month 1..12`, `week 1..53`, `artist_id`/`album_id`/
  `track_id > 0` (int32), `from`/`to` int64. Мёртвый разбор period удалён, используется
  единый `TimeframeFromRequest`.
- `parseTZ`: приоритет `KOITO_FORCE_TZ` → query `tz` → cookie `tz` → локальная зона;
  невалидный явный query `tz` → 400, невалидный cookie игнорируется с fallback на
  локальную зону; поддерживаются IANA-имена и legacy-overrides.
- Валидация listen-activity (`step` default day, range default 12, month без year → 400),
  interest `buckets >= 1`; все read-хендлеры возвращают единый JSON 400 через
  `utils.WriteError`. Обновлены OpenAPI-описания параметров и generated `schema.d.ts`.
- Табличные тесты `OptsFromRequest`, `TimeframeFromRequest`/`parseTZ`, listen-activity,
  interest, сквозные 400 по read-хендлерам. Проверки: `make check` и `go test -race`
  engine/handlers зелёные; Vitest 37 файлов / 205 тестов.
- Замечание: ветка `KOITO_FORCE_TZ` отдельным тестом не покрыта (у `cfg` нет тестового
  сеттера `forceTZ`).


### T70 — пул SQLite и WAL под нагрузкой

- Замеры: исходный `sqlite.New` (WAL + `busy_timeout=5000`, без лимита пула,
  deferred tx) под смешанной нагрузкой давал `SQLITE_BUSY`/`SQLITE_BUSY_SNAPSHOT`
  (~2757 ошибок); `MaxOpenConns(1)` ошибок не давал, но сериализовал чтения/записи
  (~2510 ops/s); `_txlock=immediate` убрал ошибки блокировок. Итоговый бенчмарк:
  production-пул 8 быстрее `MaxOpenConns1` примерно в 1.8× без ошибок.
- Решение: в production `sqlite.New` добавлены `_txlock=immediate`,
  `SetMaxOpenConns(8)`, `SetMaxIdleConns(8)`; WAL/`foreign_keys`/`busy_timeout`
  сохранены. `NewInMemory` оставлен с `MaxOpenConns(1)` для in-memory shared-cache и
  изоляции тестов.
- Добавлены `sqlite_load_test.go` (конкурентный тест + бенчмарк) и
  `docs/refactor/sqlite-pool-decision.md`; ограничение — нет retry при ожидании
  write-lock дольше `busy_timeout`. Проверки: `make check`, `go test -race` по
  sqlite/application/engine, новые тесты `-race -count=5` зелёные.


### T71 — HTTP DTO и мапперы domain → DTO

- Создан `internal/transport/http/dto`: `catalog.go` (Artist/Album/Track/SimpleArtist/
  SimpleTrack/Alias/ImageList/TrackRedirect, ranked/paginated мапперы), `pagination.go`
  (generic Ranked/Paginated + мапперы), `listens.go` (Listen, activity, first-activity,
  NowPlaying), `stats.go` (Stats/Summary/ArtistCountries/Interest/Search), `errors.go`
  (`ErrorResponse`, `ErrorFromMessage`, `MapError`).
- Поля/nullable/`omitempty` соответствуют `api/openapi.yaml`; `internal/models`/DB-типы не
  встраиваются и не алиасятся; nil-коллекции нормализуются в `[]`; мапперы не разделяют
  изменяемое состояние с моделями. Unit-тесты мапперов/JSON на все файлы; handlers пока
  не переключены (T72). Проверки: `make check`, `go test -race` по dto, arch-тесты
  зелёные.


### T72 — handlers на DTO и контрактные тесты

- Catalog/media (`get_artist/get_album/get_track`), списки/топы/сводка, статистика/
  активность/поиск/countries/redirects/now-playing, auth/API-ключи переведены на
  `internal/transport/http/dto`; добавлен `dto/auth.go` (`User`, `ApiKey`,
  `CreatedApiKey`, list без `key`, create с одноразовым raw `key`).
- Исключения до T73: `handlers.go` пока импортирует `internal/db` для query-opts;
  `export.go` использует `models.User` для контекста auth/streaming (не JSON-домен);
  middleware `GetUserFromContext` возвращает `*models.User`.
- Добавлены `dto/auth_test.go` и `handlers/dto_contract_test.go` (JSON-контракт DTO,
  `[]` вместо `null`, отсутствие пароля/лишних полей); обновлён
  `artist_countries_test.go`. Проверки: `make check` и `go test -race` по dto/
  application/handlers/engine зелёные; Vitest 37 файлов / 205 тестов.


### T73 — централизованные HTTP-ошибки и валидация

- Введён `internal/transport/http/httperr` — единый writer `{"error": ...}` +
  `Content-Type: application/json` до `WriteHeader`, типизированные 400/401/403/404/
  409/500, маппинг `application.ErrNotFound/ErrConflict/ErrInvalidInput`, неизвестные
  ошибки не раскрывают детали. `engine/middleware/errors.go` (`ErrorHandler`) сделан
  адаптером handler’ов, возвращающих `error`; authenticate/middleware/routes переведены
  на `httperr` (401/panic 500/429).
- Валидация: `decodeBody`/`parseIDParam` дают единые 400; парсинг query/tz/buckets/
  listen-activity вынесен в `internal/transport/http/query` с типизированными 400.
  Убраны ручная сборка JSON/заголовков ошибок и утечки `err.Error()`; LBZ сохраняет
  контрактные тела, image/merge-conflict/validate-token/replace-image/auth используют
  общий writer. `handlers.go` больше не импортирует `internal/db`; query-opts — в
  транспортном пакете `query`.
- Тесты: `httperr_test.go`, `middleware/errors_test.go`,
  `handlers/error_contract_test.go`, обновлены контрактные ожидания 404/409/500.
  Проверки: `make check` и `go test -race` по handlers/engine/middleware/application/
  transport зелёные; Vitest 37 файлов / 205 тестов.
- Исключения: health 503 plain text и статический `http.NotFound` оставлены осознанно.


### T74 — oapi-codegen v2.8.2 и генерация Go-моделей/спеки

- В `Makefile` закреплён `oapi_codegen_version ?= v2.8.2`, `OAPI_CODEGEN ?=
  $(BIN_DIR)/oapi-codegen`; установка в `make tools` через
  `GOBIN=$(BIN_DIR) go install ...@v2.8.2`; `scripts/doctor.sh` проверяет
  `bin/oapi-codegen`.
- Добавлен `api/oapi-codegen.yaml` (`package: openapi`, `models: true`,
  `embedded-spec: true`, вывод `internal/api/openapi/openapi.gen.go`); сгенерирован
  `openapi.gen.go` с моделями и `GetSpec()`/`GetSwagger()`, повторный запуск
  идемпотентен. Добавлена Make-цель `make api.gen.go`; `make api.gen.ts` не менялся.
- `go.mod`/`go.sum`: runtime-зависимости `kin-openapi v0.142.0` и
  `oapi-codegen/runtime v1.8.0`; `go mod tidy` удалил устаревшие неиспользуемые
  зависимости и обновил требуемые модулями `x/crypto`, `x/text`, `x/time`, `testify`.
- Проверки: `make api.gen.go` без диффа, `go build ./...`, `go vet ./...`,
  `make check` и `make doctor` зелёные; Vitest 37 файлов / 205 тестов.


### T75 — контрактные тесты kin-openapi

- Добавлен `engine/openapi_contract_test.go`: встроенная спецификация через
  `internal/api/openapi.GetSwagger()`, роутер `kin-openapi/routers/legacy` и проверка
  реальных ответов `bindRoutes`/`httptest` через `openapi3filter.ValidateResponse`
  (`IncludeResponseStatus: true`).
- Покрыты успешные JSON-чтения (`config`, `user`, `user/apikeys`, artist/album/track,
  aliases/artists/interest, `top/*`, listens, artist-countries, search, redirects,
  listen-activity, first-activity, now-playing, stats/summary), пагинация/nullable,
  пустые массивы, 201 (`POST /user/apikeys`, `POST /artist/{id}/aliases`,
  `POST /listens`) и 204 (`PATCH/DELETE apikeys`, delete artist/listen), ошибки
  400/401/404/500 без утечки текста ошибки.
- Расхождений spec ↔ ответ в покрытых операциях нет; production-код и
  `api/openapi.yaml` не менялись. Проверки: `make check` и `go test -race ./engine`
  зелёные; Vitest 37 файлов / 205 тестов.


### T76 — special-контрактные тесты OpenAPI

- Добавлен `engine/openapi_contract_special_test.go` (проверка через `kin-openapi`
  `ValidateResponse`):
  - multipart `PATCH artist/{id}/image` файлом и `album/{id}/image` по `image_url`
    → 200 `ImageUploadResponse`, выдача `/image/{uuid}/128x128.webp` (`image/webp`),
    401/400/500-ошибки;
  - `GET /export`: потоковый `KoitoExport` с `Content-Type: application/json` и
    `Content-Disposition: attachment; filename="koito_export.json"`, 401 без
    export-заголовков, 500 до старта потока с JSON-ошибкой без утечки текста;
  - LBZ submit: 200 `{"status":"ok"}` + сохранение listen, 400 на невалидный/пустой
    payload, 401 без API key, 500 с legacy-телом; релей на relay с `Authorization:
    Token ...`/исходным телом и без релея при ошибках валидации; validate-token: 200,
    401 без/с неверным ключом и с одной session-cookie;
  - LoginGate off/on: публичные маршруты работают всегда, все 24 LoginGate-чтения
    анонимно при off и 401 при on (API key/session дают 200), защищённые маршруты
    и LBZ требуют auth независимо от gate.
- Расхождений spec ↔ код не найдено; production-код и `api/openapi.yaml` не менялись.
  Проверки: `make check` и `go test -race ./engine/...` зелёные; Vitest 37 файлов /
  205 тестов.


### T77 — PoC chi-server/strict-server: не внедрять

- PoC через `oapi-codegen v2.8.2` на полной spec (11 873 строки с моделями / 68
  операций), группе api-keys (746 строк) и чтениях artist/album/track (627 строк):
  код компилируется и проходит `go vet`; адаптер api-keys (~98 строк) + тесты (~166
  строк) зелёные, временный код удалён.
- Находки: `strict-server` не валидирует запросы по схеме (только JSON-декод);
  error-callback’и по умолчанию пишут `text/plain`; path binding идёт до auth
  (неавторизованный `DELETE /user/apikeys/abc` → 400 вместо 401); `ExportData200JSONResponse`
  буферизует весь экспорт и ломает streaming; групповые middleware и теги spec не
  совпадают с auth-группами; `models:true` дублирует DTO, `models:false` требует
  маппинга/других имён полей.
- Решение: **не внедрять** `chi-server`/`strict-server`; оставить spec-first
  `api/openapi.yaml` + `openapi.gen.go` (models/embedded-spec) + DTO/`httperr` +
  chi-роуты + контрактные тесты T75/T76. Обоснование и команды воспроизведения —
  `docs/refactor/openapi-strict-poc.md`. Проверки: `make check` зелёный;
  Vitest 37 файлов / 205 тестов.


### T78 — API drift check в make check и CI

- `Makefile`: `make api.gen.go` оставлена явной; добавлены read-only
  `make api.check.go` (генерация во временный каталог через копию
  `api/oapi-codegen.yaml` + `diff -u`), `make api.check.ts`
  (`openapi-typescript --check`) и `make api.check` (обе проверки); `api.check`
  включена в `make check`.
- `.github/workflows/ci.yml`: Go job запускает `make api.check.go`, web job —
  `make api.check.ts`; обновлены `.github/pull_request_template.md` (Quality Gates +
  напоминание `make api.gen.go api.gen.ts`) и `AGENTS.md` (OpenAPI-процесс,
  `oapi-codegen` в tools/version/doctor).
- Drift проверен намеренной порчей обоих сгенерированных файлов (`api.check.go`,
  `api.check.ts`, `api.check` возвращали ненулевой код и ничего не изменяли), затем
  файлы восстановлены. `make api.check`, `make api.gen.go`, `make check` зелёные;
  Vitest 37 файлов / 205 тестов.


### T79 — структура features/shared и пилот redirects

- Создана структура `apps/web/app`:
  - `shared/ui/` — перенесены `CardHeader`, `Image`, `MediaItem`, `SubHeader` из
    `components/primitives`;
  - `shared/hooks/` — `useTheme`, `useWindowWidth`;
  - `shared/lib/` — все `utils/*` и `tz.ts`;
  - `shared/providers/` — `AppProvider`, `AppProviders`, `ThemeProvider`,
    `queryClient`, `updateCheck` + тесты;
  - `shared/styles/` — `themes.css.ts`, `vars.css.ts`; `shared/api/` уже существовал.
- Добавлен `features/redirects`: `api/{keys,queries,mutations}.ts`,
  `model/filters.ts`, `components/{RedirectsPage,RedirectCard}.tsx`, `index.ts`;
  `routes/RedirectsPage.tsx` стал только композицией. Импорты по `app/` и `test/`
  обновлены на `~/shared/*`; `vitest.config.ts` исключает `app/shared/styles/**` из
  coverage.
- Проверки: `make check` зелёный; Vitest 37 файлов / 205 тестов; oxlint 0 errors /
  28 warnings; typecheck/fmt/build зелёные.


### T80 — UI-примитивы batch 1

- В `app/shared/ui` созданы/обновлены: `Modal` (портал в `document.body`, focus
  trap/initial focus/restore, Escape, outside mousedown, `data-modal-layer`, API
  `isOpen/onClose/maxW/h` + `ariaLabel`, `role="dialog"`, `aria-modal`), `Button`
  (variants default/large/danger, `type="button"`), `AsyncButton`, `ConfirmButton`
  (двухшаговое подтверждение с таймаутом), `Pagination` (Prev/Next с границами),
  `Card`, `Skeleton` (secondary/base).
- Существующие импорты переведены на примитивы; `Pagination` подключён в чарты/
  Listens/WorldMapPage, `Card` в Redirects/Top/Interest/PeriodSelector/Rewind,
  `Skeleton` в skeleton-компоненты. Старые файлы удалены.
- Добавлены тесты `Modal`, `Button`, `AsyncButton`, `ConfirmButton`, `Pagination`,
  `Card`, `Skeleton`. Проверки: `make check`, typecheck/test/lint/fmt/build зелёные;
  Vitest 42 файла / 215 тестов; oxlint 0 errors / 28 warnings.


### T81 — Combobox, useAverageGradient и дедупликация обёрток

- Добавлен `app/shared/ui/Combobox.tsx` — типизированная обёртка над `downshift`
  (`useCombobox`): default-меню и render-prop для кастомного меню, управляемый /
  неуправляемый `inputValue`, ARIA-геттеры. Добавлен
  `app/shared/hooks/useAverageGradient.ts` (средний цвет изображения → `rgba`,
  `amount`/`alpha`/`fallback`, отмена устаревших результатов, `themeVars.bg` fallback).
- `ComboBox` и `MergeComboBox` переведены на общий `Combobox` (исправлен выбор
  старого `selectedItem` и типизация `any`), `MediaLayout`/`ChartLayout` — на
  `useAverageGradient`; eased-градиент вынесен в `easedFadeGradient`
  (`shared/lib/color.ts`) и подключён в Top-карточки/SearchResultItem.
- Тесты: `Combobox`, `useAverageGradient`, `ComboBox`, `MergeComboBox`, дополнен
  `color.test.ts`. Проверки: `make check`, typecheck/test/lint/fmt/build зелёные;
  Vitest 46 файлов / 226 тестов.


### T82 — миграция rewind в features/rewind

- Создан `app/features/rewind`: `api/{keys,queries}.ts`, `model/period.ts` (parseParams,
  месяцы, заголовок, доступность периодов), `components/{Rewind,RewindPage,
  RewindPeriodControls,RewindResults,RewindStatText,RewindTopItem}.tsx`, `index.ts`.
  `RewindPage` разбита на state/query/навигацию и `RewindPeriodControls`/`RewindResults`;
  `routes/RewindPage.tsx` — тонкая композиция. URL-контракт `?year=&month`, query-ключ
  `["summary", year, month]`, default-параметры и UI-тексты сохранены.
- Тесты: `model/period.test.ts` (parseParams/format/доступность периодов),
  `RewindPeriodControls.test.tsx`, сохранён `routes/RewindPage.test.tsx`.
  Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 48 файлов /
  232 теста; oxlint 0 errors / 27 warnings.


### T83 — миграция world-map в features/world-map

- Создан `app/features/world-map`: `api/{keys,queries}.ts` (сохранены ключи
  `["artist-countries", ...]`, placeholderData, refetch 15s при backfill, country
  artists с enabled/q/page/limit 20), `model/{query,selectors}.ts` (timeframe/URL/
  селекторы), `components/{WorldMap,CountryArtistsSection,WorldMapPage}.tsx`, `index.ts`.
  `routes/WorldMapPage.tsx` — тонкая композиция. Сохранены URL/фильтры/порядок
  параметров, debounce 300ms, пагинация, карта, backfill-таймер и тексты.
- Тесты: `model/query.test.ts` (6), `model/selectors.test.ts` (6), существующий
  `routes/WorldMapPage.test.tsx` без изменений. Проверки: `make check`, typecheck/
  test/lint/fmt/build зелёные; Vitest 50 файлов / 244 теста; oxlint 0 errors / 27 warnings.


### T84 — миграция charts и унификация top-компонента

- Создан `app/features/charts`: `api/{keys,queries}.ts` (ключ `[endpoint, query]`),
  `model/{query,selectors}.ts`, `components/{ChartLayout,TopChart}.tsx`, `index.ts`.
  `TopChart` конфигурируется `albums`/`artists`/`tracks`; route-файлы
  `AlbumChart`/`ArtistChart`/`TrackChart` стали тонкими обёртками, удалены
  `routes/Charts/ChartLayout.tsx` и `chartLoader.ts`. `Listens.tsx` не мигрировал
  (T86), обновлены только импорты.
- Тесты: `model/query.test.ts`, `model/selectors.test.ts`, `TopChart.test.tsx`,
  существующий `routes/Charts/Charts.test.tsx` без изменений. Проверки: `make check`,
  typecheck/test/lint/fmt/build зелёные; Vitest 53 файла / 259 тестов.


### T85 — миграция media и декомпозиция MediaLayout

- Создан `app/features/media`: `api/{keys,queries}.ts` (artist/album/track, artist-albums,
  interest), `model/{query,selectors}.ts` (parseMediaId/mediaPath, цели drop-загрузки,
  MusicBrainz URL, merge-cleaners), компоненты-страницы `ArtistPage`/`AlbumPage`/
  `TrackPage`, `MediaLayout` разбит на `MediaHeader`, `MediaActions`, `MediaModals`,
  `MediaStats`, `MediaActivity`; перенесены `AlbumDisplay`, `ArtistAlbums`,
  `InterestGraph`, `ImageDropHandler`, `MergeComboBox` и media-модалки (delete/image/
  merge/edit aliases/artists/various/MBZ). `routes/MediaItems/*` — тонкие обёртки;
  `TrackMergeModal` оставлен в components (используется listens). Listen/search/auth/
  theme не мигрировались.
- Тесты: перенесены/обновлены пути тестов медиа и модалок, добавлены
  `model/query.test.ts`, `model/selectors.test.ts`, `MediaActions.test.tsx`.
  Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 56 файлов /
  284 теста; oxlint 0 errors / 27 warnings.


### T86 — миграция listens/activity и чистка пропсов

- Создан `app/features/listens`: `api/{keys,queries,mutations}.ts` (listens/
  last-listens/now-playing/listen-activity + общий `useDeleteListen` с `deletedIds` и
  инвалидацией), `model/activity.ts` (расчёты сетки/подписи/summary),
  `components/{ListensPage,ActivityGrid,ListensTable,LastPlayed,TrackMergeModal}.tsx`.
  `routes/Charts/Listens.tsx` — тонкая обёртка; URL-параметры, пагинация, периоды,
  фильтры, удаление listen и merge сохранены.
- У `ActivityGrid` удалены неиспользуемые пропсы `step`, `range`, `configurable`,
  `autoAdjust`; убраны их передачи из `Home`/`MediaActivity`. Старые файлы из
  `components` удалены, `ArtistLinks` перенесён в `shared/ui/ArtistLinks.tsx`.
  `ActivityOptsSelector` уже отсутствовал (удалён ранее в T38).
- Тесты: `model/activity.test.ts`, `ActivityGrid.test.tsx`, `ListensPage.test.tsx`
  (URL-фильтры/пагинация, удаление с confirm, merge-модалка). Проверки: `make check`,
  typecheck/test/lint/fmt/build зелёные; Vitest 59 файлов / 296 тестов; oxlint
  0 errors / 26 warnings.


### T87 — миграция search, SearchModal на общем Modal

- Создан `app/features/search`: `api/{keys,queries}.ts` (`["search", q]` +
  опциональный scope для MergeComboBox, typed `apiClient`, `search` удалён из
  `shared/api/operations.ts`), `model/results.ts` (discriminated union
  `SearchArtist/Album/Track`, `selectSearchResults`, `searchResultPath`,
  `searchResultKey`), `components/{SearchModal,SearchResults,SearchResultItem,
  SearchResultSelectorItem,ComboBox}.tsx`; старые файлы `app/components/.../SearchModal`
  удалены.
- `SearchModal` использует `shared/ui/Modal` (добавлен `align?: "center" | "top"`),
  собственные portal/overlay/focus-trap/Escape/outside/анимация удалены; сохранены
  очистка запроса при закрытии, ARIA/focus trap/restore. Навигация через
  `searchResultPath` (`/artist|album|track/:id`), в selector-mode ключ `kind:id`.
- Тесты: `SearchModal.test.tsx` (переходы, `id:`-поиск, focus trap/Tab, Escape,
  очистка, клик вне, ошибка 500), `ComboBox.test.tsx`, `model/results.test.ts`,
  `api/queries.test.ts`; тесты поиска перенесены из `operations.test.ts`.
  Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 61 файл /
  303 теста.


### T88 — миграция auth/account/apikeys

- Создан `app/features/auth`: `api/{keys,queries,mutations}.ts` (`useLogin`, `useLogout`,
  `useUpdateUser`, `useCreateApiKey`, `useDeleteApiKey` с `reloadPage`/инвалидацией),
  `model/forms.ts` (валидация login/account/apikey label), `components/{LoginForm,
  Account,AccountPage,ApiKeysModal}.tsx`, `index.ts`. Старые файлы
  `app/components/modals/...` удалены; `SettingsModal` импортирует auth-компоненты.
- Формы/мутации вынесены в feature; сохранены редирект через `reloadPage`, ошибки/
  loading/тексты, подтверждение пароля, одноразовый показ API-ключа и удаление через
  `ConfirmButton` (очистка созданного ключа после удаления); кнопки на общих
  `Button`/`AsyncButton`.
- Тесты: перенесены/расширены `LoginForm`/`ApiKeysModal`, добавлены `Account`,
  `AccountPage`, `model/forms`, `api/queries`. Проверки: `make check`, typecheck/test/
  lint/fmt/build зелёные; Vitest 65 файлов / 323 теста.


### T89 — миграция theme/settings, ThemeHelper dev-only

- Создан `app/features/theme`: `model/theme.ts` (default custom theme, сериализация/
  парсинг, CSS-переменные, чтение сохранённой темы, resolveInitialTheme),
  `providers/ThemeProvider.tsx`, `hooks/useTheme.ts`, `components/{ThemeSwitcher,
  ThemeOption}.tsx`, `dev/ThemeHelper.tsx`, `index.ts`; создан `app/features/settings`:
  `components/{SettingsModal,About,ExportModal}.tsx` + тесты. Импорты обновлены, старые
  файлы удалены. `SettingsModal` использует shared `Modal`, `ThemeSwitcher` —
  `AsyncButton`/`SubHeader`.
- Маршрут `/theme-helper` регистрируется в `app/routes.ts` только при
  `import.meta.env.DEV`; `routes/ThemeHelper.tsx` — тонкая dev-обёртка; production
  build не содержит ThemeHelper/theme-helper, dev routes его видит.
- Тесты: перенесены `SettingsModal`/`ExportModal`, добавлен `features/theme/model/
  theme.test.ts` (4 теста). Проверки: `make check`, typecheck/test/lint/fmt/build
  зелёные; Vitest 66 файлов / 327 тестов.


### T90 — дедупликация Top-компонентов

- Top-компоненты перенесены в `app/features/charts`: `TopAlbumsCard`/`TopArtistsCard`
  объединены в `TopItemsCard` с конфигурацией `model/top.ts` (прежние экспорты
  сохранены); `TopTracks` и `TopItemList` используют общий `TopHeader`/`topPeriodPicker`
  и `TopCardSkeleton`. Добавлен общий query-слой `api/keys.ts`/`api/queries.ts`
  (`topCardQueryOptions`, `topTracksQueryOptions`, ключи `["top/*", query]` сохранены).
- Из `TopItemList` убран пересечённый каст `Album & Track & Artist`, сохранены
  `ranked`/`separators`/`startIndex`/`showSeeMore`, ссылки/изображения/Various Artists/
  play counts, добавлена защита от пустых `artists`. Импорты обновлены в Home/Media/
  WorldMap/ThemeHelper; старые файлы `app/components/Top*` и
  `skeletons/TopCardSkeleton.tsx` удалены.
- Тесты: `TopItemList.test.tsx`, `TopItemsCard.test.tsx`, `TopTracks.test.tsx`.
  Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 68 файлов /
  342 теста; oxlint 0 errors / 21 warning.


### T91 — единый источник токенов и чистка классов

- В `app/app.css` добавлен `@theme inline reference`, маппящий Tailwind-цвета на
  канонические CSS-переменные темы (`--color-bg/fg/primary/error/...`), `--color-border`
  на `--color-border` (`:root` → `var(--color-bg-tertiary)`), `rounded-base` на
  `--border-radius`. Arbitrary `text-(--color-*)`, `bg-(--color-*)`, `border-(--color-*)`,
  `stroke-*`, `outline-*` и legacy helper-классы переведены на Tailwind-токены
  (`text-fg*`, `bg-bg*`, `border-border`, `rounded-base`, `text-error`, ...).
- `themeVars` в `shared/styles/vars.css.ts` типизирован `satisfies Record<keyof Theme,
  string>`, `applyCustomThemeVars` использует тот же маппинг; тест проверяет синхронность
  ключей и применение/очистку переменных.
- Удалён legacy `.border` из `app/themes.css`, перебивавший Tailwind-утилиты; рамки
  переведены на `border border-border`/`border-*`. Исправлены неопределённые классы:
  `fg` → `text-fg`, `text-color-fg-secondary` → `text-fg-secondary`, `animate-fade` →
  `animate-fade-in`, `w-(100%-3)` → `w-[calc(100%-0.75rem)]`; удалены пустые маркеры
  `image`/`rewind-top-item-image`; `border-1` оставлен (валиден в Tailwind 4.3).
  Helper-классы из `app/themes.css` удалены, сам файл оставлен для T92; vanilla-extract
  не трогался.
- Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 68 файлов /
  342 теста; oxlint 0 errors / 21 warning. Визуально через headless Chromium на mock API
  проверены Home, artist/album/track, top albums, listens, redirects, world-map, rewind,
  Settings/Appearance, Search и мобильная ширина 390px — явных регрессий не найдено.


### T92 — темы без vanilla-extract и унификация шрифтов

- Удалён legacy `app/themes.css` и импорт из `root.tsx`; `shared/styles/themes.css.ts`
  и `vars.css.ts` заменены обычными `themes.ts`/`vars.ts` и статическим `themes.css`
  с `[data-theme="..."]` для 12 тем. Цвета/кастомные темы/ThemeProvider сохранены;
  добавлен тест синхронности CSS и TS-тем. Удалены `@vanilla-extract/css` и
  `@vanilla-extract/vite-plugin` из `package.json`/`pnpm-lock.yaml`, `vite.config.ts`,
  `vitest.config.ts`; обновлены импорты/тесты.
- D02: канонический стек — Jost (body) + League Spartan (headings); Inter удалён из
  Google Fonts, единственный источник подключения — `root.tsx` links, `@import` из
  `app.css` удалён; `--font-sans` → Jost, добавлен `--font-display` → League Spartan.
- Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 68 файлов /
  343 теста; `pnpm install --frozen-lockfile --offline` подтвердил lockfile; в
  собранном `index.html` только Jost/League Spartan, CSS содержит все 12 тем.
  Визуальная проверка в браузере не выполнялась.


### T93 — lazy-load InterestGraph/recharts

- Добавлен `LazyInterestGraph` (`React.lazy(() => import("./InterestGraph"))`, `Suspense`,
  error boundary): для `card` fallback — вынесенный `InterestGraphSkeleton` (не тянет
  recharts), при ошибке загрузки — inline-ошибка; для `background` fallback/ошибка —
  `null`. `MediaLayout` переведён на `LazyInterestGraph`.
- Бандл: recharts вынесен в отдельный `InterestGraph-*.js` (~328 kB / 95.65 kB gzip);
  `media-*.js` уменьшился с ~347 kB до ~29.8 kB и динамически импортирует компонент;
  в `index.html` чанк не preload-ится, runtime-строки recharts только в нём.
- Тесты: `LazyInterestGraph.test.tsx` (skeleton → загрузка) и
  `LazyInterestGraph.error.test.tsx` (ошибка chunk: inline error для card, пусто для
  background). Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest
  70 файлов / 345 тестов; oxlint 0 errors / 21 warning.


### T94 — lazy-load WorldMap/world-atlas

- Добавлен `LazyWorldMap` (`React.lazy(() => import("./WorldMap"))` + `Suspense` +
  error boundary): fallback — `WorldMapSkeleton` на `Skeleton` с `aspect-[960/500]`,
  ошибка загрузки чанка — inline error без остановки остальной страницы. Блок
  Unknown/extra-countries перенесён внутрь ленивого `WorldMap`, поэтому
  world-atlas/d3-geo/topojson-client не попадают в route-чанк. URL/запросы/debounce/
  пагинация/карта/backfill сохранены.
- Бандл до: `WorldMapPage-*.js` ~135 kB; после: route 5.06 kB (2.15 kB gzip),
  `WorldMap-*.js` 132.91 kB (50.88 kB gzip), чанк не preload-ится в `index.html`.
- Тесты: `LazyWorldMap.test.tsx`, `LazyWorldMap.error.test.tsx`, дополнен
  `routes/WorldMapPage.test.tsx`. Проверки: `make check`, typecheck/test/lint/fmt/build
  зелёные; Vitest 72 файла / 347 тестов.


### T95 — строгие типы и route typegen

- `Function` заменены конкретными сигнатурами (`setOpen(open:boolean)`, `onClick()`,
  `setter(value:string)`); `any` в `apps/web/app`/тестах удалён (кроме тестовых
  описаний). Убраны лишние касты: DOM-проверки в `Modal`/Sidebar через `instanceof`/
  `some`; `client.ts` (`isAbortError`/`extractErrorMessage`, type guard `isPeriod`);
  `TopItemList`/`TopChart`/`TopItemsCard`/`TopTracks` и query-модели charts/world-map
  через type guards/`isPeriod`; `theme.ts` (`isRecord`/`isTheme`), `color.ts` (`isRgb`),
  `worldMap.ts` (type guard топологии); тесты. Оставлены только необходимые касты
  generic `unwrap`/`fetchExternalJson` и `FormData` для multipart в operations.
- Route-компоненты `Home`, MediaItems, Charts, Rewind/WorldMap/Redirects типизированы
  через `./+types/*` и `Route.ComponentProps`, `Home.meta` — `Route.MetaFunction`;
  `ThemeHelper` не тронут (typegen не генерирует для него `+types`).
- Добавлены тесты type guards/невалидных period/custom theme; `Artist.test` переведён
  на `createRoutesStub`. Проверки: `make check`, typecheck/test/lint/fmt/build зелёные;
  Vitest 72 файла / 349 тестов; oxlint 0 errors / 21 warning.


### T96 — noUnusedLocals/noUnusedParameters

- В `apps/web/tsconfig.json` включены `noUnusedLocals: true` и
  `noUnusedParameters: true`. Ошибок unused не возникло (удалять код не потребовалось);
  флаги проверены временным файлом с TS6133 (удалён). Проверки: `make check`,
  typecheck/test/lint/fmt/build зелёные; Vitest 72 файла / 349 тестов; oxlint 0 errors /
  21 warning (T97/T98 не трогались).


### T97 — эффекты, purity и context в oxlint

- Исправлено 11 предупреждений (21 → 10, остались только `no-array-index-key` для
  T98): `PeriodSelector` — чтение кэша в эффекте с `[disableCache, setter]` и ref-защитой;
  `Modal` — render-phase синхронизация фаз открытия/закрытия, таймер снимает
  `isClosing`; `Popup` — ленивое начальное состояние из `matchMedia`; `AddListenModal`
  — lazy `useState(() => new Date())`; `RewindPeriodControls`/`period.ts` — стабильный
  `now` и чистые хелперы; `ActivityGrid` — мемоизация cells/allCells и зависимости
  эффекта; `WorldMapPage` — render-phase синхронизация search с URL вместо эффекта;
  `ThemeProvider` — `useCallback`/`useMemo` для value.
- Добавлен/обновлён `PeriodSelector.test.tsx`, тесты `period`. Проверки:
  `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 73 файла / 351 тест;
  oxlint 0 errors / 10 warnings.


### T98 — array keys, tech debt rules и границы импортов

- Исправлены все 10 `no-array-index-key`: семантические/стабильные ключи строк
  скелетонов, колонок, дней недели, ячеек/легенды ActivityGrid, именованные бары
  AllTimeStats.
- `apps/web/oxlint.config.ts`: все 8 правил секции Tech debt переведены в `error`,
  добавлены `typescript/no-explicit-any: error`, `no-console: error` (override только
  `console.error` в `app/entry.server.tsx`), границы импортов через
  `no-restricted-imports` + overrides: `shared/**` не импортирует `features/**`/
  `routes/**`; `features/**` — `routes/**` и глубокие пути других фич (только
  `index.ts`); `routes/**` — внутренности фич, другие маршруты и `~/shared/api/**`;
  тесты исключены. Запреты проверены probe-файлами (удалены).
- Исправлены нарушения: `ThemeProvider` вынесен в композицию `root.tsx`/
  `ErrorBoundary`/`test/render`/тест SettingsModal; `routes/ThemeHelper` использует
  публичный экспорт theme; `TrackMergeModal` — публичный экспорт media
  (`MergeModal`, `cleanTrackMergeResults`). Удалены лишние `console.error` в
  DeleteModal/useDeleteListen/ApiFallbackCopy.
- Проверки: `pnpm lint` — 0 errors / 0 warnings; `make check`, typecheck/test/fmt/
  build зелёные; Vitest 73 файла / 351 тест; production build без ThemeHelper.


### T99 — формы, колбэки и URL-состояние

- D04: `react-hook-form`/`zod` не вводятся; формы остаются на локальном состоянии
  и типизированных валидаторах (`features/auth/model/forms.ts`).
- `LoginForm`/`Account`: убран `action="#"`, submit через типизированный
  `FormEvent<HTMLFormElement>` + `preventDefault`; поля LoginForm контролируемые;
  `AsyncButton` получил `onClick`/`type`, формы используют `type="submit"` (Enter).
  Колбэки периода типизированы `Period`; удалены неиспользуемые `Popup.extraClasses`/
  `hint`, `ArtistAlbums.period`, `RewindPeriodControls.paramsYear`, мёртвый
  localStorage-кэш/`disableCache` в `PeriodSelector`.
- URL как источник истины: `RewindPage` читает `year/month` из URL через `parseParams`
  (навигация обновляет URL, запросы/подсветка следуют URL); `RedirectsPage` хранит
  `?filter=all|active|paused` (`all` удаляет параметр, добавлен `aria-pressed`).
- Тесты: обновлены PeriodSelector/Rewind/Redirects/migratedReadQueries, добавлены
  проверка URL-фильтра redirects и отправка формы по Enter. Проверки: `make check`,
  typecheck/lint (0 warnings)/fmt/test/build зелёные; Vitest 73 файла / 352 теста.


### T100 — Vitest: charts и пагинация

- Расширены 6 тестовых файлов (+6 тестов): `Charts.test.tsx` (loading, пустой чарт с
  заблокированными Prev/Next, переход Prev со страницы 2 на 1 с сохранением
  period/year/month/limit), `TopChart.test.tsx` (ссылки/обложки/рейтинги/play counts),
  `TopItemList.test.tsx` (src/srcset/lazy, скрытие рейтинга без `ranked`),
  `TopItemsCard.test.tsx` (обложка artists), `TopTracks.test.tsx` (loading скелетоны),
  `Pagination.test.tsx` (независимые границы, disabled без вызова колбэка).
- Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 73 файла /
  358 тестов; oxlint 0 errors / 0 warnings.


### T101 — Vitest: world map и redirects

- Добавлены 6 тестовых файлов / +29 тестов: `WorldMapPage.test.tsx` (выбор страны/
  unknown, сброс q/page, debounce, timeframe URL, пагинация, backfill-сообщение,
  пустое состояние, ошибки карты/артистов, loading), `world-map/api/queries.test.ts`
  (параметры/typed client, refetchInterval 15s при backfill, enabled без страны),
  `WorldMap.test.tsx` (клик/клавиатура, tooltip, unknown/доп. страна, onClearSearch),
  `RedirectsPage.test.tsx` (URL-фильтры, счётчики/сводка, loading/ошибки/пустые,
  pause/unpause PATCH + busy/ошибки, confirm-удаление, ownership), `filters.test.ts`,
  `RedirectCard.test.tsx` (manual/merge, fallback-картинка, дата, права, busy/confirm).
- Поиск/копирование/создание редиректов в текущей feature отсутствуют — покрыто
  фактическое поведение; 15-секундный таймер polling проверен через конфигурацию, не
  в интеграционном тесте. Проверки: `make check`, typecheck/test/lint/fmt/build
  зелёные; Vitest 77 файлов / 387 тестов; oxlint 0 errors / 0 warnings.


### T102 — Vitest: админ-модалки, формы и auth-сценарии

- Новые тесты: `UpdateMbzID` (валидация/PATCH/инвалидация/loading/ошибки),
  `EditModal` (состав редакторов album/track/artist), `DeleteModal` (typed endpoint,
  инвалидация, `navigate(-1)`, loading/ошибка).
- Расширены: `AliasManager`, `ArtistManager` (loading/ошибки, валидация, confirm,
  ComboBox), `SetVariousArtist` (loading/ошибка/disabled), `ImageDropHandler`,
  `MergeModal` (merge/redirect/conflict warning/ошибка/loading/сброс), `ImageReplaceModal`
  (suggested image/loading/ошибки/reset), `ExportModal`, `SettingsModal` (Account/Export,
  одноразовый API-ключ скрывается после закрытия/открытия), `ApiKeysModal` (копирование/
  Copied!), `Account` (disabled во время update).
- Итого 80 тестовых файлов / 421 тест (+34). Проверки: `make check`, typecheck/test/
  lint/fmt/build зелёные. Замечание: `DeleteModal` не показывает ошибку мутации (тест
  фиксирует, что модалка остаётся открытой и кнопка разблокируется).


### T103 — Vitest: компоненты/хуки с логикой

- Добавлено 17 новых и расширено 12 тестовых файлов (+50 тестов): `Modal`
  (focus trap/Shift+Tab/размеры/выравнивание), `ConfirmButton` (timeout/label/cleanup),
  `Combobox` (items/placeholder/autoFocus/Escape), `useWindowWidth`,
  `useAverageGradient` (смена опций/unmount), `tz` (cookie/SSR), `color`, `periods`,
  `countryName`, `utils`, `worldMap` (валидная/невалидная топология), `useTheme`,
  `ThemeProvider` (известные/неизвестные/custom темы/localStorage/CSS-переменные),
  `AddListenModal`, `AllTimeStats`, `Popup`, sidebar (`/`/`\`, typing guard, cleanup),
  `ErrorBoundary`, `About`, `SearchResults`, `CountryArtistsSection`, `MediaModals`,
  `AlbumDisplay`, `TrackMergeModal`, `ComboBox`.
- Coverage: statements 95.57%, branches 88.46%, functions 93.75%, lines 96.57%.
  Проверки: `make check`, typecheck/test/lint/fmt/build зелёные; Vitest 97 файлов /
  471 тест; oxlint 0 errors / 0 warnings.


### T104 — sqlite catalog/listens/CRUD/merge/migrations тесты

- Добавлены/расширены `migrations_test.go` (пошаговый upgrade 001→005 с данными,
  идемпотентность `Up`, `DownTo`/повторный `Up` 005/004/003, откат упавшей миграции,
  legacy-схема без UNIQUE по MBID, откат при дубликатах), `catalog_test.go` (чтения,
  счётчики/ранги/картинки, Save/Update, алиасы/primary, связи, top-пагинация/фильтры/
  timeframe, merge artists/albums/tracks с конфликтами/listen/`replaceImage`/rollback,
  PurgeAllData + rollback, треки без длительности), `listen_test.go` (SaveListen
  валидация/идемпотентность/FK, pagination/фильтры/сортировка/удаление), activity/
  interest/counts/search/exports/constraints тесты (включая FK/UNIQUE/CHECK/каскады/
  trigger курса экспорта).
- Найден и исправлен баг `002_unique_mbid.sql`: пересборка родительских таблиц с
  `PRAGMA foreign_keys=OFF` внутри транзакции (no-op) при upgrade с данными каскадно
  удаляла tracks/listens. Заменено на `CREATE UNIQUE INDEX` по `musicbrainz_id` для
  artists/releases/tracks с сохранением уникальности/NULL-семантики; обновлён
  `TestNewMigrationError`.
- Проверки: `make check`, `go test -race ./internal/db/sqlite/...` зелёные; покрытие
  sqlite 84.2% statements; Vitest 471 тест. Коммит `810ecb7`.


### T105 — тесты images: FetchMissing, Prune, кэш, провайдеры

- `image_service_test.go`: `PruneOrphanedImages` (пустой кэш, ошибки удаления не
  прерывают очистку), `FetchMissingArtist/AlbumImages` (батчи/from, частичные успехи/
  ошибки провайдера/обновления/пустой URL, алиасы, context cancellation),
  `MigrateImageCache` (full/ошибки/legacy). `imagecache_test.go`: размеры/пути/форматы,
  get/save/delete/ForEachCachedImageID, битые source/каталоги, лимиты `readAllLimited`;
  удалён мёртвый закомментированный `images_test.go`. `sqlite/images_test.go`:
  ассоциации, `ImagesWithAssociations`, `GetImageSource`, uploaded IDs, backfill-запросы.
  `internal/images/imagesrc_test.go`: fallback-цепочки/приоритеты/ошибки/placeholder/MBID.
- Исправлен баг `internal/images/subsonic.go`: после успешного поиска по MBID
  возвращается результат (ранний `return`), не выполняется лишний поиск по имени.
- Покрытие: imagecache 76.2% → 95.2%, images 70.7% → 87.8%, application 93.7% → 93.9%,
  sqlite 84.2% → 84.6% (image-функции 100%). Проверки: `make check` и `go test -race`
  зелёные; Vitest 471 тест.


### T106 — тесты импортёров (5) и повторного запуска

- `importexport_import_test.go`: для Last.fm, Spotify, Maloja, ListenBrainz (zip/jsonl),
  Koito — отсутствующий/пустой/битый файл, валидный пустой payload, сетевые
  ошибки/таймауты/отмена контекста; частичный импорт ListenBrainz оставляет файл в
  `import` для повтора; слишком длинная строка JSONL; Koito listen без артистов
  откатывает транзакцию, повторный импорт идемпотентен; ошибки `finishImport`,
  повторный `ImportDirectory` и panic-сценарий.
- Исправлены баги `importexport_import.go`: `finishImport` теперь возвращает ошибки
  `Mkdir`/`Rename`, не теряя файл; ListenBrainz zip не переносится в `import_complete`
  при ошибках обработки; `ImportListenBrainzFile` проверяет `scanner.Err()`;
  `ImportKoitoFile` больше не паникует на listen без артистов. Watch/ticker-логики
  импорта нет — запуск один раз при старте через `ImportDirectory`.
- Покрытие `internal/application`: 93.9% → 94.6%. Проверки: `make check`,
  `go test -race` по application/lbz/engine/sqlite зелёные; Vitest 471 тест.


### T107 — summary и ошибки store/handler, удаление TestMain-хака

- Модуль `internal/summary` и `TestMain`-хак в нём удалены ещё в T50; тесты
  актуальной summary-логики расширены: `analytics_service_test.go` (пустые данные,
  timeframe/8 counts, top-5/страница, батчевые stats с отсутствующими ID, средние,
  errors.Is/контекст), новый `engine/handlers/get_summary_test.go` (успешный `/summary`
  на SQLite с top-5/счётчиками, ошибки всех 14 store-вызовов → JSON 500 без утечки,
  типы ошибок/отмена/400), `dto/stats_test.go` (полный JSON Summary).
- Удалён `TestMain`-хак из `engine/handlers/reset_password_test.go`; используется
  `useTestConfig(t)` с `t.TempDir()` и новый `cfg.SetConfigDir`. Helper'ы подключены к
  handler/LBZ-тестам, устранена порядковая зависимость `parseTZ` при `-shuffle=on`.
- Тесты ошибок: `httperr_test.go` (обёрнутые/`errors.Join`, context как скрытые 500),
  `error_contract_test.go` (обёрнутый `db.ErrNotFound` → 404, wrapped/unknown → generic
  500). Проверки: `make check`, `-race -shuffle=on` по cfg/application/httperr/engine/
  handlers, handlers `-count=3 -shuffle=on` зелёные; Vitest 471 тест.
- Замечание: `cfg.Load` остаётся процессно-глобальным, новые тесты не используют
  `t.Parallel()`.


### T108 — MBZ-клиент и очередь под httptest/-race

- `internal/mbz/*_test.go`: конфиг/заголовки, HTTP 404/500/503 без ретрая,
  сетевые ошибки/невалидный URL/битый JSON, отмена/deadline, закрытие `resp.Body` на
  success/non-2xx/read-error через fake RoundTripper, graceful `Shutdown` (ждёт
  in-flight, новые запросы `ErrQueueClosed`, идемпотентность), конкурентные запросы
  под `-race`, неположительный `RateLimit`; artist (экранирование кавычек, ошибки,
  отмена), release/release-titles/latin-titles, track.
- `queue/queue_test.go`: неположительные `rps`/`burst`, разнесение rate limit,
  блокировка `Enqueue` при полной очереди/отмена, `Shutdown` с нечитаемым result.
  Исправлен баг `queue.NewRequestQueue`: деление на ноль при `rps == 0` — `rps`/`burst`
  приводятся к минимуму 1.
- Проверки: `make check` и `go test -race -count=3 -shuffle=on ./internal/mbz ./queue`
  зелёные; покрытие MBZ-клиента ~100% (кроме защитной `resp == nil`), queue 95.9%;
  Vitest 471 тест.


### T109 — utils/memkv и fuzz парсеров

- `internal/utils/utils_test.go`: unit-тесты IDFromString/ParseUUIDSlice/Flatten/DateRange/
  BeginningOfDay/CopyFile/NormalizeName/Unique/MoveFirstMatchToFront/GenerateRandomString/
  WriteJSON/MoreThanOneString/ParseBool/ParseIDParam/DecodeBody; fuzz `FuzzParseIDParam`,
  `FuzzDecodeBody`. `memkv_test.go` + `memkv_internal_test.go`: TTL/перезапись/DeletePrefix("")/
  nil/конкурентный Close/cleanup/janitor. `catalog_helpers_test.go`: edge-тесты и
  `FuzzParseArtists`; `query/query_test.go`: smoke + `FuzzOptsFromRequest` (400-инварианты);
  `imagecache`: `FuzzParseImageSize`; `images`: `FuzzValidateImageURL` через fake RoundTripper
  с проверкой закрытия body.
- Исправлены баги `internal/utils/utils.go`: `CopyFile` возвращал ошибочный
  `fmt.Errorf("... %w", nil)` при успешном `os.Link`/копировании в себя; `MoveFirstMatchToFront`
  из-за алиасинга возвращал неверный элемент и мутировал входной слайс;
  `GenerateRandomString` паниковал при отрицательной длине (теперь ошибка).
- Проверки: `make check`, `go test -race` по затронутым пакетам и fuzz-прогоны
  (`-fuzztime=2s` для 6 таргетов) зелёные; Vitest 471 тест.


### T110 — детерминированные router integration-сценарии

- Удалён `engine/long_test.go`; `engine/engine_test.go` больше не поднимает реальный
  сервер и общую БД (TestMain только загружает конфиг). Добавлена экспортируемая
  сборка роутера `engine/router.go` (`NewRouter(RouterDeps) http.Handler`,
  `ApplicationStore` в `engine/app.go`, опциональные `Clock`/`Ready`, без listener/фоновых
  задач; `App` собирается через `buildApplicationWithClock`).
- Добавлены deterministic integration-сценарии в `package engine_test`:
  `integration_helpers_test.go` (изолированное окружение на `sqlite.NewInMemory`,
  memkv, imagecache `t.TempDir`, фиксированные даты, LBZ-фикстуры), `integration_catalog_test.go`,
  `integration_auth_test.go`, `integration_listens_test.go`, `integration_stats_test.go`,
  `integration_image_test.go`, `import_test.go` (5 импортёров, каждый со своим
  t.TempDir/БД), `route_smoke_test.go` (таблица всех 68 API-операций с ожидаемыми
  кодами без/с auth, guard `len == 68`).
- Проверки: `make check`, `go test -race -shuffle=on -count=1 ./engine ./engine/handlers
  ./internal/application` зелёные; Vitest 97 файлов / 471 тест.

---

## GATE M3

- Транзакции: T63 введены repository-порты/`Querier`/`TxManager`/`UnitOfWork`,
  T64 переведены составные catalog/import операции на UnitOfWork с rollback-тестами;
  pool `MaxOpenConns(8)` + `_txlock=immediate` (T70), ошибки типизированы
  `ErrNotFound`/`ErrConflict`/`ErrInvalidInput` (T65/T73), rows закрываются с `rows.Err`.
- Контракт: T69 валидация query/tz; T71–T73 DTO/handlers/error middleware; T74–T77
  сгенерированы Go models/embedded spec + kin-openapi contract tests, решение не
  внедрять strict-server; T78 `make api.check` (Go+TS drift) в `make check` и CI.
- Frontend: T79 структура `routes → features → shared`; T80–T90 UI-примитивы и фичи
  (redirects/rewind/world-map/charts/media/listens/search/auth/theme/settings) + Top
  дедупликация; T91–T92 единые CSS/Tailwind токены, vanilla-extract и legacy themes
  удалены, шрифты Jost+League Spartan (D02); T93–T94 lazy recharts/world-atlas; T95–T96
  типы/route typegen + noUnused; T97–T98 oxlint 0 errors / 0 warnings, границы импортов
  и tech-debt правила в error; T99 формы/URL state, D04 без RHF/zod.
- Тесты: T100–T103 Vitest 97 файлов / 471 тест, coverage statements 95.57% / branches
  88.46%; T104–T110 backend sqlite/images/importers/summary/MBZ/utils/fuzz/router
  integration тесты; `make check` зелёный.


## M4

### T111 — единый исходящий HTTP-клиент

- Добавлен `internal/httpclient`: `Options{Timeout, UserAgent, MaxBodyBytes,
  Transport}` (дефолты 10s, `"Koito"`, 1 MiB), `NewRequest` всегда через
  `http.NewRequestWithContext`, транспорт выставляет `User-Agent` (если не задан) и
  ограничивает чтение `resp.Body` (`ErrResponseTooLarge`), `ReadLimited`/`ReadBody` с
  гарантированным закрытием.
- На транспорт переведены `internal/mbz` (включая `SearchArtists`, конфигурируемые
  timeout/limit), `internal/images` (Deezer/Subsonic/LastFM, CAA HEAD,
  `ValidateImageURL`), `imagecache` (клиент на `Cache`, `NewWithUserAgent`), LBZ
  relay (лимит ответа 64 KiB), Subsonic ping в `engine/engine.go` (без `http.Get`) и
  `queue` (`NewRequestQueueWithClient` + дефолтный клиент).
- Тесты: `internal/httpclient/httpclient_test.go` (дефолты/опции, контекст/таймаут/UA,
  лимиты тела, закрытие, `ReadLimited`, ошибки), обновлены тесты MBZ/LBZ/images/
  imagecache/queue, добавлены проверки лимита MBZ и переданного клиента queue.
- Проверки: `make check`, `go test -race` по httpclient/queue/mbz/images/imagecache/
  handlers/engine зелёные; Vitest 471 тест.


### T112 — retry и context-aware очередь

- `internal/httpclient/retry.go`: `DoWithRetry`/`RetryPolicy` пересоздаёт
  запрос/тело на каждую попытку, закрывает тела промежуточных ответов/ошибок `Do`,
  делает backoff с `MaxBackoff`/`MaxElapsed` и ожиданием по `ctx.Done()`, учитывает
  `Retry-After` (секунды/HTTP-date), по умолчанию ретраит только идемпотентные методы
  (`POST/PATCH` — только явный opt-in).
- LBZ relay переведён на `DoWithRetry` с сохранением существующей политики retry для
  POST (явный `AllowNonIdempotent`), контекстом/закрытием тел/`Retry-After`.
  `queue`: `Options`/`NewRequestQueueWithOptions`, лимит конкурентности через слоты
  (`DefaultConcurrency = 8`), отмена ожидания слота, сохранены rate limit/drain/
  идемпотентный `Shutdown`. `engine/engine.go`: фоновая работа отменяется отдельным
  `appCtx`, при shutdown сначала останавливается HTTP-сервер, затем дренатся очередь
  MBZ/images.
- Тесты: `httpclient/retry_test.go` (успех/пересоздание тела/закрытие/исчерпание/
  отмена/`Retry-After`/`MaxElapsed`/transport/запрет retry POST/парсинг заголовка),
  `queue_test.go` (лимит конкурентности, отмена слота, shutdown/drain),
  `lbz_relay_test.go` (отмена в backoff, `Retry-After`). Проверки: `make check`,
  `go test -race` по httpclient/queue/handlers/engine зелёные; Vitest 471 тест.
  Риск: ручной SIGTERM сценарий `engine.Run` не тестировался.


### T113 — аудит провайдеров изображений

- Контекст: `ValidateImageURL(ctx, url)` больше не использует `context.Background()`;
  `DownloadImage`/`resolveImage`/`replaceImage` пробрасывают ctx до HEAD/GET; Subsonic
  валидирует URL с контекстом. `images.Provider` получил `ValidateImageURL`,
  адаптер делегирует провайдеру; MockFinder/ErrorFinder/фейки обновлены; ошибки
  альбомов унифицированы с артистами (логируются, не прерывают fallback).
- Закрытие тел во всех ветках Deezer/Subsonic/LastFM и HEAD/GET в images/imagecache.
  Валидация URL: только http(s), непустой host, без credentials; политика редиректов
  `SafeRedirect` (лимит 5, проверка URL, запрет HTTPS→HTTP downgrade) подключена через
  `httpclient.Options.CheckRedirect`.
- Лимиты: HEAD проверяет `Content-Length` (20 MiB), GET — статус/Content-Type/размер;
  imagecache — размеры 8192px и 25M пикселей через `image.DecodeConfig` + fallback
  `bimg.Size`; исправлен `%w` с nil; `readAllLimited` использует
  `httpclient.ReadLimited`. Опции нормализуются; Subsonic без валидного URL и LastFM
  без ключа не включаются; Deezer пробует следующие алиасы; LastFM non-2xx — ошибка;
  Content-Type нормализуется `mime.ParseMediaType`.
- Тесты: httptest/fake RoundTripper на ctx, unsafe URL/redirects, Content-Length/
  пиксели/размеры, закрытие тел, лимиты, опции, fallback/ошибки, проброс ctx.
  Проверки: `make check` и `go test -race` по images/imagecache/httpclient/application/
  handlers/engine зелёные; Vitest 471 тест. Замечание: private/loopback IP dialer не
  блокируется (нужны локальный Subsonic/httptest), защита — схема/host/credentials/
  redirects.


### T114 — удаление мёртвого кода и дедупликация backend

- `internal/summary/image.go` уже отсутствовал (пакет удалён в T50). В LBZ handler
  удалены устаревшие type/const-алиасы (используется `internal/lbz` напрямую).
- SQLite aliases/counts дедуплицированы: `Save*Aliases`/`GetAll*Aliases`/`Delete*Alias`/
  `SetPrimary*Alias` сведены к helper'ам `aliases.go`, counts/`Get*Stats` — к общим
  timeframe/item/query helper'ам в `counts.go`. Три interest-handler'а сведены к
  `interestHandler` (`engine/handlers/get_interest.go`).
- Удалены `KOITO_SQLITE_ENABLED`/`sqliteEnabled`, `KOITO_ALLOWED_HOSTS`/`AllowedHosts`/
  `AllowAllHosts`, неиспользуемые `DatabaseUrl`/`ENABLE_FULL_IMAGE_CACHE_ENV` и
  startup-предупреждения; обновлены docs configuration/installation/navidrome, добавлены
  cfg-тесты на игнорирование удалённых флагов и запрет `KOITO_DATABASE_URL`.
- Проверки: `make check` и `go test -race` по cfg/sqlite/handlers/engine зелёные;
  Vitest 97 файлов / 471 тест; oxlint 0/0.


### T115 — финальный backend test sweep

- Удалён пустой тест-заглушка `TestListenActivityOptsToTimes` (`internal/db/period_test.go`),
  добавлены табличные тесты `StartTimeFromPeriod`/`TimeframeToTimeRange` (границы
  года/месяца/ISO-недели, TZ, unix/from-to, период, fallback). Покрытие: `internal/db`
  1.1% → 93.2%, `internal/cfg` 38.7% → 99.0%, `internal/transport/http/query`
  53.3% → 96.7%, `internal/httpclient` 84.0% → 86.2%, `ports` 5.4% → 27.0%.
- Флаков/порядковых зависимостей/утечек под `-race`/`-shuffle=on` не воспроизведено;
  пустых `Test*`/`t.Skip` в Go-тестах нет. Проверки: `make check`,
  `go test -race -shuffle=on -count=1 ./...` и `-count=2` по затронутым пакетам зелёные.
  Итоговое покрытие total 86.7%; handlers 99.1%, middleware 100%, sqlite 84.9%,
  application 94.7%, imagecache 95.1%, images 87.9%, httpclient 86.2%, mbz 74.3%,
  utils 97.3%, queue 96.7%, cfg 99.0%, db 93.2%, query 96.7%, engine 50.9% (Run/
  startup вне тестов). Риск ручного SIGTERM `engine.Run` остаётся.


### T116 — метаданные маршрутов через meta

- Добавлен `shared/lib/meta.ts` (`pageMeta`: title, og:title, description, title ошибок
  `404/Error/Oops! - Koito`). `export const meta: Route.MetaFunction` добавлен во все
  маршруты: Home, media (данные из `clientLoader` через `appQueryClient`, initial data
  в feature-страницы), charts, listens, rewind (динамический title из URL), world-map,
  redirects (`Redirects - Koito` + исправленный description про scrobble-правила),
  dev-only theme-helper (типизирован `MetaFunction`).
- Убраны JSX `<title>/<meta>` из RedirectsPage/MediaLayout/ChartLayout/RewindPage/
  WorldMapPage/ErrorBoundary; title ошибок перенесён в root meta. Root использует общий
  `appQueryClient`, ErrorBoundary — отдельный свежий клиент.
- Тесты: `routes/meta.test.ts` (статические/динамические meta, errors, media loader),
  обновлён `RedirectsPage.test.tsx`. Проверки: `make check`, typecheck/test/lint (0/0)/
  fmt/build зелёные; Vitest 98 файлов / 484 теста.


### T117 — 401/403, сессия, логгер/тосты, guest UI

- `unwrap()` уведомляет подписчиков об 401/403. `AppProvider`: на 401 сбрасывает
  user, чистит кэш кроме config/user и показывает тост «Your session has expired…»;
  403 не сбрасывает сессию (тост + лог); повторные 401 без разлогиненного не плодят
  тосты. `shouldRetryQuery` не ретраит 4xx/abort и один раз ретраит транзиентные.
- login/logout больше не делают `location.reload()`: `refreshSession` перезапрашивает
  `/user` и чистит кэш, logout через `clearSessionCache`; `pageReload` удалён.
- Добавлены `shared/lib/logger.ts` и `ToastProvider`/`useToast`; `entry.server.tsx`
  использует логгер; прямых `console.*` в app нет (override только в logger.ts).
- `user === null`: публичные экраны доступны, админ-контролы скрыты, drag/drop загрузки
  изображений не монтируется, действия listens скрыты, redirects показывает read-only
  уведомление, Settings — только вход.
- Тесты: logger, toast, 401/403-подписка, retry-политика, истечение сессии, login/logout
  без reload, guest read-only UI/скрытие drag/drop. Проверки: `make check`,
  typecheck/test (99 файлов / 495 тестов)/lint (0/0)/fmt/build зелёные.


### T118 — code splitting, bundle-анализ и prefetch

- Анализ: route-модули уже split, `InterestGraph`/`WorldMap` уже lazy (T93/T94);
  barrel-реэкспорты без `sideEffects` тянули listens/charts/AllTimeStats (~100 kB) на
  все страницы, а SearchModal/SettingsModal/MediaModals грузились сразу. После
  изменений root closure 369.7 → 229.2 kB, Home 311.4 → 240.3 kB, media
  315.3 → 257.6/257.0/249.5 kB, root chunk 45.5 → 11.1 kB; search/settings/MediaModals/
  MergeModal/TrackMergeModal вынесены в lazy-чанки без preload в index.html.
- `package.json` получил `"sideEffects": ["**/*.css"]`; `SidebarSearch`/`SidebarSettings`
  используют `React.lazy` + `Suspense`/`LazyBoundary` и монтируются после первого
  открытия/наведения; `LastPlayed`/`ListensPage`/`MediaActions` лениво грузят модалки
  по действию. Добавлен `shared/ui/LazyBoundary`. `SidebarItem` использует
  `prefetch="intent"` + debounce 100 мс hover/focus с отменой; `Sidebar` прогревает
  queryClient для `/redirects`, `/world-map`, `/rewind` через `prefetchQuery`.
- Тесты: `Sidebar`, `SidebarItem`, `LazyBoundary`, sidebar search/settings,
  MediaActions. Проверки: `make check`, typecheck/test (101 файл / 499 тестов)/lint (0/0)/
  fmt/build зелёные; визуально в браузере не проверялось (покрыто тестами).


### T119 — coverage-пороги/ratchet, CI-артефакты и docs/testing

- `vitest.config.ts`: thresholds statements 95, branches 88, functions 94, lines 96,
  `reportOnFailure: true`; фактические 95.17/88.16/94.12/96.12%.
- `Makefile`: `web.check` использует `web.test.coverage`, локальный `make check`
  проверяет те же пороги; CI Web job уже запускает `make web.test.coverage` и
  загружает `web-coverage` artifact (`if: always()`), Go artifact `go-coverage` на месте;
  YAML проверен.
- Добавлен `docs/testing.md` (команды, baseline/таблица порогов, исключения,
  обновление ratchet, CI-артефакты), обновлены AGENTS.md/README/PR template/
  `06-frontend-test-strategy.md`. Негативная проверка порогов (`--coverage.thresholds.*=100`)
  дала exit 1; `make check` зелёный, Vitest 101 файл / 499 тестов.


### T120 — ревизия entry.server и SSR-зависимостей (D03)

- Проект использует React Router 7 framework mode в SPA-режиме (`ssr: false`),
  прод раздаётся Go-сервером из `apps/web/build/client`. `react-router build` в SPA
  всё равно пререндерит root в index.html через штатный server entry, поэтому
  `@react-router/node` и `isbot` оставлены (дефолтный `entry.server.node.tsx`), а
  кастомный `app/entry.server.tsx` удалён. Удалены неиспользуемые `@react-router/serve`
  и script `start` (ссылался на несуществующий `build/server/index.js`).
- Обновлены `package.json`/`pnpm-lock.yaml`, `vitest.config.ts` (exclude entry) и
  `docs/testing.md` (нет отдельного Node-сервера). Проверки: `make web.build` (SPA,
  `build/client/index.html`, каталога `build/server` нет), `pnpm install
  --frozen-lockfile`, typecheck/test (101 файл / 499 тестов)/test:coverage/lint 0-0/
  fmt/build/`make check` зелёные. Риск: штатный server entry при build-time ошибках
  пишет через `console.error`, не через logger.


### T121 — ревизия Dockerfile, ассетов и документации

- Фактический Dockerfile — корневой; устаревшие `apps/web/Dockerfile` и
  `apps/web/.dockerignore` (`node:20-alpine`, `npm ci`, `package-lock.json`,
  `npm run start`) удалены. Из Dockerfile убран лишний `COPY ./db ./db`
  (миграции встроены `go:embed`), в `.dockerignore` добавлен `apps/web/coverage`,
  из `apps/web/oxfmt.config.ts` убран ignore `package-lock.json`. Все файлы
  `apps/web/public` используются; локальных шрифтов нет (только Jost/League Spartan
  из root.tsx); остатков themes/vanilla-extract/SSR/start нет.
- Документация: обновлены образы `ghcr.io/gabehf/koito:latest` в README/installation/
  navidrome, добавлен `KOITO_COOKIE_SECURE` в configuration; docs/testing.md/AGENTS
  актуальны. Проверки: `make check`, typecheck/test:coverage/lint/fmt/build,
  `pnpm --filter @koito/docs build`, `docker build --check`, реальный `docker build`
  и smoke контейнера (`/`, `/apis/web/v1/config`) зелёные.

---

## GATE M4

- Backend: T111 единый `internal/httpclient` (timeouts/UA/лимиты/ctx), T112 retry +
  context-aware очередь/лимит конкурентности/graceful shutdown, T113 аудит
  image-провайдеров (ctx/закрытие тел/URL+redirects/лимиты пикселей/размера), T114
  удаление дублей/мёртвого кода/устаревших env-флагов, T115 финальный sweep
  (`-race -shuffle=on`, coverage total 86.7%, handlers 99.1%, middleware 100%).
- Frontend: T116 meta во всех маршрутах, T117 401/403/сессия + logger/toasts + guest UI,
  T118 code splitting (root closure 369.7→229.2 kB) + prefetch, T119 coverage ratchet
  (95/88/94/96) + CI artifacts + docs/testing.md, T120 D03 (удалён SSR entry/serve,
  SPA build), T121 Dockerfile/assets/docs cleanup + успешный docker build/smoke.
- Все проверки зелёные: `make check`, web 101 файл / 499 тестов, coverage thresholds
  95.17/88.16/94.12/96.12, `go test -race -shuffle=on ./...`, Docker build/smoke.


## M5

### T122 — characterization и baseline imagecache

- `imagecache_characterization_test.go`: размеры 64/128/300/640/1000 и source 1200 на
  разных соотношениях, центр-кроп, качество source q100 vs small q85, `StripMetadata`
  (EXIF/XMP/ICC, orientation 6), MIME/WebP (`RIFF/WEBP`, `VP8 `), входные
  JPEG/PNG/GIF/WebP, ошибки/битые файлы/лимиты/download pipeline; зафиксирована
  особенность libvips с частичным decode обрезанного JPEG.
- `imagecache_benchmark_test.go`: `BenchmarkCompressImage` для 6 размеров (webp-bytes,
  B/op, allocs/op); baseline записан в `docs/refactor/T122-imagecache-baseline.md`.
  Медианы на 1600×1600 JPEG: 64 — 3.42ms/1834B, 128 — 4.36ms/4666B, 300 —
  9.10ms/9286B, 640 — 30.95ms/29920B, 1000 — 58.23ms/45466B, source 1200 q100 —
  94.34ms/194022B; память 494–689 KB/op. Проверки: `make check`, `go test -race
  ./imagecache ./internal/images` зелёные; Vitest 101 файл / 499 тестов.


### T123 — pure-Go ImageProcessor PoC и бенчмарки

- `internal/imageproc`: PoC за интерфейсом `ImageProcessor` — JPEG/PNG/GIF/WebP вход
  (`image.DecodeConfig` + `golang.org/x/image/webp`), лимиты 20 MiB/8192px/25M пикселей,
  контракт T122 (64/128/300/640/1000 + source 1200, центр-кроп, upscale по
  `px <= max(w,h)`, alpha), EXIF orientation до кропа, метаданные не выводятся;
  ресайз `x/image/draw` ApproxBiLinear + быстрый RGBA путь; WebP-выход
  `github.com/deepteams/webp v1.2.9` (pure Go lossy VP8, q85/100). Добавлены тесты и
  бенчмарк. Production `imagecache`/bimg не тронуты.
- Бенчмарки vs T122: 64/128/300/640/1000/source — 15.70/17.10/21.11/35.50/56.22/96.20 ms
  (vs 3.42/4.36/9.10/30.95/58.23/94.34 ms; на крупных паритет, мелкие медленнее);
  WebP 2114/4962/9270/26404/33502/148914 B (vs 1834/4666/9286/29920/45466/194022 B);
  Go-heap 4.5–16.3 MiB/op (libvips память в C-heap, не сравнение RSS). Проверялись
  gen2brain/webp (WASM→Go медленнее/тяжелее), nativewebp (lossless), JPEG-fallback
  (быстрее, но больше). Вывод: `deepteams/webp` — практичный кандидат для D07/T124.
- Проверки: `make check`, `go test -race ./internal/imageproc ./imagecache`,
  `CGO_ENABLED=0 go test ./internal/imageproc` зелёные; Vitest 499 тестов.


### T124 — решение D07: WebP + deepteams/webp

- Оставить формат WebP с pure-Go энкодером `github.com/deepteams/webp v1.2.9`
  (MIT/BSD-derived libwebp, без CGO, pinned; тесты/`-race`/fuzz зелёные; риск —
  молодой проект, покрыт тестами Koito). Доказательства в
  `docs/refactor/D07-image-format-decision.md`, обновлён `PLAN.md`: на 128+ PSNR/MAE
  практически на уровне libvips (отклонение 0.2–0.6 дБ), на 640…source файлы меньше
  на 12–26%, скорость на крупных паритетна; JPEG/PNG отклонены (потребовали бы
  смены URL/MIME/кэша/OpenAPI/тестов, JPEG в 1.5–2.3× больше).
- Формат/URL `/image/{uuid}/{size}.webp`, MIME `image/webp`, путь кэша и фронт не
  меняются; старые `source.webp` читаются `x/image/webp`, миграция кэша не нужна.
  Проверки: `make check`, `go test`/`-race` deepteams/webp и imageproc (CGO и
  `CGO_ENABLED=0`) зелёные.


### T125 — интеграция pure-Go imageproc в imagecache

- `imagecache` переведён с `bimg`/libvips на `internal/imageproc.PureGo`: `Cache`
  хранит `imageproc.ImageProcessor`, `DownloadImage` пробрасывает ctx, `SaveImage`/
  `GetImage` используют `context.Background()`; удалены bimg-импорт и дублирующие
  `imageDimensions`/`checkImageDimensions`. Формат/URL/MIME/путь кэша не менялись
  (`*.webp`, `image/webp`, старые `source.webp` читаются без миграции).
- Тесты: `decodeWebP` через `golang.org/x/image/webp`, обрезанный JPEG теперь ошибка,
  добавлена ленивая генерация `128x128.webp` из старого libvips `source.webp`;
  удалён тест удалённого дубля. Отчёт `docs/refactor/T125-imagecache-pure-go.md`.
- Метрики (CGO_ENABLED=0): 64/128/300/640/1000/source — 15.62/17.23/20.95/35.45/56.53/
  96.46ms, WebP 2114/4962/9270/26404/33502/148914B, пиковый RSS процесса 45.8 MB против
  103.0 MB bimg (~2.2× ниже). Проверки: `CGO_ENABLED=0 go test ./imagecache
  ./internal/imageproc`, `-race`, `make check` зелёные; Vitest 499 тестов. bimg остаётся
  только в go.mod/исторических docs до T126.


### T126 — удаление bimg/libvips/CGO из сборки

- `go mod tidy` удалил `github.com/h2non/bimg v1.1.9`; `go mod why github.com/h2non/bimg`
  пуст. Из Makefile убраны `CGO_CFLAGS`/`CGO_ENABLED=1` из vet/test/dev/build, удалён
  `build/cgo/vips/vips7compat.h`. Из Dockerfile/CI/`scripts/doctor.sh`/installation docs
  убраны `libvips-dev`/`libvips42`/`pkg-config`/`vips` и CGO_ENV; `AGENTS.md` без
  строки libvips.
- Проверки: `make doctor` ready без libvips/pkg-config; `CGO_ENABLED=0 make check`
  зелёный (Go vet/lint 0 issues, Go tests, web 101 файл / 499 тестов с coverage-
  порогами, fmt, OpenAPI drift). Вне docs/refactor остались только исторические
  комментарии/имя теста про legacy libvips-фикстуру; sharp-libvips в pnpm-lock — часть
  Astro, не CGO. Риск: Docker без явного CGO_ENABLED=0 проверяется T127.


### T127 — проверка CGO-free static build и libvips-free окружения

- `CGO_ENABLED=0 make check` и полный `CGO_ENABLED=0 go test ./...` зелёные;
  `CGO_ENABLED=0 go build -ldflags='-s -w' ./cmd/api` даёт статический stripped бинарник
  (`file`: statically linked; `ldd`: not a dynamic executable), `go list -deps` без
  runtime/cgo/vips/bimg; `make doctor` ready без libvips/pkg-config. `docker build`
  успешен, `/app/app` статический, smoke контейнера (`/apis/web/v1/config` 200).
- Добавлены `ENV CGO_ENABLED=0` в Dockerfile backend-стадию, `CGO_ENABLED: "0"` в CI
  Go job, `CGO_ENABLED=0` в Makefile `go.build`; отчёт
  `docs/refactor/T127-cgo-free-verification.md`. Проверки: `make check` зелёный;
  реальный GitHub Actions/multi-arch не запускались.


### T128 — тесты imagecache/выдачи изображений и сравнение с libvips

- `imagecache_legacy_test.go`: старый libvips `128x128.webp` отдаётся байт-в-байт
  без перезаписи/source, ленивая генерация 5 размеров из старого `source.webp`
  (VP8, неизменность источника, cache hit), битый/пустой legacy source → ошибка без
  temp/desired файлов, восстановление, очистка temp, объединение конкурентных
  lazy-resize. `imagecache_quality_test.go` + `testdata/` (PSNR/MAE/размер против
  libvips/bimg для `yuu.jpg`). `integration_image_serving_test.go`: upload → `/image/
  {uuid}/{size}.webp` (размеры/MIME/Cache-Control/Accept-Ranges/Last-Modified/
  Content-Length), HEAD/If-Modified-Since 304/Range 206, 404 для невалидного UUID/
  размера/изображения, 500 JSON для битого legacy source, SVG fallback.
- Исправлены: `singleflight.Group` перенесён в поле `Cache`, `saveImage` пишет во
  временный файл + `os.Rename` (без частичных cache hit), невалидный размер —
  `ErrNotFound` до кэша/скачивания (обновлены OpenAPI/spec generation Go+TS).
- Сравнение с libvips 8.19.0/bimg: PSNR pure↔libvips 29.59/35.41/39.47/45.60 дБ для
  64/128/300/source, MAE 5.59/3.04/1.97/0.92; side-by-side 128/300 различий не
  видно, паритет времени на 640…source. Отчёт `T128-imagecache-tests-and-comparison.md`.
  Проверки: `CGO_ENABLED=0 make check`, `-race` по imagecache/application/imageproc/
  engine/handlers зелёные; Vitest 101 файл / 499 тестов.

### T129 — альтернативная ветка отказа от M5

- Не применима: PoC принят (D07/T124), M5 выполнен с pure-Go WebP; закрываем как
  not applicable, T125–T127 не cancelled.

---

## GATE M5

- `go mod why github.com/h2non/bimg` пуст; `CGO_ENABLED=0 make check`, полный
  `CGO_ENABLED=0 go test ./...`, статический stripped бинарник (`file`/`ldd`), Docker
  build/smoke без libvips, `make doctor` ready — зелёные.
- Формат WebP (`deepteams/webp`), URL/MIME/кэш/фронт согласованы; legacy `source.webp`
  читается без миграции/лениво генерируется; контракт размеров/качества/EXIF/ошибок
  покрыт characterization/legacy/quality/serving тестами. CI/Docker/Makefile/doctor/
  docs/AGENTS без libvips/pkg-config/CGO.


## M6

### T130 — финальная проверка и аудит high-рисков

- `CGO_ENABLED=0 make check` exit 0: Go vet/lint 0 issues, все Go-тесты,
  web typecheck/oxlint 0 warnings/Vitest 101 файл 499 тестов/coverage 95.17/88.16/
  94.12/96.12 (пороги 95/88/94/96), fmt, OpenAPI drift Go+TS. Дополнительно
  `GOTOOLCHAIN=go1.25.0 CGO_ENABLED=0 make check`, `go test -shuffle=on`,
  `go test -race -shuffle=on`, `go build ./...`, SPA build, статический stripped
  бинарник (ldd not dynamic), docker build --check, ручной SIGTERM smoke (exit 0,
  Shutdown successful), `make doctor` ready.
- CI PR #16 падал на `Check Go API drift` из-за отличий deflate-спеки oapi-codegen
  между Go 1.27.5 локально и 1.25.0 в CI. Исправлено пином `GO_TOOLCHAIN` в Makefile
  для сборки `oapi-codegen` и перегенерацией `openapi.gen.go` под Go 1.25.0;
  `make api.check.go` теперь зелёный в обоих тулчейнах. Для T130-коммита нужен
  пуш/PR (сделан ведущим).
- Аудит high-рисков: backend B-01…B-07 закрыты (T14–T21, T42–T70, arch-тесты,
  UnitOfWork, пул SQLite), frontend H1–H9 закрыты (T27–T36, T54–T60, T79–T117).
  Дополнительно исправлено: `RequestIDHook` подключён в `initLogger`;
  `PruneOrphanedImages` при ошибке ассоциаций возвращает ошибку и не удаляет кэш.
  Подтверждены: порядок `TestNowPlaying` (`-shuffle=on` зелёный), `OptsFromRequest`
  (T69), `GetImageSource` → `ErrNotFound` (T65), `PassthroughTxManager` только тестовый.
- Остаточные ограничения (не high): нет автотеста SIGTERM `engine.Run` (ручной smoke
  пройден), логирование application опущено из-за arch-запрета, multipart File через
  сетевой слой jsdom не проверяется, `logger.New`/`cfg.Load` процессно-глобальные.
  Отчёт `docs/refactor/T130-final-verification.md`.


### T131 — карта архитектуры «после»

- Добавлен `docs/refactor/07-architecture-map-after.md` (636 строк) в структуре и
  нумерации `01-architecture-map-before.md`: стек/версии, Go-пакеты и граф импортов,
  middleware/68 маршрутов, потоки submit/LBZ, изображения, кэш статистики, SQLite/
  UnitOfWork/миграции, внешние интеграции, memkv/queue/httpclient/shutdown, конфиг,
  web SPA/маршруты/слои/темы/сборка, apps/docs, инвентарь/процесс, внешние интеграции,
  открытые ограничения и таблица «было / стало» по всем зонам.
- Все 144 ссылки проверены (отсутствующих путей нет); `make check` зелёный.
