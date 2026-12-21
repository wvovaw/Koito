# Архитектурные решения и итоги рефакторинга Koito

Дата фиксации: 2026-12-21, ветка `refactor/m6` (T130–T133, финальное закрытие).
Итоговая карта архитектуры «после» — [`docs/architecture.md`](architecture.md); команды проверок,
coverage-пороги и CI-артефакты — [`docs/testing.md`](testing.md).

Этот документ заменяет временные артефакты рефакторинга (трекер задач, план, аудиты,
этапные отчёты и реестр решений): нужное сохранено и сокращено здесь, а исходные файлы удалены
в T132. Историю изменений и полные тексты удалённых отчётов можно посмотреть в git history
до коммита T132.

## 1. Ключевые решения D01–D07

| ID | Решение | Где реализовано |
| --- | --- | --- |
| **D01** | Backend **явно single-user**: мультиюзерная изоляция и миграции не добавляются. `models.SingleUserID = 1`; владение сохраняется для API-ключей, сессий, удаления прослушиваний и экспорта; каталог/лента/статистика читаются installation-wide | T66, `internal/models`, `internal/db/sqlite`, `internal/application` |
| **D02** | Шрифты: **Jost** (body) + **League Spartan** (headings), Inter удалён; один источник Google Fonts в `apps/web/app/root.tsx` | T92, `apps/web/app/app.css`, `root.tsx` |
| **D03** | React Router 7 framework mode в **SPA-режиме** (`ssr: false`); кастомный `entry.server.tsx` удалён; `@react-router/node` и `isbot` оставлены для build-time пререндера root; `@react-router/serve` и скрипт `start` удалены; сборка даёт только `build/client` | T120, `apps/web/react-router.config.ts`, `apps/web/package.json` |
| **D04** | Формы: **не вводить** `react-hook-form`/`zod`; локальное состояние + типизированные валидаторы (`features/auth/model/forms.ts`), URL как источник периода/фильтров | T99, `apps/web/app/features` |
| **D05** | Публичные чтения при выключенном `LoginGate` — **осознанное поведение**; модель сохранена, предупреждение о приватности зафиксировано в контракте/OpenAPI | T09, `api/openapi.yaml`, `engine/middleware` |
| **D06** | API-ключи: в M1 хранение не менялось ради совместимости list/UI; в M2/T51 — **SHA-256 хеширование** и одноразовый показ сырого ключа. Cookie: `KOITO_COOKIE_SECURE=auto|true|false`, `SameSite=Lax`, `HttpOnly`, `Secure` по TLS/`X-Forwarded-Proto`; сессия 24 ч без продления или 30 дней со скользящим продлением; `POST /logout` проверяет `Origin`/`Referer` | T15, T51, `internal/application`, `engine/middleware`, `engine/handlers` |
| **D07** | Формат изображений: **оставить WebP** с pure-Go энкодером `github.com/deepteams/webp v1.2.9`; JPEG/PNG отклонены. URL/MIME/кэш не меняются, legacy `source.webp` читается `golang.org/x/image/webp` | T122–T128, `internal/imageproc`, `imagecache` |

## 2. Итоги по milestone и GATE

### M0. Guardrails и страховка — GATE пройден

- Установлен project-local набор из 22 внешних скиллов в `.agents/skills` + `skills-lock.json`
  (собственные `koito-*` скиллы не создавались, `AGENTS.md` не менялся).
- Добавлены P0-тесты backend (пользователи, API-ключи, auth/middleware, маршруты, экспорт),
  Vitest + jsdom + Testing Library + MSW, цели `make web.test`/`web.test.coverage`, CI job Web.
- Baseline M0: Go coverage **25.3%**, oxlint **54 warnings / 0 errors**, web 2 файла / 4 теста.

### M1. Критические исправления и стабилизация контракта — GATE пройден

- Backend: IDOR API-ключей закрыт (`DeleteApiKey(ctx, userID, id)` + 404), cookie/сессии/CSRF
  logout, LBZ relay только после валидации/auth, JSON-ошибки `{"error": ...}`, SQLite deadlock/rows,
  атомарные `Save*` с алиасами, таймауты/лимиты/закрытие тел у провайдеров, context-aware очередь,
  идемпотентный `memkv.Close`, CORS, статика без path traversal.
- API: `api/openapi.yaml` (OpenAPI 3.1.0) покрывает **68** операций (5 public, 24 LoginGate,
  37 SessionOrAPIKey, 2 LBZ), тест сверяет spec с `chi.Walk`; единый JSON-формат ошибок и статусы.
- Frontend: API-обёртка, `createQueryClient`/`AppProviders`, `reloadPage`, доступные имена,
  исправлены чарты/пагинация/даты/загрузка картинок/`AppProvider`/`ErrorBoundary`, удалён мёртвый
  код и неиспользуемые зависимости.
- GATE M1: все задачи закрыты; OpenAPI покрывает 68 операций; P0 фронта исправлен; `make check`
  зелёный. Vitest 29 файлов / 183 теста; oxlint 42 warnings / 0 errors.

### M2. Границы backend + типизированный клиент — GATE пройден

