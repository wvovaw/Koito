# Трекер задач рефакторинга Koito

Статус: активен; ветка `refactor/architecture`.
Источники: [PLAN.md](PLAN.md), [01-architecture-map-before.md](01-architecture-map-before.md), отчёты `02`–`06`.
Артефакты `docs/refactor/` временные и удаляются после завершения цикла (M6).

## Как вести

- `[ ]` — todo, `[x]` — done, `[ ] **в работе**` — выполняется сейчас.
- Одна задача — один небольшой PR/коммит; в сообщении коммита указывать ID, например `M0-BE-1: add API key ownership tests`.
- Задачи с `depends:` не начинать до закрытия зависимости.
- Чекбокс обновляется в том же PR, что и задача. Критерий закрытия — `make check` зелёный (или явно указанная проверка для док-задачи).
- Дефект, найденный по ходу, заводится новой строкой с ID следующего свободного номера в своем треке.

## Следующие шаги (M0)

1. `M0-BE-1` — тесты ownership API-ключей (IDOR); красный тест → сразу `M1-BE-1`.
2. `M0-BE-2`–`M0-BE-4` — middleware/auth, routes/rate limit, export.
3. `M0-FE-1`–`M0-FE-2` — Vitest + RTL + MSW spike, smoke boot/Home.
4. `M0-INFRA-1` — `make web.test` и шаг CI, зафиксировать baseline.

---

## M0. Guardrails и страховка

### Уже сделано

- [x] `M0-GUARD-1` — 22 внешних скилла project-local в `.agents/skills` + `skills-lock.json` (через `npx skills add -p`), без собственных `koito-*` скиллов.
- [x] `M0-GUARD-2` — исследования `00`–`06`, карта «до» `01`, план `PLAN.md` и аудит `02` (включая этап отказа от CGO).

### Backend

- [ ] `M0-BE-1` — P0-тесты ownership API-ключей: `internal/db/sqlite/user_test.go` (валидация, пользователи, сессии, API-ключи, включая удаление чужого ключа) и `engine/handlers/apikeys_test.go` (generate/get/update/delete, 401/400/201/204/500, чужой ключ). `depends: нет`; красный тест IDOR закрыть сразу `M1-BE-1`.
- [ ] `M0-BE-2` — `engine/middleware/authenticate_test.go`: режимы cookie/API key/оба/LoginGate, невалидные токены, ошибка БД, `GetUserFromContext`, `next` не вызывается при 401.
- [ ] `M0-BE-3` — `engine/handlers/auth_test.go` + `route_auth_test.go`: login/logout/me/update user, reset password, 401 для защищённых групп, rate limit `/login` (11-й запрос → 429), `/health` 503/200, LoginGate off/on.
- [ ] `M0-BE-4` — `internal/export/export_test.go` + `engine/handlers/export_test.go`: пустой/многостраничный экспорт, ошибки, `Content-Disposition`, round-trip экспорт → `ImportKoitoFile` → те же listens.

### Frontend

- [ ] `M0-FE-1` — test spike: добавить devDeps (`vitest`, `@vitest/coverage-v8`, `jsdom`, `@testing-library/react`, `jest-dom`, `user-event`, `msw`), `apps/web/vitest.config.ts` без `reactRouter()`, `test/setup.ts` и MSW-инфраструктуру; проверить совместимость версий с Vite 8/React 19/TS 6.
- [ ] `M0-FE-2` — smoke-тест boot/Home на MSW (провайдеры, React Query, vanilla-extract, базовые запросы); убедиться, что тест детерминирован и не требует реальной сети.

### Инфраструктура

- [ ] `M0-INFRA-1` — цели `make web.test` / `web.test.coverage` (по мере готовности), добавить `web.test` в `web.check`/CI, `.gitignore` для `coverage`; зафиксировать baseline (покрытие Go-пакетов, 54 oxlint-warning, размеры бандла/тестов).

## M1. Критические исправления и стабилизация контракта

### Backend

