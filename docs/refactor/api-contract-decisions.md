# Решения по HTTP-контракту API (T09)

Область: этап M1, API-контракт. Сверено с кодом по HEAD `c09f074` (`engine/routes.go`,
middleware, все `engine/handlers/*.go`, `internal/utils`, `internal/models`, `internal/db`,
`internal/export`, `internal/summary`, `apps/web/api/api.ts`, `LastPlayed.tsx`). Документ —
ориентир для T10–T13, T14–T26 и M3 (T69–T73); задачи — в `TASKS.md`.

## Факт: в коде 68 операций, а не 66

`engine/routes.go` регистрирует **68 уникальных API-операций**: 5 публичных/служебных,
**24** чтения `AuthModeLoginGate`, 37 `AuthModeSessionOrAPIKey`, 2 `AuthModeAPIKey` (LBZ).
`TASKS.md` (T09/T12/T13, GATE M1) и `05-openapi-plan.md` указывают 66 и 22 — расхождение с
кодом; T11–T13 должны покрыть все 68 по `routes.go` (матрица ниже перечисляет все 68).
SPA/static catch-all и `GET /public/*` не считаются API-операциями; `POST /login` с/без rate
limit — одна операция; `GetHead` добавляет HEAD-ответы на GET, но не отдельные операции.

## Решения

### Формат ошибок

- Единый JSON для ошибок: `Content-Type: application/json` (без `charset`; UTF-8 по RFC 8259),
  тело `{"error":"..."}` через `json.NewEncoder` с экранированием. `http.Error` не
  используется, двойного перевода строки нет (Encoder добавляет один `\n`).
- Это целевое для `utils.WriteError` и обработчика 429 limiter (T10). Сейчас `WriteError`
  вызывает `http.Error(w, fmt.Sprintf(...), code)` — `text/plain; charset=utf-8` с
  неэкранированной строкой; 429 limiter делает то же самое.
- Исключения: `GET /apis/web/v1/health` 503 остаётся plain text (`not ready` через
  `http.Error`); дефолтная SVG изображения — `Content-Type: image/svg+xml` (200, `no-store`).
  `GET /image` сейчас отдаёт 404 через `http.NotFound` (plain text) и 500 без тела — целевое
  `Error` JSON (T73/правка handler’а); зафиксировать осознанно.

### Коллекции: `[]`, а не `null`

Все JSON-массивы API — `[]`. `null` допустим только для семантически nullable скалярных/ссылочных
полей (например `musicbrainz_id`, `mbid`, `image`-UUID во внутренних структурах, `source_album`
с `omitempty` и т.п.). Вложенные коллекции (`artists`, `aliases`, `tracks`, `top_*` и т.д.) тоже
всегда `[]`.

Подтверждённые текущие nil-slice места (целевое — `[]`; исправить в M3/T69/T71/T73 и закрепить
тестами, в T09 код не меняется): `GET /artist|album|track/{id}/aliases` (nil при отсутствии
алиасов); `GET /album/{id}/artists`, `/track/{id}/artists`; `artists`/`aliases` внутри моделей
`Artist`/`Album`/`Track`/`Listen`; `GET /redirects`; `GET /user/apikeys`; `GET /search`
(`artists`/`albums`/`tracks` при пустом результате или id-ветке); `GET /listen-activity`
(`activity` = nil при отсутствии бакетов, в т.ч. из-за бага с `range=0`); вложенные массивы
`aliases`/`artists` в `/export`. Уже не-null: `items` у `PaginatedResponse` в top/listens/
artist-country artists (создаются `make(..., 0, ...)`), `countries` в `/artist-countries`
(handler нормализует nil), `top_*` в `/summary`.

### `now-playing`

- Целевое (T18 + контракт): при `currently_playing: false` ответ ровно
  `{"currently_playing": false}` **без** поля `track`; при `true` — `currently_playing: true`
  и обязательный `track` (полная модель `Track`).
- Сейчас Go отдаёт при `false` zero-value `Track` (`NowPlayingResponse.Track` — value-поле).
  Исправить структуру/ответ в T18 (или в M3 DTO T71/T73, если T18 успеет только с `return`);
  в OpenAPI T12/T13 описать как `oneOf` (false-ветка: только `currently_playing: false`, без
  `track`; true-ветка: `currently_playing: true` + required `track`) или optional/never-`track`,
  чтобы TS-клиент не закрепил zero-value.