- Backend: разорваны циклы `sqlite → catalog` и `importer → handlers`; удалены
  `internal/catalog`, `internal/importer`, `internal/export`; DI конфигурации/логгера/провайдеров/
  кэша через конструкторы; добавлены `internal/application` (Catalog/Stats/Analytics/Auth/Images/
  ImportExport) и порты (`Clock`, `TxManager`, репозитории, MBZ, ImageProvider, ImageCache).
- Frontend/API: `openapi-typescript` + `openapi-fetch`; сгенерированный `schema.d.ts` и единый
  `shared/api/client.ts`; React Query для чтений/мутаций/инвалидации; удалён legacy `api/api.ts`.
- GATE M2: `go list` без запрещённых импортов, handlers не ходят в адаптеры напрямую, на фронте
  один API-клиент и один слой данных; Vitest 37 файлов / 205 тестов; oxlint 28 warnings / 0 errors.

### M3. Данные/транзакции, HTTP-контракт, фронтовые фичи и стили — GATE пройден

- Backend: узкие repository-порты + `Querier`/`TxManager`/`UnitOfWork` и savepoints; атомарные
  составные операции; типизированные `ErrNotFound`/`ErrConflict`/`ErrInvalidInput`; устранены N+1;
  `GetActiveDays` с TZ; валидация query/body (`limit` 1..500, `period` whitelist, TZ, единые 400);
  DTO-слой и централизованный `httperr`; SQLite pool/WAL/`_txlock=immediate` (см. раздел 3).
- OpenAPI: `oapi-codegen` v2.8.2 генерирует Go-модели/embedded-spec в `internal/api/openapi`;
  контрактные тесты `kin-openapi`; `make api.gen.go`, `make api.gen.ts`, read-only
  `make api.check` в `make check`/CI. PoC `chi-server`/`strict-server` отклонён (см. раздел 3).
- Frontend: структура `routes → features → shared` (10 фич: auth, charts, listens, media,
  redirects, rewind, search, settings, theme, world-map); UI-примитивы; удалены vanilla-extract
  и legacy `themes.css`; единые CSS/Tailwind токены; lazy-load recharts/world-atlas; strict TS +
  `noUnused*` + route typegen; oxlint tech-debt правила переведены в `error`, границы импортов,
  `no-explicit-any`/`no-console`.
- GATE M3: транзакции атомарны, ошибки типизированы, spec ↔ код проверяются в CI, фронт в
  `routes → features → shared`, стили единые, oxlint 0 warnings, strict TS включён. Vitest
  97 файлов / 471 тест; coverage statements 95.57% / branches 88.46%.

### M4. Внешние интеграции и фронтовая финализация — GATE пройден

- Backend: единый `internal/httpclient` (timeouts/UA/лимиты/ctx), retry с пересозданием запроса и
  `Retry-After`, context-aware очередь с лимитом конкурентности и graceful shutdown, аудит
  провайдеров изображений (safe redirects, лимиты пикселей/размера, закрытие тел), удаление
  мёртвого кода и устаревших env-флагов (`KOITO_SQLITE_ENABLED`, `KOITO_ALLOWED_HOSTS` и др.),
  финальный test sweep (`-race -shuffle=on`, Go coverage total 86.7%).
- Frontend: `meta` во всех маршрутах; обработка 401/403, сессия, `logger`/toasts, guest read-only
  UI; code splitting + prefetch; coverage-пороги/ratchet и `docs/testing.md`; D03 (SPA, без
  `entry.server.tsx`/`@react-router/serve`/`start`); удалены старые `apps/web/Dockerfile` и
  неиспользуемые ассеты; документация обновлена.
- GATE M4: внешние вызовы не блокируют shutdown и не течут тела/горутины; P4-задачи, coverage и
  документация закрыты. Vitest 101 файл / 499 тестов; coverage-пороги **95 / 88 / 94 / 96**,
  факт **95.17 / 88.16 / 94.12 / 96.12**; `go test -race -shuffle=on ./...` зелёный.

### M5. Отказ от bimg/libvips/CGO — GATE пройден

- `internal/imageproc` — pure-Go `ImageProcessor` (JPEG/PNG/GIF/WebP декод, center-crop/upscale,
  EXIF orientation, WebP-энкод `deepteams/webp v1.2.9`, лимиты 20 MiB/8192px/25M пикселей);
  `imagecache` переведён на него; `bimg` удалён из `go.mod`, CGO/libvips/pkg-config убраны из
  Makefile, Docker, CI, `scripts/doctor.sh` и документации; `AGENTS.md` без строки libvips.
- Проверки: `go mod why github.com/h2non/bimg` пуст; `CGO_ENABLED=0 make check` и полный
  `CGO_ENABLED=0 go test ./...` зелёные; статический stripped бинарник (`file`/`ldd`); Docker
  build/smoke без libvips; `make doctor` ready. Legacy `source.webp` читается без миграции.
- GATE M5: `CGO_ENABLED=0` build/tests/CI/Docker зелёные, изображения/кэш согласованы,
  libvips/pkg-config/CGO отсутствуют.
