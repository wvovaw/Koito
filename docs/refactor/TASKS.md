# Трекер задач рефакторинга Koito

Статус: активен; ветка `refactor/architecture`.
Источники: [PLAN.md](PLAN.md), отчёты `01`–`06` в этом каталоге.

## Как пользоваться

- **T01…T132 — единицы делегирования.** Одна задача = один субагент = один PR/коммит; в сообщении
  коммита указывать ID, например `T14: scope API key deletion by owner`.
- Если в задаче не сказано «только тесты», тесты и проверки входят в неё. После задачи —
  целевые тесты и `make check` (или явно указанная проверка для док-задач).
- `depends:` — не начинать до закрытия зависимости. `∥` — можно вести параллельно с указанными
  задачами в отдельном worktree, если не пересекаются файлы.
- Задачи идут в рекомендуемом порядке номеров. Ранее пронумерованные задачи можно брать
  параллельно, если их зависимости уже закрыты и файлы не пересекаются.
- Чекбоксы и `TASKS.md` обновляет **ведущий** после мержа PR, чтобы параллельные агенты не
  конфликтовали за файл. Субагент возвращает отчёт: изменённые файлы, тесты/команды, результат.
- `GATE Mx` — это не задача для делегирования, а проверка ведущего перед переходом к следующему
  milestone. Все высокорисковые и спорные решения (`D01…D07`) подтверждаются ведущим/пользователем.
- Дефект, найденный по ходу, заводится ведущим новым ID в конце соответствующего milestone.

## Выполнено до старта очереди

- [x] `DONE-1` — 22 внешних скилла установлены project-local в `.agents/skills` + `skills-lock.json`
  через `npx skills add -p`; собственные `koito-*` скиллы не создавались, `AGENTS.md` не менялся.
- [x] `DONE-2` — исследования `00`–`06`, карта «до» `01`, план `PLAN.md`, аудит `02`.
- [x] `DONE-3` — в план и аудит добавлен отдельный этап отказа от bimg/libvips/CGO (M5/этап 7).

---

## M0. Guardrails и страховка

- [x] **T01** · `M0` · BE · только тесты — `internal/db/sqlite/user_test.go`: валидация username/пароля,
  SaveUser/GetUserByUsername/GetAdminUser/UpdateUser, сессии, базовые API-ключи (свои ключи).
  depends: —; acceptance: пакет зелёный, тесты детерминированы/изолированы.
- [x] **T02** · `M0` · BE · только тесты — `engine/handlers/apikeys_test.go`: свои ключи
  generate/get/update/delete, 400/401/201/204/500, пустой/битый payload, ошибки store.
  depends: —; ∥ T01; acceptance: тесты через `httptest`/in-memory SQLite.
- [x] **T03** · `M0` · BE · только тесты — `engine/middleware/authenticate_test.go`: cookie/API key/
  SessionOrAPIKey/LoginGate, невалидные токены, ошибка БД, `GetUserFromContext`, `next` не вызван при 401.
  depends: —; ∥ T01/T02/T04; acceptance: покров режимов 0%.
- [x] **T04** · `M0` · BE · только тесты — `engine/handlers/auth_test.go` + `route_auth_test.go`:
  login/logout/me/update user/reset password, 401 защищённых групп, rate limit `/login` (11-й → 429),
  `/health` 503/200, LoginGate off/on. depends: —; ∥ T03; acceptance: маршруты/статусы зафиксированы.
- [x] **T05** · `M0` · BE · только тесты — `internal/export/export_test.go` + `export` handler:
  пустой/многостраничный экспорт, ошибки, `Content-Disposition`, round-trip экспорт → `ImportKoitoFile`.
  depends: —; ∥ T03/T04; acceptance: тесты зелёные без сети.
- [x] **T06** · `M0` · FE — test spike: devDeps (`vitest`, `@vitest/coverage-v8`, `jsdom`,
  `@testing-library/react`, `@testing-library/jest-dom`, `user-event`, `msw`), отдельный
  `apps/web/vitest.config.ts` без `reactRouter()`, `test/setup.ts`, MSW-инфраструктура и фикстуры.
  depends: —; acceptance: пробный тест запускается, версии совместимы с Vite 8/React 19/TS 6.
- [x] **T07** · `M0` · FE — smoke boot/Home через MSW (провайдеры, React Query, vanilla-extract,
  базовые запросы); убрать реальные сетевые запросы из теста. depends: T06.