- `LastPlayed.tsx` уже проверяет `npData?.currently_playing` до обращения к `track`, поэтому
  отсутствие `track` при `false` фронт не ломает. Также в T18 убрать лишние/неявные `return`
  (ветки сейчас взаимоисключающие, но структуру выровнять).

### `DELETE /listens` (deprecated)

- Сохраняется для обратной совместимости в M1; в OpenAPI `deprecated: true`, с параметрами
  `track_id` (query, int32, required) и `unix` (query, int64 unix-секунды, required), статусами
  204/400/401/500. Новым клиентам не использовать; удаление — только в будущей major-версии.
- Актуальная операция — `DELETE /apis/web/v1/listens/{id}` (path `id` int32, ownership по
  `user_id`). Обе операции сейчас возвращают 204 и при отсутствии строки (0 rows), т.к. store не
  проверяет `RowsAffected`; нормализация not-found — M3/T65/T73.

### Валидация query/body

Целевое правило: невалидный JSON, неверный тип, отсутствующий обязательный параметр/поле,
недопустимое значение enum/диапазона → `400` с `Error` JSON. Невалидные числовые/period/tz
параметры не должны молча превращаться в `0`/дефолт, кроме явно документированных правил ниже.
Централизация — T69/T73; в M1 править только явно указанные баги (T18/T19 и т.п.).

- `limit` (top*, listens, artist-countries/{country}/artists): отсутствует/пусто → `100`
  (текущее; default 100 при ошибке `Atoi`). Сейчас `limit > 500` сбрасывается на 100, а `<= 0`
  проходит дальше (0 → store default 20, отрицательный → SQL `LIMIT -1`). Целевое T69: если
  параметр передан — целое `1..500`, иначе `400`; никакого молчаливого сброса/clamp. UI шлёт
  5–100, не ломается.
- `page`: отсутствует/пусто → `1`. Сейчас любое нечисловое или `< 1` → `1`; UI (`LastPlayed.tsx`,
  `TopAlbumsCard.tsx`) шлёт `page=0`. Целевое T69: целое `>= 1`, иначе `400`; на переходный
  период до/вместе с T30/T58 допустимо документированное правило `page=0` как алиас `1`
  (в OpenAPI `minimum: 1`, default 1; после миграции UI алиас убрать).
- `period`: enum `day|week|month|year|all_time`. Сейчас `TimeframeFromRequest` кладёт сырую
  строку, неизвестное непустое значение трактуется как `day` (через `StartTimeFromPeriod`),
  а разбор в `OptsFromRequest` мёртв. Целевое T69: неизвестное значение → `400`; отсутствие —
  пустой Timeframe (без period), как сейчас для пустого.
- `year`/`month`/`week`/`from`/`to`/`artist_id`/`album_id`/`track_id`: сейчас ошибки `Atoi`/
  `ParseInt` молча дают 0. Целевое T69: непустое значение обязано парситься (int для
  year/month/week/ids, int64 unix-секунды для from/to), иначе `400`; диапазоны `month 1..12`,
  `week 1..53`, `year >= 1`, `artist_id`/`album_id`/`track_id` > 0; семантические ошибки → `400`.
- `buckets` (`/artist|album|track/{id}/interest`): обязательный целый параметр. Сейчас
  отсутствие/нечисловое → `400`; `0` проходит парсинг и даёт ошибку store (`500`), а
  отрицательное не валидируется (может привести к панике/500). Целевое T69/T73: required,
  `minimum: 1`, иначе `400`.
- `step`/`range` (`/listen-activity`): `step` enum `day|week|month|year`, отсутствие → `day`;
  сейчас неизвестный `step` молча `day`. `range` отсутствует/0: store подставляет 12, но
  `processActivity` получает 0 и отдаёт `activity: null` (баг). Целевое T69/T73: `range`
  отсутствует → 12, иначе целое допустимого диапазона; неизвестный `step`/недопустимый
  `range` → `400`. Уже сейчас нечисловые `range/month/year/artist_id/album_id/track_id` в
  этом handler дают `400`; ошибка store «month без year» сейчас `500` → целевое `400`.
- `tz`: приоритет `KOITO_FORCE_TZ` → query `tz` → cookie `tz` → локальная зона; поддерживаются
  IANA-имена и legacy-override из `parseTZ`. Сейчас невалидный `tz` молча игнорируется. Целевое
  T69: невалидный явный query `tz` → `400`; невалидный cookie `tz` игнорируется с fallback на
  локальную зону; `ForceTZ` главнее всего. Описать fallback в `description` OpenAPI.