- T129 (альтернативная ветка отказа от M5) не применим: PoC принят (D07/T124), T122–T128 закрыты.

### M6. Финальная проверка и карта «после» — GATE пройден

- **T130** — финальный `make check` (локально и в версии CI Go 1.25.0), `-shuffle=on`,
  `-race -shuffle=on`, SPA build, статический бинарник, Dockerfile check, ручной SIGTERM smoke;
  аудит high-рисков B-01…B-07 и H1–H9 — закрыты; исправлены `RequestIDHook` и `PruneOrphanedImages`;
  устранён drift `api.check.go` из-за версии Go-тулчейна сборки `oapi-codegen` (пин
  `GO_TOOLCHAIN` в Makefile, перегенерация `openapi.gen.go` под Go 1.25.0).
- **T131** — архитектурная карта «после» (перенесена в [`docs/architecture.md`](architecture.md),
  таблица «было / стало»).
- **T132** — зафиксированы решения/итоги в этом документе, удалены временные артефакты
  рефакторинга, решён вопрос постоянных конвенций/скиллов/`AGENTS.md` (раздел 7).
- **T133** — финальный DoD-аудит M0–M6, проверка отсутствия временных артефактов и битых
  ссылок, чистка упоминаний удалённой временной документации; итог — в разделе 5. Проверки
  T133: `CGO_ENABLED=0 make check`, `CGO_ENABLED=0 go test -shuffle=on -count=1 ./...`,
  `go test -race -shuffle=on -count=1 ./...`, `make web.build`, статический stripped бинарник;
  CI PR #17 на пушнутом head `1f1e15c` — Go/Web SUCCESS (проверено через `gh`); сам T133 не
  пушился (запрет на push/PR-операции).
- GATE M6: все проверки и тесты зелёные (локально для T133, в CI для пушнутого head); карта
  «до/после» сохранена, isolation/security high-риски B-01…B-07 и H1–H9 закрыты, временные
  артефакты удалены.

## 3. Ключевые decision-заметки

### HTTP-контракт API (T09–T13, T69–T73)

- `api/openapi.yaml` — рукописный source of truth (OpenAPI 3.1.0), 48 paths, **68 операций**,
  64 схемы, 16 общих параметров. Go-модели и embedded-spec генерируются `oapi-codegen v2.8.2`
  (`make api.gen.go`), TS-типы — `openapi-typescript` (`make api.gen.ts`). После изменения
  `api/openapi.yaml` нужно запустить `make api.gen.go api.gen.ts` и закоммитить сгенерированные
  файлы; read-only `make api.check` ловит drift.
- Ошибки — `application/json` `{"error":"..."}` (исключения: health 503 plain text, дефолтная
  SVG картинки). Коллекции всегда `[]`, `null` — только для nullable скалярных/ссылочных полей.
  `now-playing` при `currently_playing: false` отдаёт только `{"currently_playing":false}` без
  `track`. `DELETE /listens` сохранён с `deprecated: true` до будущей major-версии.
- Валидация query/body строгая: невалидные значения → `400`; `limit` 1..500 (default 100),
  `page` с переходным alias `0→1`, `period` по whitelist, TZ с приоритетом
  `KOITO_FORCE_TZ` → query → cookie → локальная зона.
- Handlers тонкие, DTO в `internal/transport/http/dto`, ошибки через `middleware.ErrorHandler`/
  `internal/transport/http/httperr` (`ErrNotFound`→404, `ErrConflict`→409, `ErrInvalidInput`→400,
  остальное → generic 500 без `err.Error()`).
- **T77 PoC `chi-server`/`strict-server`: не внедрять.** Сгенерированный strict-сервер не
  валидирует запросы по схеме (только JSON-декод), по умолчанию пишет ошибки `text/plain`,
  привязывает path-параметры до auth (400 вместо 401 для неавторизованного запроса), буферизует
  потоковый `/export`, плохо ложится на групповые middleware/CORS/rate limit/`RequestSize` и
  дублирует DTO/модели. Оставлены рукописные chi-маршруты, DTO/`httperr`, `oapi-codegen` только
  для моделей/embedded-spec и контрактные тесты `kin-openapi`.

### Single-user alignment (D01, T66)

- `models.SingleUserID` (`1`) — фиксированный владелец инсталляции; дефолтный аккаунт создаётся
  при первом старте с этим ID; фоновые импорты пишут прослушивания с `SingleUserID`.
- Таблицы `users`, `api_keys`, `sessions`, `listens` сохраняют `user_id` и существующие миграции;
  схема не менялась. Уникальность `listens` — `(track_id, listened_at)` (глобальная история).
- Чтения каталога/статистики/топов/ленты/активности/поиска/now-playing намеренно не фильтруются
  по `user_id`; now-playing — один глобальный cache-ключ из `SingleUserID`.
- Владение сохранено, чтобы случайная вторая строка пользователя не могла читать/менять чужие
  данные: API-ключи (list/create/update/delete по `user.ID`, чужой ключ → `ErrNotFound`),
  сессии (удаление только своей), удаление прослушиваний (`DeleteListen`/`DeleteListenByID` по
  `user_id`), экспорт (`GetExportPage` фильтрует по `user_id`), Koito-импорт пишет
  `SingleUserID`.