- [ ] `M1-BE-1` — закрыть IDOR API-ключей: `DeleteApiKey` (и update/get) scoped по владельцу, 404/403 для чужого ключа; тест из `M0-BE-1` зелёный (`engine/handlers/apikeys.go:56-84`, `internal/db/sqlite/user.go:210-213`). `depends: M0-BE-1`.
- [ ] `M1-BE-2` — сессии/cookie: `Secure` по конфигу/HTTPS, `SameSite`, политика `remember_me`/30 дней, защита `POST /logout` от CSRF/аутентификация; тесты.
- [ ] `M1-BE-3` — LBZ: декодировать/валидировать/аутентифицировать до relay; лимит relay-горутин; `doLbzRelay` закрывает тело/пересоздаёт запрос на ретрай; починить `WriteHeader`/`Content-Type`; тесты валидации/частичного батча/relay.
- [ ] `M1-BE-4` — ответы/ошибки: убрать `return`-баги (`get_first_activity.go`, `now_playing.go`, `lbz_validate.go`), корректные заголовки экспорта после auth, `WriteError` → `application/json` `{"error": ...}` через `json.NewEncoder`, не отдавать `err.Error()`, маппить ошибки `UpdateUser` в 400/409; тесты.
- [ ] `M1-BE-5` — SQLite: переписать `UpdateTrack` без пуловых методов внутри tx; закрыть `rows`/проверить `rows.Err` в `GetUserUploadedImageIDs` и остальных методах; обернуть `SaveAlbum/SaveArtist/SaveTrack` + алиасы в одну транзакцию; тесты на deadlock/откат.
- [ ] `M1-BE-6` — изображения/провайдеры: `http.Client{Timeout}`, лимит тела `io.LimitReader`, закрытие `Body` на всех ветках, проверка `resp != nil`/`err` и длины слайсов, `return` после non-2xx в Deezer/Subsonic; починить `queue` (context, `Shutdown`, закрытие канала) и `memkv.Close` через `sync.Once`.
- [ ] `M1-BE-7` — CORS (полные методы/заголовки web API) и статика (`fileServer` уважает `root`/`workDir`, защита от traversal); тесты/проверка.

### API / контракт

- [ ] `M1-API-1` — зафиксировать матрицу «операция → статусы → тело» для всех 66 операций; решить вопросы: пустые коллекции `[]` vs `null`, `now-playing` zero-value, deprecated `DELETE /listens`, валидация query/body. `depends: нет`.
- [ ] `M1-API-2` — нормализация ошибок: JSON `application/json`, единый `Error`, тесты на `WriteError`/429/401/404/500 (координировать с `M1-BE-4`).
- [ ] `M1-API-3` — создать `api/openapi.yaml` (OpenAPI 3.1.0) на все 66 операций: `operationId`, tags, security (`cookieAuth`, `apiKeyAuth` `Token <key>`, LoginGate, публичные), схемы `components`, multipart, `/export`, LBZ, 204 без content; проверить покрытие маршрутов `engine/routes.go`. `depends: M1-API-1`.

### Frontend