- Body (JSON): `DecodeBody` декодирует один JSON-объект без `DisallowUnknownFields`; ошибки
  синтаксиса/типа и отсутствие обязательных полей сейчас в большинстве handler’ов уже дают
  `400` (проверки `alias`, `label`, `merge_from_id`, `is_primary`, `track_id`/`unix`, `mbid`,
  etc.), но формат/утечки/часть проверок нормализуются в T69/T73. Неизвестные поля сейчас
  игнорируются. `PATCH /user` (`username`/`password`) при ошибках валидации store сейчас
  отдаёт `500` → целевое T19: `400` (невалидный username/пароль), `409` (конфликт, например
  занятый username), иначе `500`.
- Multipart (`PATCH /artist|album/{id}/image`): `multipart/form-data` с полем `image_url`
  (строка, URL проверяется HEAD: 200 + `Content-Type: image/*`) или файлом `image` (sniff
  `http.DetectContentType` → `image/*`); иное/отсутствие → `400`. **Факт по коду:** лимит тела
  5 MiB (`chimiddleware.RequestSize(5<<20)`) навешен только на `GET /image/...`
  (`engine/routes.go:46-47`), а на multipart-загрузки лимита нет — в OpenAPI не обещать 5 MiB;
  добавить лимит отдельной backend-задачей (см. «Открытые решения»).

### Аутентификация, LoginGate, публичные операции

- 5 публичных/служебных операций (`security: []`): `GET /image/{image_id}/{filename}`,
  `GET /apis/web/v1/config`, `GET /apis/web/v1/health`, `POST /apis/web/v1/login`,
  `POST /apis/web/v1/logout` (logout публичный, всегда 204 и очищает cookie).
- 24 чтения — `AuthModeLoginGate`: при выключенном `KOITO_LOGIN_GATE` доступны без
  аутентификации; при включённом требуется cookie `koito_session` или
  `Authorization: Token <key>`, иначе `401`. **D05 принято осознанно:** сохраняем текущую модель
  для T09/T73; предупреждение: по умолчанию gate выключен, и все чтения истории/статистики
  публичны. В OpenAPI: `security: [{cookieAuth: []}, {apiKeyAuth: []}, {}]` + `description` +
  `x-koito-auth-mode: login-gate`.
- 37 мутаций/пользователя/экспорта — всегда `AuthModeSessionOrAPIKey`, иначе `401`;
  `security: [{cookieAuth: []}, {apiKeyAuth: []}]`.
- 2 LBZ — только API key (`AuthModeAPIKey`), cookie не принимается; иначе `401`;
  `security: [{apiKeyAuth: []}]`.
- Схемы: `cookieAuth` — `apiKey` in `cookie` name `koito_session`; `apiKeyAuth` — `apiKey` in
  `header` name `Authorization`, формат `Token <key>` (префикс `token ` case-insensitive, не
  Bearer). Cookie ставится `HttpOnly`, `Path=/`; `Secure=false`, `SameSite` не задан (T15).
  `POST /login` — 204 + `Set-Cookie`, срок 24 ч или 30 дней при `remember_me: true`;
  `POST /logout` — 204 + очистка cookie (`MaxAge=-1`), проверка Origin/Referer (403 при
  cross-origin). T15: `Secure` по `KOITO_COOKIE_SECURE` (`auto`/`true`/`false`) или HTTPS,
  `SameSite=Lax`; **D06** решено — хеширование ключей и одноразовый показ — в M2/T51.
- `POST /login` ограничен `httprate` 10 запросов/мин (если не `KOITO_DISABLE_RATE_LIMIT`);
  11-й → `429`; тело — `Error` JSON (T10).

### Статусы, заголовки, типы

- Единый целевой подход: `200` — чтение/успех с телом; `201` — создание (у alias и
  `POST /listens` тела нет, у `POST /user/apikeys` — JSON `ApiKey`); `204` — удаление/update/
  login/logout/merge без конфликта, без `content`; `400` — невалидный ввод/query/body;
  `401` — auth; `404` — отсутствующий ресурс; `409` — конфликт (T19 `UpdateUser`); `429` —
  login rate limit; `500` — внутренняя ошибка; `503` — health not ready. Точные тела/коды по
  операциям — в матрице; текущие расхождения (404 на любую ошибку store у `GET /artist|album|
  track/{id}`, 400 на ошибки store у top/listens/artist-countries, 500 с `err.Error()`,
  `return`-баги, `WriteHeader` до `Content-Type` в LBZ) нормализуются T18/T19/T16/T17 и T73.