- [x] **T08** · `M0` · INFRA — цели `make web.test` / `web.test.coverage`, добавить `web.test` в
  `web.check` и CI, `.gitignore` для coverage; зафиксировать baseline (Go coverage, 54 oxlint-warning).
  depends: T07; acceptance: `make check` зелёный с новым тестом.

**GATE M0**: [x] T01–T08 закрыты; `make check` зелёный; базовые метрики записаны.

---

## M1. Критические исправления и стабилизация контракта

### API-контракт: решения и спецификация

- [x] **T09** · `M1` · API — матрица решений «операция → статусы → тело»: `[]` vs `null`,
  `now-playing` zero-value, deprecated `DELETE /listens`, валидация query/body, LoginGate/публичные чтения,
  формат ошибок. Оформить короткий `docs/refactor/api-contract-decisions.md` для агентов.
  depends: —; ∥ backend-тестам M0/M1.
- [x] **T10** · `M1` · API — `utils.WriteError` → `application/json` `{"error": ...}` через
  `json.NewEncoder`; то же для 429 limiter; тесты экранирования/Content-Type. depends: T09.
- [x] **T11** · `M1` · API — bootstrap `api/openapi.yaml` (OpenAPI 3.1.0): info, components
  (`Error`, `ImageList`, `User`, `ApiKey`, security schemes cookieAuth/apiKeyAuth `Token <key>`),
  paths публичных/служебных/auth/user/apikeys + скрипт/тест сверки путей с `engine/routes.go`.
  depends: T09.
- [x] **T12** · `M1` · API — добавить в `api/openapi.yaml` 24 LoginGate-операции чтения с явным
  security/`x-koito-auth-mode`, параметрами и схемами. depends: T11; acceptance: файл валиден.
- [x] **T13** · `M1` · API — добавить в `api/openapi.yaml` 37 SessionOrAPIKey-мутаций + 2 LBZ-операции,
  multipart/export/204/201/headers; покрыть все 68 операций. depends: T12; acceptance: валидатор + route coverage.

### Backend: безопасность, корректность, ресурсы

- [x] **T14** · `M1` · BE — IDOR API-ключей: regression-тест на чужой ключ + scoped fix
  `DeleteApiKey`/update/get по владельцу, 404/403 для чужого. depends: T01, T02.
- [x] **T15** · `M1` · BE — сессии/cookie: `Secure` по конфигу/HTTPS, `SameSite`, политика
  remember_me/30 дней, CSRF/аутентификация `POST /logout`; проверить/решить хеширование API-ключей в БД
  (`D06`). depends: T03.
- [x] **T16** · `M1` · BE — LBZ: декодировать/валидировать/аутентифицировать до relay; не релеить
  ошибки; ограничить число relay-горутин; тесты валидации/частичного батча/401. depends: T04.
- [x] **T17** · `M1` · BE — `doLbzRelay`: закрытие тела в каждом цикле, пересоздание запроса на ретрай,
  корректные `WriteHeader`/`Content-Type`; httptest-тесты. depends: T16.
- [x] **T18** · `M1` · BE — убрать `return`-баги (`get_first_activity`, `now_playing`, `lbz_validate`),
  проверить статусы/тела; тесты. depends: T04.
- [x] **T19** · `M1` · BE — заголовки экспорта после auth/подготовки, не отдавать `err.Error()` в
  merge, маппить ошибки `UpdateUser` в 400/409; тесты. depends: T05.
- [x] **T20** · `M1` · BE — SQLite deadlock/rows: `UpdateTrack` без вызовов пула внутри tx,
  закрыть `rows`/проверить `rows.Err` в `GetUserUploadedImageIDs`; тесты на `MaxOpenConns(1)`.
  depends: T01.
- [x] **T21** · `M1` · BE — атомарные `SaveAlbum`/`SaveArtist`/`SaveTrack` + алиасы в одной транзакции;
  тесты отката. depends: T01.
- [x] **T22** · `M1` · BE — изображения/провайдеры: `http.Client{Timeout}`, `io.LimitReader`, закрытие
  `Body` на всех ветках, проверки `resp != nil`/`err`/длины слайсов, `return` после non-2xx; тесты httptest.
  depends: —; ∥ T20/T21.