- [ ] `M1-FE-1` — `ChartLayout`/`AlbumChart`/`ArtistChart`/`TrackChart`/`Listens`: убрать двойной `fetcher.load`/неверный ключ `fetcher.data?.[endpoint]`, выровнять `page` по умолчанию, убрать `as any`.
- [ ] `M1-FE-2` — `PeriodControls`: исправить `yearLowerLimit` (не мутировать `Date`/не использовать результат `setFullYear`), вынести расчёт дат в чистую функцию; убрать impure-вызовы в рендере.
- [ ] `M1-FE-3` — `ImageDropHandler`/`MediaLayout`: явный `itemType`/`id` (включая track), зависимости эффекта, показ ошибки загрузки, корректный endpoint обложки трека.
- [ ] `M1-FE-4` — `AppProvider`: обработать ошибку `getCfg()` (error state + retry вместо вечного `null`), проверять `res.ok` у `/user`, убрать/реализовать мёртвые `configurableHomeActivity`/`homeItems`.
- [ ] `M1-FE-5` — `ErrorBoundary`: обернуть в `QueryClientProvider`, исправить `src` на `/yuu.jpg`, проверить сценарий ошибки маршрута + открытие Settings/API Keys.
- [ ] `M1-FE-6` — мутации/перезагрузки: убрать мутации в рендере (`TopItemList`/`Artist`, удалить мёртвый `TopArtists`), починить инвалидацию `SetVariousArtist`, заменить `window.location.reload()` на обёртку/инвалидацию, исправить `setLoading`-гонки, `RedirectsPage` `name`, убрать `console.log`.
- [ ] `M1-FE-7` — удалить подтверждённый мёртвый код/ассеты/зависимости (`react-is`, `@recharts/devtools`, `vite-tsconfig-paths`, мёртвые компоненты/иконки/утилиты, неиспользуемые `public/*.svg`, `types/timeframe.ts`, `THEME_KEYS`; `@react-router/serve`/Dockerfile — по проверке в `M4-FE-5`).
- [ ] `M1-FE-8` — тестируемость: API-обёртка с абсолютным URL/базовым URL, `createQueryClient()`/вынос провайдеров из `root.tsx`, обёртка `reloadPage()`, изоляция `color.js`, доступные имена кнопок/`htmlFor` в `LoginForm`.

### Тесты

- [ ] `M1-TEST-1` — тесты к каждому фиксу `M1-BE-*`: characterization/regression, ownership, ошибки валидации, отсутствие побочных эффектов при ошибке.
- [ ] `M1-TEST-2` — первые фронтовые тесты: API-обёртка/утилиты дат/URL, чистые парсеры, smoke-тесты после тестируемости; `make check` зелёный.

### DoD M1

- [ ] high-риски B из `02` закрыты или явно помечены регрессионными тестами.
- [ ] формат ошибок единый (`application/json`), статусы/заголовки последовательны, `api/openapi.yaml` создан и валиден.
- [ ] фронтовый P0 исправлен, мёртвый код/зависимости удалены, тестовый фундамент работает в CI.

## M2. Границы backend + типизированный клиент

### Backend

- [ ] `M2-BE-1` — разорвать `internal/db/sqlite → internal/catalog`: вынести `BuildImageList`/URL-логику из catalog в domain/маппер; sqlite зависит только от domain/портов. `depends: M0/M1 тесты`.
- [ ] `M2-BE-2` — разорвать `internal/importer → engine/handlers`: вынести DTO ListenBrainz (`LbzSubmitListenPayload` и т.п.) в отдельный пакет, переписать `importer/listenbrainz.go` на общий парсер/сервис.
- [ ] `M2-BE-3` — DI конфигурации: передавать `Config`/нужные поля в конструкторы `sqlite`, `mbz`, `images`, `imagecache`, `catalog`, `logger`; убрать чтение `cfg.*` из адаптеров/домена (composition root — только `cmd/api`/`engine`).
- [ ] `M2-BE-4` — убрать глобалы/`sync.Once`: `memkv.Store`, `images.imgsrc`, logger-глобал, goose-глобалы, `artistCountryBackfillActive`; создавать в composition root/сервисе.
- [ ] `M2-BE-5` — выделить `internal/application` сервисы (Catalog, Stats/Analytics, Auth, Images, Import/Export) и порты; handlers становятся тонкими; единая инвалидация кэша из сервисов, долгоживущий `singleflight`.

### API / клиент

- [ ] `M2-API-1` — добавить зависимости `openapi-typescript` (dev) + `openapi-fetch` (runtime), скрипт генерации `schema.d.ts`/`client.ts` (пути `app/shared/api/...`), проверить совместимость с TS 6 и игноры oxlint/oxfmt.
- [ ] `M2-API-2` — `shared/api/client.ts`: единый экземпляр `openapi-fetch`, helper ошибок/`ApiError`/204/JSON, типы из `schema.d.ts`; `make api.gen.ts`.

### Frontend