- `Error` JSON — целевое для всех ошибок (кроме health 503 и SVG), включая middleware auth
  (401) и 429. Сейчас `WriteError` — `text/plain`; T10 меняет `WriteError` и limiter.
- `GET /export`: успех `200`, `Content-Type: application/json`,
  `Content-Disposition: attachment; filename="koito_export.json"`, потоковый `KoitoExport`
  (`version: "1"`, `exported_at` RFC3339, `user` — строка username, `listens`). Сейчас заголовки выставляются до
  проверки пользователя/подготовки (401/500 тоже получают attachment-заголовки), ошибка после
  начала потока может дать 200 с обрезанным JSON. Целевое T19: выставлять заголовки после
  auth/подготовки; 401/500 — `Error` без export-заголовков.
- ID — `int32` (`id`, `artist_id`, `track_id`, `*_id`, `current_page`, `items_per_page`);
  счётчики/ранги/длительности-агрегаты — `int64` (`listen_count`, `time_listened`,
  `first_listen`, `all_time_rank`, `total_record_count`, `artist_count`); часть float —
  `float32` (`avg_daily_plays`, `tracks_per_artist`, `albums_per_artist`, `avg_plays_per_day`,
  `avg_minutes_listened_per_day`). UUID — `format: uuid` + nullable там, где `*uuid.UUID`.
- Даты — RFC3339/`format: date-time` (UTC; Go `time.Time`); `first_listen` в моделях — int64
  unix-секунды. `ImageList` — объект строковых URL `{xs, small, medium, large, xl}`; `image`
  в `Artist`/`Album`/`Track` и `image`-UUID в `/export` — разные вещи, не путать.
- `GET /image/{image_id}/{filename}`: без auth; success 200 `image/webp` (кэшированные
  webp-размеры `64x64`, `128x128`, `300x300`, `640x640`, `1000x1000`, `source`), `Cache-Control:
  public, max-age=2592000`; при отсутствии кэша и источника — 404; при ошибке скачивания/
  неизвестном размере — дефолтная SVG 200 `image/svg+xml`, `Cache-Control: no-store`;
  невалидный UUID/размер — 404. Сейчас 404/500 — не JSON (см. формат ошибок).
- LBZ: `LbzSubmitListenRequest` (`listen_type`: `single|playing_now|import`, по умолчанию
  `single`; `payload`: 1..1000 элементов, не-`import` ровно 1; `track_metadata.artist_name`
  и `track_name` обязательны), успех 200 `{"status":"ok"}`; `validate-token` — 200
  `LbzValidateResponse` (`code`, `message`, `valid`, `user_name`). Сейчас в submit-listens
  `Content-Type` ставится после `WriteHeader` (заголовок не попадает в ответ), relay может
  запускаться до декода/валидации/auth; в validate-token при `u == nil` — двойной
  `WriteHeader`/`WriteJSON`. Целевое T16–T18/T17: корректные заголовки/статусы, валидация и
  auth до relay, не релеить ошибки.

## Матрица операций

Обозначения: `Error` — целевой `application/json` `{"error":"..."}` (T10); `Key` — API key
`Authorization: Token <key>`; `Cookie` — `koito_session`; `†` — текущий nil-slice даёт `null`,
целевое `[]`; «целевое» — что будет изменено/документировано задачами. Если статус не помечен
«сейчас», он уже соответствует коду. У групп LoginGate и SessionOrAPIKey ниже опущен общий
префикс `/apis/web/v1` (пути публичных операций и LBZ — полные).

### Публичные и служебные (5)