- Контракт закреплён тестами `catalog_now_playing_test.go`, `listen_test.go`, `user_test.go`,
  `exports_test.go`, `importexport_test.go`, `engine/handlers/{apikeys,delete,export}_test.go`.

### SQLite: пул, WAL и `_txlock=immediate` (T70)

- Production `sqlite.New`: DSN с `journal_mode(WAL)`, `foreign_keys(ON)`, `busy_timeout(5000)`
  и `_txlock=immediate`; пул `MaxOpenConns(8)`/`MaxIdleConns(8)`. `NewInMemory` оставлен с
  `MaxOpenConns(1)` для именованной in-memory БД с shared-cache и изоляции тестов.
- Причина: при пуле по умолчанию и deferred-транзакциях смешанная нагрузка давала
  `SQLITE_BUSY`/`SQLITE_BUSY_SNAPSHOT` (~2757 ошибок); `MaxOpenConns(1)` ошибок не давал, но
  сериализовал чтения/записи (~2510 ops/s); `_txlock=immediate` убирает ошибки блокировок, а
  пул 8 даёт ~4078 ops/s без ошибок (локальный замер, машина шумная; важен порядок величин).
  Бенчмарк в репозитории: production-пул 8 примерно в 1.8× быстрее `MaxOpenConns(1)`.
- Тесты: `TestNewUsesWALAndBoundedPool`, `TestConcurrentReadWriteTransactions` (16 воркеров ×
  30 смешанных операций), `BenchmarkMixedWorkload`; `sqlite_load_test.go`.
- Ограничения: SQLite всё равно сериализует записи; при ожидании write-lock дольше
  `busy_timeout` возможна `SQLITE_BUSY` (retry-логика не добавлялась); замер локальный, без
  HTTP-слоя и `-race`; возврат к PostgreSQL/нескольким экземплярам вне решения.

### Формат изображений (D07, T122–T128)

- **Решение:** оставить WebP с pure-Go энкодером `github.com/deepteams/webp v1.2.9` (MIT +
  BSD-подобная лицензия libwebp, без CGO, pinned). JPEG/PNG отклонены: потребовали бы менять
  расширение/URL `/image/{uuid}/{size}.webp`, MIME, путь кэша, `BuildImageList`, OpenAPI, тесты
  и миграцию кэша; JPEG из PoC в 1.5–2.3× больше WebP.
- **Качество/скорость:** на размерах 128+ PSNR/MAE практически на уровне libvips (отклонение
  ~0.2–0.6 дБ); на 64×64 немного ниже (−0.9…−1.3 дБ) из-за фильтра `ApproxBiLinear` — приемлемо
  для миниатюры. Скорость на 640…source паритетна; на 64…300 pure-Go медленнее в 2.3–4.6×;
  файлы на 640…source меньше на 12–26%, на 64/128 крупнее на 15%/6%. Пиковый RSS процесса в
  T125 — 45.8 MB против 103.0 MB у bimg (~2.2× ниже).
- **Последствия:** формат, URL, MIME и кэш не меняются; `source.webp` от старых libvips
  инсталляций читается `golang.org/x/image/webp`, миграция/перегенерация кэша не требуется.
  Лимиты 20 MiB/8192px/25M пикселей сохранены; обрезанный JPEG с целым заголовком теперь даёт
  ошибку (libvips декодировал часть) — закреплено тестом.
- **T128 сравнение с libvips 8.19.0/bimg:** PSNR pure↔libvips 29.59/35.41/39.47/45.60 дБ для
  64/128/300/source, MAE 5.59/3.04/1.97/0.92; side-by-side 128/300 различий не видно; legacy
  `128x128.webp` отдаётся байт-в-байт, ленивая генерация из старого `source.webp` работает.
  Покрыты serving-тесты: размеры/MIME/Cache-Control/`Accept-Ranges`/`Last-Modified`/
  `Content-Length`, HEAD/304/Range 206, 404/500 JSON, SVG fallback.
- **Ограничение:** проекту `deepteams/webp` меньше года — он менее обкатан, чем libwebp; версия
  зафиксирована точно, поведение покрыто тестами Koito. Запасной вариант JPEG/PNG остаётся
  возможным, но по текущим данным не нужен.

### Frontend и сборка (D02–D04, T79–T121, T126–T128)

- Структура `routes → features → shared`; route-модули только композиция + `meta`;
  `clientLoader` только у медиа-маршрутов через `appQueryClient.ensureQueryData`; границы
  импортов проверяются `no-restricted-imports` в `apps/web/oxlint.config.ts`.
- Единый слой данных: `shared/api/client.ts` на `openapi-fetch` (`createClient`, `ApiError`,
  `unwrap`, подписка 401/403, `fetchExternalJson`), `shared/api/operations.ts`, фичевые
  `api/` на React Query `queryOptions`/`useQuery`/`useMutation`; в production нет прямого `fetch(`
  вне `client.ts`, `console.*` только через `shared/lib/logger.ts`.