- [x] **T23** · `M1` · BE — очередь: context-aware вызовы, безопасное закрытие канала, `Shutdown`,
  без потери задач; тесты. depends: —.
- [x] **T24** · `M1` · BE — `memkv.Close` идемпотентный (`sync.Once`), тесты TTL/истечения/DeletePrefix/
  повторного Close. depends: —.
- [x] **T25** · `M1` · BE — CORS web API (полные методы/заголовки) и LBZ CORS; тесты preflight/headers.
  depends: —.
- [x] **T26** · `M1` · BE — статический сервер: уважать `root`/`workDir`, кэш-заголовки, защита от
  `..`/path traversal; тесты. depends: —.

### Frontend: тестируемость и P0-баги

- [x] **T27** · `M1` · FE — API-обёртка с абсолютным/base URL + `createQueryClient()`/вынос
  `AppProviders` из `root.tsx`; unit-тесты обёртки. depends: T06/T07; можно ∥ backend M1.
- [x] **T28** · `M1` · FE — обёртка `reloadPage()` вместо прямых `window.location.reload()`;
  изоляция `color.js.average` в util/хук; тесты через мок обёртки. depends: —.
- [x] **T29** · `M1` · FE — доступные имена: `aria-label` иконочным кнопкам, исправить
  `htmlFor`/`id` в `LoginForm`; проверить основные интерактивные элементы. depends: —.
- [x] **T30** · `M1` · FE — `ChartLayout`/`AlbumChart`/`ArtistChart`/`TrackChart`/`Listens`: убрать
  двойной `fetcher.load`/неверный ключ, выровнять `page`, убрать `as any`; тест. depends: T06/T07.
- [x] **T31** · `M1` · FE — `PeriodControls`: исправить `yearLowerLimit`, чистые функции дат без
  мутации `Date`, убрать impure-вызовы в рендере; unit-тесты. depends: T06.
- [x] **T32** · `M1` · FE — `ImageDropHandler`/`MediaLayout`: явный `itemType`/`id`, endpoint обложки
  трека, зависимости эффекта, отображение ошибки; тест. depends: T07.
- [x] **T33** · `M1` · FE — `AppProvider`: error state + retry при ошибке `getCfg()`, проверка `res.ok`
  `/user`, убрать/реализовать мёртвые поля; тесты. depends: T27.
- [x] **T34** · `M1` · FE — `ErrorBoundary`: обернуть в `QueryClientProvider`, исправить `/yuu.jpg`,
  проверить открытие Settings/API Keys из ошибки; тест. depends: T27.
- [x] **T35** · `M1` · FE — убрать мутации в рендере (`TopItemList`/`Artist`, удалить мёртвый
  `TopArtists`), `setLoading`-гонки, `RedirectsPage` `property→name`, отладочные `console.log`; тесты.
  depends: T07.
- [x] **T36** · `M1` · FE — заменить reload-вызовы на `reloadPage()`/инвалидацию, исправить
  инвалидацию `SetVariousArtist` (`["get-album", id]`); тесты. depends: T28.
- [x] **T37** · `M1` · FE — удалить неиспользуемые зависимости `react-is`, `@recharts/devtools`,
  `vite-tsconfig-paths`; обновить lockfile, проверить build.
- [x] **T38** · `M1` · FE — удалить подтверждённый мёртвый код: компоненты/иконки/утилиты/
  `types/timeframe.ts`/`THEME_KEYS`; предварительный grep-аудит, отдельный PR. depends: T37.
- [x] **T39** · `M1` · FE — удалить неиспользуемые `public/*` ассеты после проверки ссылок.
  depends: T38.
- [x] **T40** · `M1` · FE · тесты — дополнить тесты API-слоя/clientLoader/парсеров после миграции
  на обёртку T27; depends: T27.
- [x] **T41** · `M1` · FE · тесты — unit-тесты дат/URL/чистых утилит (включая `PeriodControls`,
  `parseParams`, `RewindPage`); depends: T31.

**GATE M1**: [x] high-риски `02` закрыты/покрыты тестами; `WriteError` и статусы согласованы;
`api/openapi.yaml` покрывает 68 операций; фронтовый P0 исправлен; `make check` зелёный.

---

## M2. Границы backend + типизированный клиент

### Backend: циклы, DI, application-слой

- [x] **T42** · `M2` · BE — разорвать `sqlite → catalog`: вынести `BuildImageList`/URL-логику в
  domain/отдельный пакет/маппер; тесты. depends: GATE M0/M1.