| Операция | Auth | Статусы / тело / заголовки | Целевое / заметки |
| --- | --- | --- | --- |
| `GET /image/{image_id}/{filename}` | public | 200 `image/webp`, `Cache-Control: public, max-age=2592000`; дефолт SVG 200 `image/svg+xml`, `no-store`; 404/500 | ошибки сейчас plain/пустые → `Error` (T73); 5 MiB `RequestSize` висит тут, но не на multipart; filename/размеры — `64x64/128x128/300x300/640x640/1000x1000` + `.webp` (T11: `ParseImageSize` не принимает `source.webp`) |
| `GET /apis/web/v1/config` | public | 200 `{"default_theme": string}` | — |
| `GET /apis/web/v1/health` | public | 200 пустое тело; 503 plain text `not ready` | 503 — явное исключение из JSON-ошибок; 200 без `Content-Type`/тела |
| `POST /apis/web/v1/login` | public | body `{username, password, remember_me?}`; 204 + `Set-Cookie: koito_session` (`HttpOnly; Path=/; SameSite=Lax`; 24 ч/30 дн); 400; 401; 429; 500 | 11-й запрос/мин → 429; 429 body → `Error` (T10); 400/401/500 сейчас `text/plain` → `Error`; T15: `Secure` по `KOITO_COOKIE_SECURE`/HTTPS; non-persistent не продлевается |
| `POST /apis/web/v1/logout` | public | 204 + очистка `koito_session` (`MaxAge=-1`); 403 при cross-origin Origin/Referer | T15: SameSite=Lax, Secure по конфигу/HTTPS, CSRF по Origin/Referer |

### LoginGate — чтения (24)

| Операция | Auth | Статусы / тело / заголовки | Целевое / заметки |
| --- | --- | --- | --- |
| `GET /artist/{id}` | LoginGate | 200 `Artist`; 400 invalid id; 404 (сейчас на любую ошибку store) | `aliases` †; целевое 404 только not found, 500 internal (T73); ошибка 400 text `invalid album id` |
| `GET /artist/{id}/aliases` | LoginGate | 400 invalid id; 200 `Alias[]`; 500 store | `†` → `[]`; 404 для отсутствующего не возвращается |
| `GET /artist/{id}/interest` | LoginGate | 200 `InterestBucket[]`; 400 нет/нечисловой `buckets`; 500 (сейчас `+err.Error()`) | required `buckets>=1` → 400 на `<=0` (T69/T73); убрать утечку `err.Error()` (T73) |
| `GET /album/{id}` | LoginGate | 200 `Album`; 400 invalid id; 404 (любая ошибка store) | `artists` †; целевое 404/500 (T73) |
| `GET /album/{id}/artists` | LoginGate | 400 invalid id; 200 `Artist[]`; 500 store | `†` → `[]`; 404 не возвращается |
| `GET /album/{id}/aliases` | LoginGate | 400 invalid id; 200 `Alias[]`; 500 store | `†` → `[]` |
| `GET /album/{id}/interest` | LoginGate | 200 `InterestBucket[]`; 400 `buckets`; 500 | как artist interest (T69/T73) |
| `GET /track/{id}` | LoginGate | 200 `Track`; 400 invalid id; 404 (любая ошибка store) | `artists` †; целевое 404/500 (T73) |
| `GET /track/{id}/artists` | LoginGate | 400 invalid id; 200 `Artist[]`; 500 store | `†` → `[]`; 404 не возвращается |
| `GET /track/{id}/aliases` | LoginGate | 400 invalid id; 200 `Alias[]`; 500 store | `†` → `[]` |
| `GET /track/{id}/interest` | LoginGate | 200 `InterestBucket[]`; 400 `buckets`; 500 | как artist interest (T69/T73) |
| `GET /top/tracks` | LoginGate | query limit/page/timeframe/artist_id/album_id; 200 `PaginatedResponse<Ranked<Track>>` (`items` не-null); 400 invalid id; 400 на любую ошибку store | параметры/валидация — T69; `items` всегда `[]`; вложенные `artists` †; ошибки store → 500 (T73) |
| `GET /top/albums` | LoginGate | 200 `PaginatedResponse<Ranked<Album>>`; 400 invalid id; 400 store error | то же; `items` [], вложенные коллекции † |
| `GET /top/artists` | LoginGate | 200 `PaginatedResponse<Ranked<Artist>>`; 400 invalid id; 400 store error | то же; `items` [], `aliases` † |
| `GET /artist-countries` | LoginGate | query timeframe (нет параметров → `all_time`); 200 `{countries: [], unknown_artist_count, pending_artist_count, country_backfill_active}`; 400 store error | `countries` уже `[]`; ошибки store → 500 (T73); invalid timeframe → 400 (T69) |
| `GET /artist-countries/{country}/artists` | LoginGate | path country (`unknown` или 2 буквы, регистр не важен); query q + limit/page/timeframe (нет timeframe → `all_time`); 200 `PaginatedResponse<Ranked<Artist>>`; 400 invalid country; 400 store error | `items` [], вложенные †; invalid query/param → 400 (T69/T73) |
| `GET /listens` | LoginGate | query limit/page/timeframe/artist_id/album_id/track_id; 200 `PaginatedResponse<Listen>` (`items` не-null); 400 при любой ошибке store (сейчас `+err.Error()`) | `items` [], `track.artists` †; invalid query → 400, store → 500, без утечки (T69/T73) |
| `GET /redirects` | LoginGate | 200 `TrackRedirect[]`; 500 store | `†` → `[]` |
| `GET /listen-activity` | LoginGate | query step/range/month/year/artist_id/album_id/track_id/tz; 200 `{activity: [], streak}`; 400 нечисловые параметры; 500 store | `†`: `activity` сейчас `null` при `range` 0/отсутствии; целевое `[]` + `range` default 12 / 400 на invalid (T69/T73); semantic `month` без `year` сейчас 500 → 400 |
| `GET /first-activity` | LoginGate | 200 `{time: RFC3339}`; при ошибке store сейчас `WriteError(500)` без `return`, затем `WriteJSON` сверху | T18: один `return`/корректный 500 `Error`; нет listens → 500 |
| `GET /now-playing` | LoginGate | 200 `NowPlaying`; 500 type assertion/GetTrack | сейчас `false` + zero-value `track`; целевое T18: при `false` только `currently_playing: false` без `track`, при `true` — `track`; OpenAPI `oneOf` |
| `GET /stats` | LoginGate | query timeframe; 200 `StatsResponse` (int64/int/float32); 500 (сейчас `+err.Error()`) | invalid query → 400 (T69); убрать утечку (T73) |
| `GET /search` | LoginGate | query `q` (опц.; `id:<int>` — поиск по id); 200 `{artists, albums, tracks}`; 500 store | все три массива `†` → `[]`; невалидный `q` особо не валидируется |
| `GET /summary` | LoginGate | query timeframe; 200 `Summary` (`top_artists/top_albums/top_tracks` всегда `[]`); 500 | вложенные коллекции †; ошибки generic 500 |