- Стили: Tailwind CSS 4 + CSS-переменные, 12 тем в `shared/styles/themes.css`/`themes.ts`/
  `vars.ts`; vanilla-extract и legacy `app/themes.css` удалены; шрифты Jost + League Spartan.
- Тесты: Vitest + jsdom + RTL + MSW, coverage v8 с ratchet-порогами (95/88/94/96) и
  `reportOnFailure`; отчёт `docs/testing.md`; CI загружает артефакты `go-coverage` и
  `web-coverage`.
- Сборка/инфра: SPA `build/client` + gzip; Go-сервер раздаёт статику; Docker multi-stage
  `node → golang → debian-slim` без apt/libvips; статический stripped бинарник через
  `go build -tags netgo,osusergo` без явного `CGO_ENABLED=0` (нет cgo-зависимостей);
  `make tools` ставит custom `golangci-lint` v2.16.0 с module-плагином `commentlint`
  (`.custom-gcl.yml`, `tools/commentlint`), `lefthook` v2.3.3, `oapi-codegen` v2.8.2
  (с `GOTOOLCHAIN` из `go.mod`).

### Запрет комментариев в исходниках (R08–R15)

- В исходниках запрещены поясняющие комментарии; допускаются только обязательные
  директивы инструментов/фреймворков и генерируемые маркеры. Проверка — `make check`:
  Go проверяет локальный module-plugin golangci-lint `tools/commentlint` (линтер
  `nocomments`, `type: module` в `.golangci.yml`, входит в `make go.lint`; анализатор
  пропускает `*.gen.go`, включая `internal/api/openapi/openapi.gen.go`); web TS/TSX/JS/JSX
  проверяет локальный JS-плагин oxlint `apps/web/oxlint-plugin-no-comments.mjs` (правило
  `koito/no-comments`, `jsPlugins`, входит в `make web.lint`); CSS и SQL-миграции пока не
  линтятся (R15: удалены `scripts/check-comments.mjs` и цели `comments.check*`).
- Allow-list: Go — `//go:...`, `// +build`, `//nolint`, `//line`, `//export`,
  `// Code generated ... DO NOT EDIT.`; TS/JS — `@ts-check`/`@ts-ignore`/`@ts-expect-error`/
  `@ts-nocheck`, `/// <reference`, `oxlint-disable*`/`eslint-disable*`,
  `@vitest-environment`, `c8 ignore*`, shebang. Для CSS/SQL правило прежнее (в CSS
  комментариев не должно быть, в SQL разрешены только `-- +goose ...`), но автопроверки
  сейчас нет.
- Генерируемые файлы (`*.gen.go`, `apps/web/app/shared/api/generated/**`,
  `.react-router`) и инфраструктурные/доковые файлы (Makefile, Dockerfile, CI/YAML,
  markdown) вне области проверки. Детали и CI — в [`docs/testing.md`](testing.md).

## 4. Финальная проверка T130

- `CGO_ENABLED=0 make check` — exit 0: `go vet`, `golangci-lint` 0 issues, все Go-пакеты `ok`,
  web typecheck, oxlint 0 warnings, Vitest **101 файл / 499 тестов**, coverage
  **95.17 / 88.16 / 94.12 / 96.12** (пороги 95/88/94/96), fmt, `api.check.go` + `api.check.ts`.
- В версии CI: `GOTOOLCHAIN=go1.25.0 CGO_ENABLED=0 make check` и `go build ./...` — exit 0.
- `CGO_ENABLED=0 go test -shuffle=on -count=1 ./...` — exit 0; `go test -race -shuffle=on
  -count=1 ./...` — exit 0 (race требует CGO).
- `make web.build` — SPA `apps/web/build/client/index.html`, каталога `build/server` нет.
- Статический бинарник: `statically linked`, `stripped`, `ldd` — not a dynamic executable;
  `go list -deps` без `runtime/cgo`/`bimg`/`vips`; `go mod why github.com/h2non/bimg` пуст.
- `docker build --check .` — без предупреждений; ручной SIGTERM smoke — exit 0, graceful
  shutdown (`Shutdown successful`).
- Причина падения CI PR #16 (`Check Go API drift`): `oapi-codegen v2.8.2` сжимает embedded-spec
  байтами, зависящими от версии Go-тулчейна сборки генератора (локально 1.27.5 vs CI 1.25.0).
  Исправлено пином `GO_TOOLCHAIN` в Makefile для сборки `oapi-codegen` и перегенерацией
  `internal/api/openapi/openapi.gen.go` под Go 1.25.0; `make api.check.go` зелёный в обоих
  тулчейнах. Разработчикам со старым `./bin` нужно выполнить `make tools` (или `make setup`).
- Аудит high-рисков: backend B-01…B-07 закрыты (T14–T21, T42–T70, arch-тесты, UnitOfWork,
  пул SQLite); frontend H1–H9 закрыты (T27–T36, T54–T60, T79–T117). Дополнительно:
  `RequestIDHook` подключён к логгеру; `PruneOrphanedImages` при ошибке ассоциаций возвращает
  ошибку и не удаляет кэш.