- [x] **T43** · `M2` · BE — разорвать `importer → handlers`: вынести DTO ListenBrainz/парсер,
  переписать `importer/listenbrainz.go`; тесты.
- [x] **T44** · `M2` · BE — DI конфигурации: `Config`/поля в конструкторы `sqlite`, `mbz`, `images`,
  `catalog`, `imagecache`, `logger`; убрать `cfg.*` из адаптеров/домена, оставить composition root.
  depends: T42, T43.
- [x] **T45** · `M2` · BE — убрать глобальный `images.imgsrc`/`sync.Once`, внедрять image providers;
  тесты с mock/fake. depends: T44.
- [x] **T46** · `M2` · BE — убрать глобальный logger и goose-глобалы, настроить в composition root/
  адаптере; тесты. depends: T44.
- [x] **T47** · `M2` · BE — убрать `memkv`-глобал и `artistCountryBackfillActive`, внедрять cache/state
  в сервис; тесты. depends: T44.
- [x] **T48** · `M2` · BE — каркас `internal/application` + порты (`Clock`, `TxManager`, репозитории,
  MBZ, ImageProvider, ImageCache) и сборка графа в composition root. depends: T44–T47.
- [x] **T49** · `M2` · BE — `CatalogService`: submit listen, ассоциации, merge/delete/redirects, MBZ;
  handlers тонкие; unit-тесты с fake-портами. depends: T48.
- [x] **T50** · `M2` · BE — `StatsService`/`AnalyticsService`: top/summary/activity/countries/interest,
  единая инвалидация кэша, долгоживущий `singleflight`; тесты. depends: T48.
- [x] **T51** · `M2` · BE — `AuthService`: пользователи, сессии, API-ключи, login gate; тонкие handlers;
  тесты; хеширование API-ключей (SHA-256) и одноразовый показ ключа (D06/T15). depends: T48.
- [x] **T52** · `M2` · BE — `ImageService`: получение/загрузка/удаление/замена изображений, кэш;
  тесты с fake-провайдерами/кэшем. depends: T48.
- [x] **T53** · `M2` · BE — `ImportExportService`: импортёры/экспорт, оркестрация; тонкие handlers;
  тесты. depends: T48.

### API-клиент и frontend

- [x] **T54** · `M2` · API/FE — `api.gen.ts`: добавить `openapi-typescript` (dev) + `openapi-fetch`
  (runtime), скрипт генерации `schema.d.ts` → `apps/web/app/shared/api/generated/`, Make/CI-цель
  `api.gen.ts`; проверить совместимость TS 6/oxlint/oxfmt. depends: T13.
- [x] **T55** · `M2` · API/FE — `shared/api/client.ts`: единый `createClient`, `ApiError`, разбор
  ошибок/204/JSON, DOM-типы; smoke-тест клиента. depends: T54.
- [x] **T56** · `M2` · FE — мигрировать простые React Query-чтения (артист/альбом/топы/interest/чарты)
  на сгенерированный клиент; сохранить поведение. depends: T55, T27.
- [x] **T57** · `M2` · FE — мигрировать прямые `fetch` (`AppProvider`, `WorldMapPage`, `RewindPage`,
  `ArtistManager`, `SetVariousArtist`, `ExportModal` и др.) на сгенерированный клиент/React Query.
  depends: T55.
- [x] **T58** · `M2` · FE — `clientLoader` → `queryClient.ensureQueryData`/`useQuery`; убрать
  `useEffect(fetch)`/ручной `setLoading`; мутации через `useMutation` + инвалидация. depends: T56, T57.
- [x] **T59** · `M2` · FE — удалить старый `api/api.ts`, ручные типы и `handleJson` после миграции;
  проверить пустой `grep fetch(` вне `shared/api`. depends: T58.
- [x] **T60** · `M2` · FE · тесты — тесты API-клиента/loader-ов и медиа-маршрутов
  (`/artist/:id`, `/album/:id`, `/track/:id`) на MSW. depends: T55, T58.
- [x] **T61** · `M2` · FE · тесты — сценарные тесты Rewind (фиксированное время), поиска и настроек/
  темы на MSW. depends: T58.
- [x] **T62** · `M2` · BE · тесты — unit-тесты application-сервисов с fake-портами + расширение
  handler-контрактных тестов по матрице `04`. depends: T49–T53.