### SessionOrAPIKey — мутации, пользователь, экспорт (37)

| Операция | Auth | Статусы / тело / заголовки | Целевое / заметки |
| --- | --- | --- | --- |
| `DELETE /artist/{id}` | Session/Key | 400 invalid id; 204; 500 store | отсутствующий id сейчас тоже 204 (0 rows); not-found — T65/T73 |
| `DELETE /artist/{id}/aliases` | Session/Key | body `{alias}` required; 400; 204; 500 | ошибки store 500 |
| `POST /artist/{id}/merge` | Session/Key | body `{merge_from_id != 0, replace_image?}`; 400; 204; 500 (`+err.Error()`) | T19: не отдавать `err.Error()` (generic 500) |
| `POST /artist/{id}/aliases` | Session/Key | body `{alias}` required; 400; 201 без тела; 500 | 201 пустое тело |
| `PATCH /artist/{id}` | Session/Key | body `{mbid?}`; 400 invalid JSON/нет полей/невалидный UUID; 204; 500 | MBID — UUID-строка |
| `PATCH /artist/{id}/image` | Session/Key | multipart `image_url` или `image`; 400 invalid id/URL/не image/нет файла/artist not found; 200 `{success, image}` (`image` — UUID-строка); 500 update/delete | artist not found сейчас 400; целевое 404/500 (T73); 5 MiB не применён (см. валидацию) |
| `PATCH /artist/{id}/aliases/primary` | Session/Key | body `{alias}`; 400; 204; 500 (нет aliases/primary ошибки store) | — |
| `DELETE /album/{id}` | Session/Key | 400 invalid id; 204; 500 | отсутствующий id → 204 (T65/T73) |
| `DELETE /album/{id}/aliases` | Session/Key | body `{alias}`; 400; 204; 500 | — |
| `POST /album/{id}/merge` | Session/Key | body `{merge_from_id != 0, replace_image?}`; 400; 204; 500 (`+err.Error()`) | T19: generic 500 |
| `POST /album/{id}/aliases` | Session/Key | body `{alias}`; 400; 201 без тела; 500 | 201 пустое тело |
| `PATCH /album/{id}` | Session/Key | body `{mbid?, is_various_artists?}`, нужен хотя бы один; 400; 204; 500 | — |
| `PATCH /album/{id}/image` | Session/Key | multipart как artist; 400 (включая album not found); 200 `{success, image}` (`image` — UUID-строка); 500 | not found → 404/500 (T73) |
| `PATCH /album/{id}/aliases/primary` | Session/Key | body `{alias}`; 400; 204; 500 | — |
| `PATCH /album/{id}/artists/{artist_id}` | Session/Key | path `id`, `artist_id`; body `{is_primary: bool}` required; 400; 204; 500 | — |
| `DELETE /track/{id}` | Session/Key | 400 invalid id; 204; 500 | отсутствующий id → 204 (T65/T73) |
| `DELETE /track/{id}/aliases` | Session/Key | body `{alias}`; 400; 204; 500 | — |
| `DELETE /track/{id}/artists/{artist_id}` | Session/Key | path ids; 400; 204; 500 | — |
| `POST /track/{id}/merge` | Session/Key | body `{merge_from_id != 0, create_redirect?}`; 400; 204; 500 (`+err.Error()`); при конфликтах 200 `{conflicting_listens, message}` | T19: generic 500; 200 — информационный ответ о конфликте, не 409 |
| `POST /track/{id}/aliases` | Session/Key | body `{alias}`; 400; 201 без тела; 500 | 201 пустое тело |
| `POST /track/{id}/artists` | Session/Key | body `{artist_ids: int32[]}` непустой; 400; 204; 500 | — |
| `PATCH /track/{id}` | Session/Key | body `{mbid?}`; 400; 204; 500 | — |
| `PATCH /track/{id}/aliases/primary` | Session/Key | body `{alias}`; 400; 204; 500 | — |
| `PATCH /track/{id}/artists/{artist_id}` | Session/Key | body `{is_primary: bool}` required; 400; 204; 500 | — |
| `POST /listens` | Session/Key | body `{track_id != 0, unix != 0, client?}` (будущий `unix` → 400); 400; 401; 201 без тела; 500 | `client` по умолчанию `Koito Web UI`; дубликат `INSERT OR IGNORE` → 201 |
| `PATCH /redirects/{id}` | Session/Key | path id; body `{enabled: bool}` required; 400; 404 not found; 500; 204 | 404 уже есть (`ErrNotFound`) |
| `DELETE /redirects/{id}` | Session/Key | path id; 400; 404 not found; 500; 204 | — |
| `DELETE /listens/{id}` | Session/Key | path id; 400; 401; 204; 500 store | актуальная операция удаления listen; ownership `user_id`; отсутствующий id сейчас 204 (T65/T73) |
| `DELETE /listens` *(deprecated)* | Session/Key | query `track_id` (required int32), `unix` (required int64); 400; 401; 204; 500 | `deprecated: true` в OpenAPI; сохранить в M1; новым клиентам — `/listens/{id}` |
| `GET /user/apikeys` | Session/Key | 200 `ApiKey[]`; 401; 500 | `†` → `[]`; в группе SessionOrAPIKey, т.к. читает приватные ключи |
| `POST /user/apikeys` | Session/Key | body `{label}` required; 400; 201 `ApiKey`; 401; 500 | 201 с JSON-телом |
| `PATCH /user/apikeys/{id}` | Session/Key | 400 invalid id/body `{label}`; 204; 401; 500 | сейчас 204 и для чужого/несуществующего (нет RowsAffected); T14: ownership + 404/403 |
| `DELETE /user/apikeys/{id}` | Session/Key | 400 invalid id; 204; 401; 500 | сейчас IDOR (удаляет чужой по id); T14: scoped ownership + 404/403 |
| `GET /user` | Session/Key | 200 `User` (`id`, `username`, `role: admin|user`); 401 | `password` не сериализуется (`json:"-"`) |
| `PATCH /user` | Session/Key | body `{username?, password?}`, хотя бы одно; 400; 204; 401; 500 | T19: ошибки валидации store → 400, конфликт (занятый username) → 409, иначе 500 |
| `GET /export` | Session/Key | 200 `application/json`, `Content-Disposition: attachment; filename="koito_export.json"`, потоковый `KoitoExport`; 401; 500 | T19: заголовки выставлять после auth/подготовки (сейчас и на 401/500); `listens` всегда `[]`, вложенные `aliases`/`artists` † → `[]` |
| `DELETE /data` | Session/Key | 204 без тела; 401; 500 | очистка всех данных, инвалидация stats-кэша |