- [ ] `M2-FE-1` — мигрировать `apps/web/api/api.ts` (фасад на время) и все прямые `fetch` (`AppProvider`, `WorldMapPage`, `RewindPage`, `ArtistManager`, `SetVariousArtist`, `ExportModal` и др.) на сгенерированный клиент + React Query.
- [ ] `M2-FE-2` — перевести `clientLoader` на `queryClient.ensureQueryData` или `useQuery`; убрать ручные `useEffect(fetch)`/`setLoading`; мутации через `useMutation` + `invalidateQueries`.
- [ ] `M2-FE-3` — после миграции удалить ручные типы/`handleJson`/дубли `api.ts`; проверить, что `grep fetch(` вне `shared/api` пуст.

### Тесты

- [ ] `M2-TEST-1` — фронтовые тесты API-слоя/`clientLoader`, медиа-маршрутов (`/artist/:id`, `/album/:id`, `/track/:id`), Rewind, поиска, настроек на MSW.
- [ ] `M2-TEST-2` — backend: unit-тесты сервисов с fake-портами, контрактные тесты handlers; продолжить матрицу `04` (P0/P1).

### DoD M2

- [ ] `go list` без запрещённых импортов; handlers не ходят в БД/домен/инфраструктуру напрямую.
- [ ] на фронте один API-клиент и один слой серверных данных; прямых `fetch`/`window.location.reload()` нет.

## M3. Данные/транзакции, HTTP-контракт, фронтовые фичи и стили

### Backend

- [ ] `M3-BE-1` — узкие репозитории/порты и `UnitOfWork`/`TxManager`; убрать вызовы пула внутри транзакций; атомарные save/merge/import.
- [ ] `M3-BE-2` — консистентные ошибки `ErrNotFound`/`ErrConflict`, `RowsAffected`, `rows.Err`, `QueryRowContext` везде; тесты откатов.
- [ ] `M3-BE-3` — single-user alignment: явно зафиксировать single-user модель, убрать/задокументировать противоречия `user_id`, не добавлять multi-user изоляцию/миграции; проверить ownership/экспорт.
- [ ] `M3-BE-4` — устранить N+1 в summary/списках/топах; `GetActiveDays` с учётом tz; `OptsFromRequest`/`parseTZ`; оценить `MaxOpenConns(1)`/WAL.
- [ ] `M3-BE-5` — DTO-пакет `transport/http/dto` и мапперы; прекратить отдавать `internal/models`/БД-структуры как HTTP-контракт.
- [ ] `M3-BE-6` — централизованный error middleware (типизированные ошибки → статус/JSON), валидация query/body, единые 400, порядок заголовков/статусов, CORS/auth-группы, статический сервер.
- [ ] `M3-BE-7` — исправить `GetActiveDays`/остальные найденные баги контракта и покрыть тестами.

### API / Go

- [ ] `M3-API-1` — `oapi-codegen` **v2.8.2** (не latest): модели/embedded-spec в `internal/api/openapi`, контрактные тесты `kin-openapi` (успех, 204/201, 400/401/404/500, multipart, `/export`, LBZ, login gate).
- [ ] `M3-API-2` — PoC `chi-server`/`strict-server` на одной группе (например `/user/apikeys` или чтения артиста/альбома/трека); решение о масштабировании зафиксировать.
- [ ] `M3-API-3` — `make api.gen.go`, read-only `make api.check` (генерация во временный файл + diff), включить в `make check`/CI.

### Frontend