**GATE M2**: [x] `go list` без запрещённых импортов; handlers не ходят в домен/адаптеры напрямую;
на фронте один API-клиент и один слой данных; `make check` зелёный.

---

## M3. Данные/транзакции, HTTP-контракт, фронтовые фичи и стили

### Backend: репозитории, контракт, качество

- [x] **T63** · `M3` · BE — узкие repository-порты + `Querier`/`TxManager`/`UnitOfWork` и реализация
  в sqlite; тесты. depends: GATE M2.
- [x] **T64** · `M3` · BE — атомарные составные операции (save/merge/delete/import) через UnitOfWork,
  без вызовов пула внутри tx; тесты отката. depends: T63.
- [x] **T65** · `M3` · BE — консистентные ошибки `ErrNotFound`/`ErrConflict`, `RowsAffected`,
  `QueryRowContext`, аудит `rows.Err`/закрытия `rows` по sqlite; тесты. depends: T63.
- [x] **T66** · `M3` · BE — single-user alignment (`D01`): убрать/задокументировать противоречия
  `user_id`, без multi-user изоляции; тесты ownership/export. depends: T65.
- [x] **T67** · `M3` · BE — устранить N+1 в summary/списках/топах батчевыми запросами; тесты
  фиксированного числа запросов. depends: T65.
- [x] **T68** · `M3` · BE — `GetActiveDays` с учётом `tz`, проверка `rows.Err`; тесты на фиксированных
  датах/зонах. depends: T65.
- [x] **T69** · `M3` · BE — `OptsFromRequest` (лимиты/пагинация/period) и `parseTZ` (валидация/fallback),
  единые 400; табличные тесты.
- [x] **T70** · `M3` · BE — оценка `MaxOpenConns(1)`/WAL под нагрузкой: бенчмарк/вывод, не ломать
  тесты; зафиксировать решение. depends: T64.
- [x] **T71** · `M3` · BE — DTO-пакет `transport/http/dto` + мапперы domain → DTO для catalog/media/
  listens/stats/errors.
- [x] **T72** · `M3` · BE — перевести handlers на DTO, прекратить отдавать `internal/models`/БД-структуры
  в JSON; контрактные тесты. depends: T71.
- [x] **T73** · `M3` · BE — централизованный error middleware + валидация query/body с едиными 400;
  убрать ручную сборку JSON/заголовков; тесты. depends: T72.

### OpenAPI Go и проверки drift

- [x] **T74** · `M3` · API — `oapi-codegen` **v2.8.2** в `./bin` + конфиг: генерация models/
  embedded-spec в `internal/api/openapi`; `go vet`/build. depends: T13, T54.
- [x] **T75** · `M3` · API · тесты — контрактные тесты `kin-openapi`: успешные JSON-чтения/пагинация/
  nullable, 201/204, ошибки 400/401/404/500. depends: T74, T10.
- [x] **T76** · `M3` · API · тесты — контрактные тесты special: multipart-загрузка, `/export`,
  LBZ, LoginGate off/on. depends: T74, T75.
- [x] **T77** · `M3` · API — PoC `chi-server`/`strict-server` на одной группе (например API keys или
  чтение артиста/альбома/трека), оценить объём/риски и зафиксировать решение. depends: T75, T76.
- [x] **T78** · `M3` · API/INFRA — `make api.gen.go`, read-only `make api.check` (Go+TS drift),
  включить в `make check`/CI и документацию PR. depends: T54, T74.

### Frontend: структура, примитивы, фичи

- [x] **T79** · `M3` · FE — scaffold `app/features/*` и `app/shared/{ui,hooks,lib,providers,api,styles}`;
  пилотная миграция `redirects` (route только композиция). depends: GATE M2.
- [x] **T80** · `M3` · FE — UI-примитивы batch 1: `Modal` (portal/focus/escape/outside), `Button`,
  `AsyncButton`/`ConfirmButton`, `Pagination`, `Card`, `Skeleton` + тесты. depends: T79.
- [x] **T81** · `M3` · FE — UI-примитивы batch 2: `Combobox` (обёртка downshift), `useAverageGradient`
  + тесты; заменить дублирующие обёртки. depends: T79.