### ListenBrainz — только API key (2)

| Операция | Auth | Статусы / тело / заголовки | Целевое / заметки |
| --- | --- | --- | --- |
| `POST /apis/listenbrainz/1/submit-listens` | APIKey | body `LbzSubmitListenRequest` (payload 1..1000; non-import — 1; `artist_name`/`track_name` обязательны); 200 `{"status":"ok"}`; 400; 401; 500 `{"status":"internal server error"}` | сейчас `Content-Type` ставится после `WriteHeader`, relay запускается до декода/auth/валидации; T16–T17: валидация/auth до relay, ошибки не релеить, корректные `WriteHeader`/`Content-Type`; ошибки → `Error` (согласовать body в T16/T18) |
| `GET /apis/listenbrainz/1/validate-token` | APIKey | 200 `LbzValidateResponse` (`code:200`, `message`, `valid:true`, `user_name`); 401 при невалидном ключе | сейчас при `u==nil` двойной `WriteHeader(401)` + `WriteJSON(200)` (заголовок теряется); T18: один корректный 401 JSON; выбор тела 401 (`Error` vs `LbzValidateResponse`) зафиксировать в T16/T18 |

## Что менять в T10–T13

- **T10:** переписать `utils.WriteError` на `Content-Type: application/json` + `json.NewEncoder`
  с телом `{"error": ...}` (без `http.Error`/двойного `\n`); тот же формат для 429 limiter в
  `engine/routes.go`; тесты экранирования (`"`, `\`, переводы строк, unicode), Content-Type,
  статусов и ровно одного перевода строки. Health 503 и SVG не трогать — это явные исключения.
- **T11:** `api/openapi.yaml` (OpenAPI 3.1.0), `components` (`Error`, `ImageList`, `User`,
  `ApiKey`, security schemes `cookieAuth`/`apiKeyAuth` с описанием `Token <key>`), публичные/
  служебные/auth/user/apikeys paths; тест/скрипт сверки путей и методов с `engine/routes.go`.
  **Учесть 68 операций (24 LoginGate), а не 66/22** — при расхождении с acceptance T13
  эскалировать ведущему, но spec должен совпадать с `routes.go`.
- **T12:** 24 LoginGate-чтения с `security`-альтернативами + `x-koito-auth-mode: login-gate`,
  параметрами/схемами, `[]`-коллекциями, явным `now-playing` `oneOf`, описанием `tz`/`limit`/
  `period`/`buckets`/`range`; спецификация — целевой контракт (отклонения текущего кода
  помечать в `description` до T69/T73, а не закреплять баги).
- **T13:** 37 SessionOrAPIKey-мутаций + 2 LBZ-операции: 201/204 без `content` где нет тела,
  multipart `image_url`/`image`, `/export` headers, `deprecated: true` у `DELETE /listens`,
  LBZ-схемы (`payload` max 1000, `listen_type`), `Token <key>` только для LBZ, 413/размер
  multipart не обещать (лимита в коде нет); покрыть все 68 операций и прогнать валидатор +
  route coverage.
- Сверка с M3: T69 — `OptsFromRequest`/`parseTZ`/валидация query; T71–T72 — DTO/маппинг;
  T73 — централизованные 400/`Error` middleware, `[]` вместо `null`, убрать утечки
  `err.Error()`. T14–T19 — точечные backend-исправления, перечисленные в матрице.

## Открытые решения / вне scope

- **Расхождение 66 vs 68:** `TASKS.md` и `05-openapi-plan.md` требуют 66/22, в коде 68/24.
  T11–T13 должны следовать коду; ведущему стоит поправить счётчики в `TASKS.md` (в T09 файл не
  меняется).
- **D05** принято осознанно (LoginGate-чтения публичны при выключенном gate) — не пересматривать
  в T09/T73; предупреждение о приватности — в описании/документации.
- **D06** (хеширование API-ключей, `Secure`/`SameSite` cookie, CSRF/атрибуты logout и политика
  remember_me) — остаётся на T15, в T09 не решается.
- **Лимит 5 MiB на multipart:** `RequestSize(5<<20)` навешен только на `GET /image/...`,
  загрузки изображений не ограничены; нужен отдельный backend-фикс (T22/T26/новая задача) и
  только потом `maximum`/413 в OpenAPI.
- **Тело 401 LBZ** (`Error` vs `LbzValidateResponse`) — согласовать в T16/T18 до тестов
  T76/T13; сейчас middleware отдаёт `Error`, handler — `LbzValidateResponse`.
- **Ошибки изображений** (`GET /image` 404/500): plain text/пустое тело; перевод на `Error`
  JSON — T73/отдельная правка (health 503 и SVG остаются исключениями).
- Вне scope T09: CORS (T25), статика/кэш-заголовки (T26), `Create*Alias`/`POST /listens` 201
  без тела сохраняем как есть; production-код не менялся.