- [ ] `M3-FE-1` — ввести `app/features/*` и `app/shared/{ui,hooks,lib,providers}`; переносить фичи по одной: redirects → rewind → world-map → charts → media → listens → search → auth/theme.
- [ ] `M3-FE-2` — вынести UI-примитивы: `Modal` (один focus-trap/portal), `AsyncButton`/`ConfirmButton`, `Pagination`, `Card`, `Skeleton`, `Combobox` (обёртка downshift), `useAverageGradient`.
- [ ] `M3-FE-3` — декомпозировать god-компоненты (`MediaLayout`, `RedirectsPage`, `WorldMapPage`, `RewindPage`, `ActivityGrid`, `ApiKeysModal`, `ListensTable`, `ArtistManager`, `MergeModal`) и убрать дубли (`Top*Card`/`TopTracks`, `AlbumChart`/`ArtistChart`/`TrackChart`, `SearchModal`).
- [ ] `M3-FE-4` — стили: Tailwind v4 + CSS-переменные из одного источника; удалить legacy `app/themes.css`/неопределённые классы/`.border`; вынести inline-градиенты; удалить vanilla-extract после переноса тем; унифицировать шрифты.
- [ ] `M3-FE-5` — `React.lazy`/`Suspense` (или route lazy) для тяжёлых `InterestGraph`/recharts и `WorldMap`/world-atlas; проверить бандл.
- [ ] `M3-FE-6` — типы: убрать `any`/`Function`/лишние `as`, использовать route typegen (`Route.ComponentProps`, `+types`), включить `noUnusedLocals`/`noUnusedParameters`.
- [ ] `M3-FE-7` — oxlint: перевести правила Tech debt в `error`, починить 54 warning, добавить правила границ импортов/`no-explicit-any`/`no-console` (доступными средствами oxlint/TS).
- [ ] `M3-FE-8` — формы/URL/состояние: типизировать колбэки, убрать `action="#"`, решить вопрос `react-hook-form`/`zod` только при необходимости; URL как источник `period`/фильтров; удалить неиспользуемые пропсы/компоненты.

### Тесты

- [ ] `M3-TEST-1` — расширить Vitest: чарты/пагинация, world map, redirects, админ-модалки, компоненты с логикой и формами.
- [ ] `M3-TEST-2` — backend: store/migrations/imagecache/export/importer/summary/mbz/queue и fuzz по приоритетам `04`.

### DoD M3

- [ ] транзакции атомарны, ошибки типизированы; API spec ↔ код проверяются в CI.
- [ ] фронт соответствует `routes → features → shared`; стили единые; `oxlint` без предупреждений, strict TS включён.

## M4. Внешние интеграции и фронтовая финализация

### Backend

- [ ] `M4-BE-1` — единый HTTP-клиент/транспорт: таймауты, `User-Agent`, лимиты тела, `NewRequestWithContext` везде, retry с пересозданием запроса и закрытием тела.
- [ ] `M4-BE-2` — context-aware очередь: лимит конкурентности, отмена, graceful shutdown без утечек; провайдеры изображений: валидация опций, HEAD/GET с контекстом, закрытие тел, лимиты размера/пикселей.
- [ ] `M4-BE-3` — удалить мёртвый код (`internal/summary/image.go`), дублирование парсинга LBZ/алиасов/interest/counts, устаревшие env-флаги; расширить тесты, включить `-race`/`-shuffle` там, где полезно.

### Frontend

- [ ] `M4-FE-1` — `export const meta` во всех маршрутах, убрать JSX `<title>/<meta>`, исправить description в redirects.
- [ ] `M4-FE-2` — обработка 401/403 и обновления сессии, единый логгер/тосты, убрать оставшиеся `console.*`, поведение при `user === null`.
- [ ] `M4-FE-3` — производительность: code splitting тяжёлых страниц, проверка бандла, prefetch данных по hover/навигации при необходимости.
- [ ] `M4-FE-4` — тесты фаз 3–4 из `06`: coverage-пороги/ratchet, артефакты coverage в CI, обновление документации.
- [ ] `M4-FE-5` — финальная ревизия `entry.server.tsx`, `@react-router/node`/`isbot`, `@react-router/serve`/скрипт `start`, `apps/web/Dockerfile`, шрифтов; удалить/оставить осознанно и проверить сборку.

### DoD M4

- [ ] внешние вызовы не блокируют shutdown, нет утечек тел/горутин.
- [ ] фронтовые P4-задачи и документация закрыты.

## M5. Отказ от bimg/libvips/CGO