- [x] **T82** · `M3` · FE — мигрировать `rewind` в `features/rewind` (+ декомпозиция/тесты). depends: T79, T80.
- [x] **T83** · `M3` · FE — мигрировать `world-map` в `features/world-map`. depends: T79, T80.
- [x] **T84** · `M3` · FE — мигрировать `charts` (+ `listens`? только charts) и унифицировать
  `AlbumChart`/`ArtistChart`/`TrackChart` через конфигурируемый компонент. depends: T79, T80.
- [x] **T85** · `M3` · FE — мигрировать `media` (album/artist/track), разбить `MediaLayout` и
  вынести селекторы/URL-парсеры. depends: T79, T80, T81.
- [x] **T86** · `M3` · FE — мигрировать `listens`/activity (`ActivityGrid`, `ListensTable`,
  `ActivityOptsSelector`) и удалить неиспользуемые пропсы/файлы. depends: T79, T80.
- [x] **T87** · `M3` · FE — мигрировать `search`, объединить `SearchModal` с `Modal`, типизировать
  результат/навигацию. depends: T79, T80.
- [x] **T88** · `M3` · FE — мигрировать `auth/account/apikeys` (+ confirm-механизмы), вынести формы/
  мутации в feature. depends: T79, T80.
- [x] **T89** · `M3` · FE — мигрировать `theme/settings`, убрать `ThemeHelper` из прод-маршрута/
  оставить dev-only. depends: T79, T80.
- [x] **T90** · `M3` · FE — дедупликация Top-компонентов (`TopAlbumsCard`/`TopArtistsCard`/`TopTracks`/
  `TopItemList`) после миграций. depends: T84–T89.

### Frontend: стили, производительность, типы и линтер

- [x] **T91** · `M3` · FE — единый источник токенов: CSS-переменные/Tailwind-темы, удалить
  неопределённые классы/конфликт `.border`, проверить визуально ключевые страницы. depends: T90.
- [x] **T92** · `M3` · FE — удалить legacy `app/themes.css`, перенести темы, убрать vanilla-extract
  (плагин/зависимость), унифицировать шрифты (`D02`). depends: T91.
- [x] **T93** · `M3` · FE — lazy-load `InterestGraph`/recharts через `React.lazy`/`Suspense`
  (или route lazy) + fallback. depends: T90.
- [x] **T94** · `M3` · FE — lazy-load `WorldMap`/world-atlas + проверить бандл/страницу.
  depends: T90.
- [x] **T95** · `M3` · FE — типы: убрать `any`/`Function`/лишние `as`, использовать route typegen
  (`Route.ComponentProps`, `+types`). depends: T90.
- [x] **T96** · `M3` · FE — включить `noUnusedLocals`/`noUnusedParameters` и исправить ошибки.
  depends: T95.
- [x] **T97** · `M3` · FE — исправить oxlint-предупреждения по эффектам/зависимостям/`set-state-in-effect`/
  purity/refs/context/memo. depends: T95.
- [x] **T98** · `M3` · FE — исправить `no-array-index-key`, перевести Tech debt правила в `error`,
  добавить правила границ импортов/`no-explicit-any`/`no-console` (по доступности oxlint/TS).
  depends: T97.
- [ ] **T99** · `M3` · FE — формы/состояние: типизировать колбэки, убрать `action="#"`/неиспользуемые
  пропсы, URL как источник периода/фильтров; решить вопрос `react-hook-form`/`zod` (`D04`).
  depends: T90.

### Тесты

- [x] **T100** · `M3` · FE · тесты — Vitest: чарты/пагинация. depends: T84, T98.
- [x] **T101** · `M3` · FE · тесты — Vitest: world map/redirects. depends: T82, T83, T98.
- [x] **T102** · `M3` · FE · тесты — Vitest: админ-модалки, формы, auth-сценарии. depends: T88, T98.
- [x] **T103** · `M3` · FE · тесты — Vitest: компоненты/хуки с логикой. depends: T90, T98.
- [x] **T104** · `M3` · BE · тесты — sqlite catalog/listens/CRUD/merge/migrations (включая upgrade
  схемы 001–005 и откаты). depends: T64, T65.
- [x] **T105** · `M3` · BE · тесты — catalog images/FetchMissing/Prune/миграция imagecache.
  depends: T52, T64.
- [x] **T106** · `M3` · BE · тесты — импортёры (все 5) + окно импорта/повторный запуск.
  depends: T53.