## 5. Окончательное закрытие (T133)

- **Статус:** T132 [x], T133 [x], GATE M6 [x]; открытых задач рефакторинга и high-рисков нет.
  Сверка трекера: T99, T126, T128, T132 и T133 имеют завершённые коммиты и пройденные проверки;
  T129 не применим (альтернативная ветка M5, см. раздел 2); остальные задачи M0–M6 закрыты.
- **DoD по этапам (проверено по docs/коду/тестам):**
  - M0 — `.agents/skills` (22 скилла) + `skills-lock.json`, P0-тесты Go/Web,
    `web.test.coverage` и CI job Web; baseline зафиксирован.
  - M1 — high-риски backend B-01…B-07 закрыты, `api/openapi.yaml` покрывает 68 операций,
    единый JSON ошибок, P0 фронта исправлен; `make check` зелёный.
  - M2 — arch-тесты `engine/handlers`/`internal/application` фиксируют границы,
    `internal/application` и порты внедрены, на фронте один клиент `shared/api/client.ts` и
    React Query.
  - M3 — `UnitOfWork`/savepoints и типизированные ошибки, DTO/`httperr`, `api.check.go/.ts` в
    `make check`/CI, фичи и темы без vanilla-extract, strict TS/oxlint 0 warnings.
  - M4 — `internal/httpclient`, context-aware queue/retry, безопасные провайдеры изображений,
    coverage-пороги 95/88/94/96 (факт 95.17/88.16/94.12/96.12, 101 файл / 499 тестов), SPA build.
  - M5 — `internal/imageproc` pure-Go (D07), `bimg`/libvips/CGO отсутствуют (`go mod why` пуст,
    `CGO_ENABLED=0` deps без `runtime/cgo`), статический stripped бинарник, `go test ./...` зелёный.
  - M6 — `docs/architecture.md` содержит карту «до/после», `docs/decisions.md` — решения
    D01–D07/итоги/ограничения; временные артефакты удалены, битых ссылок нет; CI PR #17 зелёный.
- **Residual non-high ограничения:** перечислены в разделе 6; новых high-рисков и незакрытых
  задач нет.
- **Итог:** рефакторинг M0–M6 закрыт 2026-12-21; ветка `refactor/m6` готова к финальному
  push/merge ведущим (T133-субагент push/PR-операции не выполнял).

## 6. Ограничения и остаточные риски

Зафиксированные факты по итоговому коду (подробнее — раздел 7 в
[`docs/architecture.md`](architecture.md)); все пункты ниже — остаточные non-high
ограничения/наблюдения, high-риски M1/M4 закрыты:

- **Остаточное глобальное состояние:** `cfg` процессно-глобальный (`sync.Once` + `RWMutex`),
  `zerolog.TimeFieldFormat` меняется в `logger.New`, в `engine/handlers/lbz_submit_listen.go`
  остаются package-level `sfGroup` и `lbzRelaySem`. `memkv`, `images`, `logger` и goose-глобалы
  вынесены/изолированы.
- **`internal/utils → internal/mbz`:** утилитарный пакет импортирует `internal/mbz` ради
  `FlattenMbzArtistCreditNames`.
- **`engine/handlers/health.go`:** `HealthHandler` не подключён к роутеру (`/health` — замыкание
  в `engine/routes.go`), используется только тестом.
- **Multipart-лимиты:** `GET /image/...` ограничен 5 MiB; для `PATCH .../image` отдельного
  `RequestSize` middleware нет, ограничение декодирования — 20 MiB в `imageproc`; в OpenAPI
  лимит тела не обещан.
- **Single-user:** `user_id` остаётся для владения ключами/сессиями/удалением/экспортом;
  каталог/лента/статистика installation-wide; now-playing — один общий слот.
- **Фронтенд:** часть общих компонентов остаётся в `app/components/` (Sidebar, Footer,
  ErrorBoundary, PeriodControls, PeriodSelector, Popup, AllTimeStats, AddListenModal, MbzIcon);
  `@react-router/node` и `isbot` остаются в зависимостях для build-time SPA-пререндера; формы —
  локальное состояние + валидаторы (D04); обложка трека адресует `/album/{album_id}/image`.
- **Покрытие `engine.Run`:** автотеста полного `engine.Run`/startup и фоновых задач нет
  (покрытие `engine` ~50.9%); есть ручной SIGTERM smoke и тесты `NewRouter`. Остаточный риск —
  регрессия жизненного цикла без автотеста.
- **Сгенерированные файлы:** `internal/api/openapi/openapi.gen.go` и
  `apps/web/app/shared/api/generated/schema.d.ts` нельзя править вручную; `make api.gen.go`
  требует `oapi-codegen` v2.8.2, собранный тулчейном из `go.mod` (иначе diff в `api.check.go`).
- **Тестовая среда:** в jsdom не проверяется реальная отправка multipart `File` через сеть;
  `cfg.Load` процессно-глобальный, поэтому cfg-зависимые тесты не используют `t.Parallel()`.