- [ ] `M5-IMG-1` — тесты/бенчмарки `imagecache`: размеры `64/128/300/640/1000` и source `1200`, квадратный кроп, качество, `StripMetadata`/EXIF, MIME, ошибки; замеры размера файла/скорости/памяти.
- [ ] `M5-IMG-2` — PoC pure-Go процессора за интерфейсом `ImageProcessor`: декод JPEG/PNG/GIF + `golang.org/x/image/webp`, `image.DecodeConfig`, ресайз/кроп через `golang.org/x/image/draw` или `imaging`/`bild`.
- [ ] `M5-IMG-3` — решение по WebP-энкодеру: проверенный pure-Go энкодер или переход на JPEG/PNG; при смене формата обновить `internal/catalog/images.go` (`.webp`), MIME/путь кэша, миграцию/перегенерацию `source.webp`, проверить `Content-Type`/фронт.
- [ ] `M5-INFRA-1` — убрать `bimg` из `go.mod` (`go mod tidy`); удалить CGO-обвязку: `CGO_ENABLED=1`/`CGO_CFLAGS` в `Makefile`, `build/cgo`, `libvips-dev`/`libvips42`/`pkg-config` в `Dockerfile`, `.github/workflows/ci.yml`, `scripts/doctor.sh`, документации/`AGENTS.md` (строку libvips).
- [ ] `M5-INFRA-2` — проверить `CGO_ENABLED=0 make check`, сборку и статичность бинарника (`ldd`/`file`); убедиться, что Docker/CI/doctor работают без libvips.
- [ ] `M5-TEST-1` — тесты `imagecache` и HTTP-выдачи изображений, регрессия существующего кэша; визуальное сравнение и бенчмарк против libvips.
- [ ] `M5-DECIDE` — если PoC не даёт приемлемого качества/скорости/формата: явно зафиксировать отказ от этапа и оставить libvips с обоснованием.

### DoD M5

- [ ] `go mod why github.com/h2non/bimg` пуст; `CGO_ENABLED=0` build/tests/CI зелёные.
- [ ] изображения всех размеров корректны (размер/MIME/визуал/бенчмарк); миграция кэша/URL проверена.
- [ ] Docker, CI и `doctor` не требуют libvips/pkg-config.

## M6. Финальная проверка и карта «после»

- [ ] `M6-FINAL-1` — финальный `make check` (включая `CGO_ENABLED=0`, drift-проверки и все тесты); убедиться, что CI зелёный и high-риски закрыты.
- [ ] `M6-ARCH-1` — `docs/refactor/07-architecture-map-after.md` в той же структуре, что `01-architecture-map-before.md` (пакеты, маршруты, потоки, интеграции), + таблица «было / стало».
- [ ] `M6-DOC-1` — постоянные конвенции/скиллы и возможные правки `AGENTS.md` — только отдельным решением (по умолчанию не добавлять); временные артефакты `docs/refactor/` удалить после фиксации итогов.
- [ ] `M6-CLOSE-1` — закрыть оставшиеся задачи/риски, проверить DoD всех этапов.

## Открытые решения (из PLAN.md)

- [ ] `DECIDE-1` — мультиюзерность: решено single-user; детали чистки `user_id` зафиксировать до `M3-BE-3`.
- [ ] `DECIDE-2` — шрифты: Inter vs Jost/League Spartan (до `M3-FE-4`/`M4-FE-5`).
- [ ] `DECIDE-3` — `entry.server.tsx`/`@react-router/serve`/`start`/Dockerfile: проверить SPA-сборку (до `M4-FE-5`).
- [ ] `DECIDE-4` — формы: добавлять ли `react-hook-form`/`zod` (после P2/M3-FE-8).
- [ ] `DECIDE-5` — публичные чтения при выключенном `LoginGate`: подтвердить осознанность (до `M3-BE-6`).
- [ ] `DECIDE-6` — API-ключи в БД и `Secure` cookie за reverse proxy: подтвердить хеширование/политику (до `M1-BE-2`).
- [ ] `DECIDE-7` — формат изображений после libvips: WebP pure-Go vs JPEG/PNG (до `M5-IMG-3`).