- [x] **T107** · `M3` · BE · тесты — summary (убрать `TestMain`-хак) + ошибки store/handler.
  depends: T50.
- [x] **T108** · `M3` · BE · тесты — MBZ-клиент и очередь через `httptest`/`-race`, shutdown.
  depends: T23, T43.
- [x] **T109** · `M3` · BE · тесты — utils/memkv + fuzz (`ParseArtists`, `DecodeBody`, `ParseIDParam`,
  `OptsFromRequest`, `ParseImageSize`/URL). depends: T24, T69.
- [x] **T110** · `M3` · BE · тесты — разбить `long_test.go` на детерминированные integration-сценарии
  через экспортируемую сборку роутера + route smoke. depends: T49–T53.

**GATE M3**: [x] транзакции атомарны и ошибки типизированы; spec ↔ код проверяются в CI; фронт в
`routes → features → shared`, стили единые, `oxlint` без предупреждений, strict TS включён.

---

## M4. Внешние интеграции и фронтовая финализация

### Backend

- [x] **T111** · `M4` · BE — единый HTTP-клиент/транспорт: таймауты, `User-Agent`, лимиты тела,
  `NewRequestWithContext` везде; unit-тесты. depends: GATE M3.
- [x] **T112** · `M4` · BE — retry с пересозданием запроса/закрытием тела + context-aware очередь:
  ограничение конкурентности, отмена, graceful shutdown; тесты. depends: T111, T23.
- [x] **T113** · `M4` · BE — полный аудит провайдеров изображений: валидация опций, контекстные
  HEAD/GET, закрытие тел, лимиты пикселей/размера, единый интерфейс; тесты. depends: T111, T22.
- [x] **T114** · `M4` · BE — удалить мёртвый код (`internal/summary/image.go`), дубли парсинга
  LBZ/алиасов/interest/counts, устаревшие env-флаги (`sqliteEnabled`). depends: GATE M3.
- [x] **T115** · `M4` · BE · тесты — финальный backend test sweep: `-race`/`-shuffle=on`, покрытие
  критичных пакетов, устранение флаков/пустых тестов. depends: T104–T110, T111–T114.

### Frontend

- [x] **T116** · `M4` · FE — метаданные: `export const meta` во всех маршрутах, убрать JSX
  `<title>/<meta>`, исправить description redirects. depends: GATE M3.
- [x] **T117** · `M4` · FE — обработка 401/403/обновления сессии, единый логгер/тосты, убрать
  оставшиеся `console.*`, поведение при `user === null`. depends: GATE M3.
- [x] **T118** · `M4` · FE — производительность: code splitting тяжёлых страниц, анализ бандла,
  prefetch данных по hover/навигации при пользе; проверить ключевые страницы. depends: T93, T94.
- [x] **T119** · `M4` · FE · тесты/CI — coverage-пороги/ratchet, артефакты coverage в CI,
  документация тестов/команд. depends: T100–T103.
- [x] **T120** · `M4` · FE — ревизия `entry.server.tsx`, `@react-router/node`/`isbot`,
  `@react-router/serve`/`start`, `D03`; удалить/оставить осознанно, проверить SPA build.
- [x] **T121** · `M4` · FE — ревизия `apps/web/Dockerfile`, остатков шрифтов/ассетов и документации;
  удалить устаревшее/обновить инструкции. depends: T120, T92.

**GATE M4**: [x] внешние вызовы не блокируют shutdown и не течут тела/горутины; фронтовые P4-задачи,
coverage и документация закрыты; `make check` зелёный.

---

## M5. Отказ от bimg/libvips/CGO

- [x] **T122** · `M5` · BE · тесты/бенчмарки — характеризовать `imagecache`: размеры `64/128/300/640/1000`
  и source `1200`, центр-кроп, качество, `StripMetadata`/EXIF, MIME, ошибки; baseline размера/скорости/памяти.
  depends: GATE M4.
- [x] **T123** · `M5` · BE — PoC pure-Go `ImageProcessor` за интерфейсом: stdlib + `golang.org/x/image/webp`,
  `image.DecodeConfig`, ресайз/кроп `x/image/draw` или `imaging`/`bild`; сравнительные бенчмарки.
  depends: T122.
- [x] **T124** · `M5` · BE — решение по WebP (`D07`): проверить зрелый pure-Go WebP-энкодер или перейти
  на JPEG/PNG; зафиксировать выбор/отказ в `docs/refactor/PLAN.md`/decision-заметке. depends: T123.