- **Логирование application:** arch-тест запрещает `logger` в `internal/application`; ошибки
  возвращаются в transport/engine и логируются там — наблюдаемость частично ограничена.
- **SQLite:** при ожидании write-lock дольше `busy_timeout` возможна `SQLITE_BUSY` (retry не
  добавлялся).
- **Изображения:** `deepteams/webp` — молодой проект (риск снижен pin-версией и тестами);
  на 64×64 PSNR немного ниже libvips; реальный RSS/визуальный чек — в отчётах T125/T128,
  удалённых вместе с временными артефактами (доступны в git history).
- **CI:** PR #17 (`refactor/m6`) на пушнутом head `1f1e15c` имеет зелёные Go/Web (проверено
  в T133 через `gh`, 2026-12-21); T132/T133 не меняют runtime (документация/комментарии),
  локальные проверки T133 зелёные, но финальный коммит T133 не пушился (запрет на push/PR-
  операции) — push и финальный прогон CI выполняет ведущий.
- **Legacy-хелперы:** в `internal/utils` остаются `WriteError`/`WriteJSON` (в production
  заменены на `httperr`); удалённые пакеты/файлы: `internal/catalog`, `internal/importer`,
  `internal/export`, `internal/summary`, `apps/web/api`, `apps/web/app/entry.server.tsx`,
  `apps/web/app/themes.css`, `apps/web/Dockerfile`.

## 7. Постоянные конвенции, скиллы и `AGENTS.md` (T132)

- **Новые постоянные конвенции и проектные `koito-*` скиллы не добавляются.** Набор из 22
  внешних скиллов остаётся project-local в `.agents/skills` + `skills-lock.json`; это общий
  стандарт Go/React Router/React/Vitest, а не проектное правило.
- **`AGENTS.md` по умолчанию не меняется:** в нём уже зафиксировано реально нужное —
  `make help`/`make doctor`/`make setup`/`make check`, версии инструментов в `./bin`, OpenAPI
  процесс (`make api.gen.go api.gen.ts`, `make api.check`), тесты/coverage и ссылка на
  [`docs/testing.md`](testing.md), релиз по тегу, структура workspace и особенности worktree.
  Ссылок на временную документацию рефакторинга в `AGENTS.md`/README/PR template не было; в коде
  обновлены два комментария (`internal/db/sqlite/sqlite.go`, `internal/imageproc/processor.go`),
  которые ссылались на удалённые заметки.
- Если в будущем понадобится жёсткое правило или обязательный проектный скилл — это отдельное
  решение, а не автоматическое продолжение рефакторинга.
- Временные артефакты рефакторинга (трекер, план, аудиты, этапные отчёты, реестр решений)
  удалены после переноса нужного в [`docs/architecture.md`](architecture.md) и этот документ.
  `docs/testing.md` сохранён.

## 8. Итоги review fixes (R01–R15, ветка `refactor/review-fixes`)

Дата фиксации: 2026-12-22. Ветка `refactor/review-fixes` от `refactor/m6`; трекер —
[`docs/review-fixes.md`](review-fixes.md). Все пункты R01–R15 закрыты:

- **R01 (миграции):** исходная `002_unique_mbid.sql` восстановлена из `main`; миграции
  выполняются на отдельном соединении с `foreign_keys=OFF` (`migrateDBWithForeignKeysOff`),
  рантайм-пул остаётся с `foreign_keys=ON`. Тесты проверяют пошаговую историю, upgrade
  legacy v1 с сохранением данных и откат при дубликатах MBID.
- **R02 (raw fetch):** в `apps/web/oxlint.config.ts` включён `no-restricted-globals` для
  `fetch` с `checkGlobalObject: true`; ловятся `fetch(...)`, `globalThis.fetch`,
  `window.fetch`, `self.fetch`. Исключения — `app/shared/api/client.ts`, тесты/спеки и
  `test/**`; правило описано в [`docs/testing.md`](testing.md).
- **R03–R04 (frontend-границы):** удалён вводящий в заблуждение SSR-комментарий в
  `worldMap.ts`; `AppProviders` перенесён в `app/providers/AppProviders.tsx` и композирует
  `QueryClientProvider` → `ToastProvider` → `AppProvider` → `ThemeProvider`, `root.tsx`
  тонкий и сохраняет специальные экспорты React Router `Layout`/`ErrorBoundary`.
- **R05 (темы):** `themes.css` удалён; CSS для `[data-theme]` генерируется из `themes`
  (`themeKeys`/`themeVars`/`themesCss` в `shared/styles/vars.ts`) и встраивается в `<head>`
  из `Layout`, поэтому до hydration правила уже в пререндеренном HTML; покрыто тестами.
- **R06 (сборка):** явные `CGO_ENABLED=0` убраны из `Makefile`, `Dockerfile` и CI Go-job;
  статический stripped бинарник сохраняется тегами `-tags netgo,osusergo` без
  `runtime/cgo` (подробности — раздел 2, M6).
- **R07 (логирование):** архитектура зафиксирована в [`docs/logging.md`](logging.md);
  backend — `zerolog` через `internal/logger`/`engine.initLogger`, frontend — уровни/sinks
  в `shared/lib/logger.ts`; прямой `console.*` запрещён `no-console` (исключение —
  `logger.ts`) и `no-restricted-properties` для `globalThis/window/self.console`.
- **R08–R09 (комментарии):** необязательные комментарии удалены из Go/frontend/CSS/SQL
  (сохранены только обязательные директивы и маркеры); политика и allow-list описаны в
  разделе 3 и [`docs/testing.md`](testing.md); проверка входит в `make check` и CI
  (`make go.lint`/`make web.lint` для Go/web; CSS/SQL с R15 не линтятся).
- **R12 (комментарии web в oxlint):** запрет комментариев для TS/TSX/JS/JSX перенесён на
  локальный JS-плагин oxlint `apps/web/oxlint-plugin-no-comments.mjs` (`jsPlugins`,
  правило `koito/no-comments` в `apps/web/oxlint.config.ts`, входит в `make web.lint`);
  из `scripts/check-comments.mjs` удалён TypeScript-сканер и зависимость от TypeScript API,
  скрипт тогда был оставлен только для CSS/SQL (позже удалён в R15); `make check`/CI
  обновлены, поясняющие комментарии в `apps/web/vitest.config.ts` и
  `apps/web/react-router.config.ts` удалены.
- **R10 (ActivityGrid):** фильтры `month/year/artist_id/album_id/track_id` стали
  опциональными; `ActivityGrid` не отправляет `0`/незаданные значения, поэтому Home/Media
  без фильтров больше не получают `400 invalid month parameter`; покрыто тестами
  `ActivityGrid.test.tsx` и Go-тестом `query_test.go` на `?step=day&range=252`.
- **R11 (финальная проверка):** `CGO_ENABLED=0 make check` и `make check` — exit 0
  (`golangci-lint` 0 issues, `oxlint`/typecheck exit 0, Go-тесты и web typecheck зелёные,
  Vitest **102 файла / 508 тестов**, coverage **95.84 / 88.94 / 94.25 / 96.85** при порогах
  95/88/94/96); `make comments.check`, `make fmt.check`, `make api.check` — exit 0;
  `go test -race -shuffle=on -count=1 ./...` — exit 0; `make web.build` даёт SPA
  `build/client/index.html` без `build/server`; grep по `fetch(`/`globalThis.fetch`/
  `window.fetch`/`self.fetch` вне разрешённых мест пуст. Флейк `LazyInterestGraph.test.tsx`
  воспроизведён в полном прогоне (4 падения из 10: `findByText` с дефолтным таймаутом
  1000 мс не дожидался lazy-импорта `InterestGraph`/`recharts`); исправлен только тест —
  таймауты `findByText` 5000 мс и теста 10 000 мс, после чего 12/12 полных прогонов web
  прошли. PR #18 (`refactor/review-fixes`) на head `0e87cf1` (R10) имел зелёные Go/Web;
  коммит R11 не пушился — push и финальный CI выполняет ведущий.
- **R13 (комментарии Go в golangci-lint):** запрет комментариев для Go перенесён с
  `internal/commentpolicy` на локальный module-plugin golangci-lint `tools/commentlint`
  (линтер `nocomments`, `type: module` в `.golangci.yml`, allow-list директив и пропуск
  `*.gen.go`). Custom-бинарник `bin/golangci-lint` собирается `make tools` через
  `.custom-gcl.yml` и `golangci-lint custom` (клонирует golangci-lint с GitHub; нужны Go,
  git и сеть; Makefile кэширует сборку по hash плагина, CI — через `actions/cache`).
  Тест `internal/commentpolicy` и `comments.check.go` удалены, `make go.lint`/`make check`/
  CI запускают плагин, `make go.commentlint.test` — unit-тесты плагина (цель
  `comments.check` позже удалена в R15). Проверено probe-файлом (обычный комментарий —
  ошибка, директивы/generated — проходят), `make check` и `CGO_ENABLED=0 make check` — exit 0.
- **R15 (удаление CSS/SQL comment check):** удалён `scripts/check-comments.mjs`, из
  `Makefile` убраны цели `comments.check`/`comments.check.web` (`.PHONY`, `web.check`), из
  CI — шаг `Check CSS/SQL comments`. Go-комментарии проверяет `make go.lint` (module-plugin
  `nocomments`), web TS/TSX/JS/JSX — `make web.lint` (oxlint-плагин `koito/no-comments`);
  CSS/SQL пока не линтятся.

## 9. Документы

- [`docs/architecture.md`](architecture.md) — архитектурная карта «после» и таблица «было / стало».
- [`docs/testing.md`](testing.md) — команды тестов/coverage, baseline, ratchet и CI-артефакты.
- [`docs/review-fixes.md`](review-fixes.md) — трекер review fixes R01–R15.
- [`api/openapi.yaml`](../api/openapi.yaml) — source of truth HTTP-контракта.
- [`README.md`](../README.md), [`AGENTS.md`](../AGENTS.md), [`.github/pull_request_template.md`](../.github/pull_request_template.md)
  — входные инструкции и quality gates.