- [x] **T125** · `M5` · BE/FE — реализовать выбранный процессор; если формат изменился — обновить
  `.webp` в `internal/catalog/images.go`, MIME/путь кэша, миграцию/перегенерацию `source.webp`,
  `Content-Type`/фронт; тесты. depends: T124.
- [ ] **T126** · `M5` · INFRA — убрать `bimg` из `go.mod` (`go mod tidy`), CGO-флаги/`build/cgo` из
  Makefile, `libvips-dev`/`libvips42`/`pkg-config` из Docker/CI/`doctor.sh`/документации; обновить
  `AGENTS.md` (убрать строку libvips). depends: T125.
- [x] **T127** · `M5` · INFRA — проверить `CGO_ENABLED=0 make check`, сборку и статичность бинарника
  (`ldd`/`file`); убедиться, что Docker/CI/doctor работают без libvips. depends: T126.
- [ ] **T128** · `M5` · BE · тесты — тесты `imagecache`/HTTP-выдачи изображений, регрессия старого
  кэша, визуальное/бенчмарк-сравнение с libvips. depends: T125, T127.
- [x] **T129** · `M5` · BE · решение — не применимо: PoC принят (D07/T124), отказ от этапа не требуется; оставить
  libvips, закрыть T125–T127 как cancelled и отметить в PLAN/аудите. depends: T123/T124 (альтернативная ветка).

**GATE M5**: [x] `go mod why github.com/h2non/bimg` пуст; `CGO_ENABLED=0` build/tests/CI зелёные;
изображения/кэш согласованы; Docker/CI/doctor без libvips (или зафиксирован отказ от этапа).

---

## M6. Финальная проверка и карта «после»

- [x] **T130** · `M6` · FINAL — финальный `make check` (Go/web тесты, `CGO_ENABLED=0`, drift-проверки,
  coverage, build) и проверка зелёного CI; подтвердить закрытие high-рисков.
- [x] **T131** · `M6` · DOC — `docs/refactor/07-architecture-map-after.md` в той же структуре, что
  `01-architecture-map-before.md` (пакеты, маршруты, потоки, интеграции) + таблица «было / стало».
- [ ] **T132** · `M6` · DOC — решение по постоянным конвенциям/скиллам и правкам `AGENTS.md` (по
  умолчанию не добавлять); зафиксировать итоги и удалить временные артефакты `docs/refactor/` после
  сохранения нужного (карта after/решения).
- [ ] **T133** · `M6` · CLOSE — закрыть оставшиеся задачи/риски, проверить DoD всех этапов и
  освободить ветку/план.

**GATE M6**: [ ] все проверки и тесты зелёные в CI; карта «до/после» показывает достигнутые
границы; isolation/security high-риски закрыты; временные артефакты закрыты/удалены по решению.

---

## Открытые решения ведущего/пользователя

- [x] **D01** — мультиюзерность: решено single-user; детали чистки `user_id` подтверждены в T66 (`docs/refactor/single-user-alignment.md`).
- [x] **D02** — шрифты: решено в T92 — Jost (body) + League Spartan (headings), Inter удалён; один источник Google Fonts в `root.tsx`.
- [x] **D03** — `entry.server.tsx`/`@react-router/node`/`isbot`/`@react-router/serve`/`start`:
  проверить SPA-сборку и решить до T120.
- [x] **D04** — формы: решено в T99 — не вводить `react-hook-form`/`zod`; небольшие формы на локальном состоянии + типизированных валидаторах (`features/auth/model/forms.ts`).
- [x] **D05** — публичные чтения при выключенном `LoginGate`: подтверждено осознанно (T09): модель сохраняется, предупреждение о приватности — в контракте.
- [x] **D06** — API-ключи в БД: решено (T15) — в M1 ключи остаются как есть (совместимость list/UI); хеширование SHA-256 и одноразовый показ ключа — в T51 (M2). `Secure` cookie — `KOITO_COOKIE_SECURE=auto|true|false`, SameSite=Lax.
- [x] **D07** — формат изображений: решено в T124 — оставить WebP с pure-Go энкодером `github.com/deepteams/webp v1.2.9`; JPEG/PNG отклонены (`docs/refactor/D07-image-format-decision.md`).
