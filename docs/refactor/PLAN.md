# План масштабного рефакторинга Koito

Статус: исследования завершены, ключевые решения утверждены, M0 в части скиллов выполнен.
Исходный код приложения ещё не менялся.
Дата: 2026-12-20.

Утверждённые решения:
- скиллы — project-local набор из 22 скиллов в `.agents/skills` + `skills-lock.json`
  (установлены через `npx skills add -p`); собственные `koito-*` скиллы не создаются,
  `AGENTS.md` не меняется;
- backend — **явно single-user** (не добавлять multi-user изоляцию и миграции);
- стили фронта — **Tailwind v4 + CSS-переменные**, удалить legacy `app/themes.css` и
  vanilla-extract после переноса тем;
- старт реализации — **M0: только скиллы/guardrails** (код приложения пока не трогаем).

## 0. Входные данные

| Документ | Содержание |
| --- | --- |
| [TASKS.md](TASKS.md) | Трекер задач по этапам M0–M6 (чекбоксы, зависимости, DoD) |
| [00-skills-and-guardrails.md](00-skills-and-guardrails.md) | Подобранные скиллы, способ установки, guardrails |
| [01-architecture-map-before.md](01-architecture-map-before.md) | Карта архитектуры ДО изменений (baseline) |
| [02-backend-audit.md](02-backend-audit.md) | Аудит Go: границы, нарушения, риски, этапы 0–6 |
| [03-frontend-audit.md](03-frontend-audit.md) | Аудит `apps/web`: архитектура, зависимости, oxlint, план P0–P4 |
| [04-backend-test-strategy.md](04-backend-test-strategy.md) | Тестовая стратегия Go, 21 приоритизированная задача |
| [05-openapi-plan.md](05-openapi-plan.md) | OpenAPI 3.1 + генерация Go/TS, этапы и оценка |
| [06-frontend-test-strategy.md](06-frontend-test-strategy.md) | Vitest + Testing Library + MSW, фазы покрытия |

Baseline: `make check` зелёный; Go-тесты — 21 файл (есть пакеты с 0% покрытия), фронтовых тестов нет;
oxlint — 0 errors / 54 warnings (все правила React понижены до `warn`); typecheck/oxfmt чистые.

## 1. Принятые архитектурные решения (ADR-черновик)

### D1. Backend: слоистая архитектура без «большого взрыва»

Целевые границы — **domain → application (use cases + ports) → adapters**, с тонким
**transport/http** и единственным composition root в `cmd/api`/`engine`.

- handlers не импортируют `catalog`, `db/sqlite`, `memkv`, `imagecache`, `mbz`, `summary`, `export`;
- application-сервисы владеют сценариями, транзакциями, инвалидацией кэша и внешними портами;
- адаптеры (`sqlite`, `mbz`, `images`, `imagecache`, `memkv`) реализуют порты и получают
  конфигурацию/зависимости через конструкторы, без глобальных `sync.Once`-синглтонов;
- DTO и доменные сущности разделены; ошибки типизированы, HTTP-маппинг централизован;
- миграция инкрементальная: сначала разрыв циклов `sqlite → catalog` и `importer → handlers`,
  DI/конфиг, затем выделение сервисов, затем репозитории/транзакции.

### D2. API-контракт: spec-first OpenAPI 3.1

- `api/openapi.yaml` (OpenAPI 3.1.0, рукописный source of truth) описывает все 66 операций;
- TypeScript: `openapi-typescript` (dev) + `openapi-fetch` (runtime) + React Query; сгенерированные
  файлы коммитятся, используется только через `shared/api/client.ts`;
- Go: `oapi-codegen` **v2.8.2** (не latest — v2.9.0 требует Go 1.26), сначала модели и
  контрактные тесты; `chi-server`/`strict-server` — только после PoC на одной группе;
- до/во время внедрения нормализуем контракт: JSON-ошибки `application/json` `{ "error": ... }`,
  единые статусы, пустые коллекции `[]`, явные 204/201;
- `make api.gen.*` пишут файлы, read-only `make api.check` ловит drift в CI.

### D3. Frontend: `routes → features → shared`

- route-модули только компонуют: параметры URL, выбор feature-компонентов, `meta`, при
  необходимости prefetch через `queryClient.ensureQueryData`;
- серверные данные — только React Query; API-вызовы — только через сгенерированный клиент в
  `shared/api` (прямой `fetch`, `useEffect`-загрузки и `window.location.reload()` уходят);
- предметные области `albums`, `artists`, `tracks`, `listens`, `charts`, `search`, `redirects`,
  `world-map`, `rewind`, `theme`, `auth` имеют `api/`, `components/`, `model/`, публичный `index.ts`;
- `shared/ui` — презентационные примитивы без домена, `shared/lib` — чистые утилиты;
- стили — Tailwind v4 + CSS-переменные тем из одного источника (решение по vanilla-extract
  подтвердить; целевой вариант — удалить legacy `app/themes.css` и плагин после переноса тем);
- типы — из OpenAPI и route typegen; `noUnusedLocals`/`noUnusedParameters`, запрет `any`/`Function`
  в публичных контрактах; правила oxlint из «Tech debt» переводятся в `error` после исправления.

### D4. Тестирование

- Backend: существующий стек (`testing`, testify, `httptest`, in-memory SQLite) + seams (узкие
  store-интерфейсы, инжектируемые конфиг/часы/провайдеры). Postgres/dockertest — мёртвый код,
  удалить. Начинать с P0: ownership API-ключей, middleware/auth, маршруты, export.
- Frontend: `vitest` + `jsdom` + `@testing-library/react` (+ jest-dom/user-event) + `msw`;
  отдельный `vitest.config.ts` без `reactRouter()`, `vanillaExtractPlugin()`, `resolve.tsconfigPaths`;
  покрытие «от общего к частному»: smoke boot/Home → API-слой/loaders → маршруты и пользовательские
  сценарии на MSW → компоненты с логикой → утилиты/хуки. Тяжёлый e2e (Playwright) — отдельным треком.
- Coverage-пороги вводятся после появления базового набора, затем ratchet.

### D5. Скиллы и guardrails

- Установлен проверенный набор скиллов project-local в `.agents/skills` + `skills-lock.json`
  через `npx skills add -p`: `samber/cc-skills-golang` (13 релевантных), официальные
  `remix-run/react-router`, `remix-run/agent-skills@react-router-framework-mode`,
  `sergiodxa/agent-skills@frontend-react-router-best-practices`, `vercel-labs/agent-skills`
  (react best practices + composition), `mattpocock/skills@tdd`, `anthropics/skills@frontend-design`,
  `uizze.sh@ui-taste`, `antfu/skills@vitest`.
- Собственные проектные скиллы (`koito-*`) на время рефакторинга не создаются: решения и
  границы описаны в этом плане; постоянные конвенции можно оформить отдельно после завершения.
  `AGENTS.md` не меняется; требование обязательно использовать какой-либо скилл — отдельное
  решение, если возникнет необходимость.
- Усилить линтеры/CI: oxlint tech-debt → error, запрет импортов через границы (depguard или
  архитектурный тест), `api.check`, `web.test` в `make check`/CI.

### D6. Карта архитектуры после

В конце цикла создать `07-architecture-map-after.md` с теми же разделами и диаграммами, что
`01-architecture-map-before.md`, и зафиксировать отличия/достигнутые границы.

## 2. Решения по фронтовым пакетам

### Удалить (после проверки использования)

| Пакет/файл | Причина |
| --- | --- |
| `react-is` | не используется |
| `@recharts/devtools` | не используется |
| `vite-tsconfig-paths` | не используется (`resolve.tsconfigPaths` нативен) |
| `@react-router/serve` + скрипт `start` | прод раздаёт Go; проверить доки/скрипты перед удалением |
| `apps/web/Dockerfile` | устаревший (`npm ci`, Node 20, `package-lock.json`); проверить, не используется ли внешними сборками |
| мёртвые компоненты/иконки/утилиты, `THEME_KEYS`, неиспользуемые `public/*.svg` | подтверждено аудитом; удалять отдельными коммитами |
| legacy `app/themes.css` | после переноса тем на CSS-переменные/Tailwind-токены |

### Добавить

| Пакет | Тип | Назначение |
| --- | --- | --- |
| `openapi-typescript` | dev | генерация типов из `api/openapi.yaml` |
| `openapi-fetch` | runtime | лёгкий типизированный HTTP-клиент |
| `vitest`, `@vitest/coverage-v8` | dev | тест-раннер и coverage |
| `jsdom` | dev | DOM-окружение (требует Node 24.15+ — проверить в спайке) |
| `@testing-library/react`, `@testing-library/jest-dom`, `@testing-library/user-event` | dev | компонентные/интеграционные тесты |
| `msw` | dev | моки API и внешних запросов |

Версии зафиксировать в lockfile после спайка совместимости (Vitest 5 / Vite 8 / React 19 / TS 6).

### Отложить / решить позже

- `react-hook-form` + `zod` + `@hookform/resolvers` — только если после декомпозиции форм
  локального состояния + `useMutation` не хватит (не тащить заранее);
- `clsx` + `tailwind-merge` — опционально, если появится реальная потребность в композиции классов;
- `openapi-react-query` — только если ручные `queryOptions`-обёртки станут заметно повторяться;
- Redux/Zustand/MobX — не добавлять: достаточно React Query + URL/local state + контекст темы/сессии;
- `@vanilla-extract/*` — оставить до миграции тем, затем решить (целевой вариант — удалить).

## 3. Дорожная карта

Зависимости: OpenAPI-спецификация нужна до массовой миграции фронта на типизированный клиент;
backend-рефакторинг границ и нормализация контракта идут параллельно фронтовым P0-правкам;
тесты пишутся до/вместе с исправлениями, а не после.

### M0. Guardrails и страховка (1–2 дня)

1. Установить согласованный набор скиллов project-local через `npx skills add -p`; проектные
   `koito-*` скиллы не создавать, `AGENTS.md` не менять.
2. Backend: добавить P0-тесты из `04` (ownership API-ключей, middleware/auth, routes/rate limit,
   export) — они фиксируют текущее поведение и вскрывают IDOR.
3. Frontend: спайк Vitest + jsdom + RTL + MSW, smoke-тест boot/Home; цели `make web.test`/CI.
4. Зафиксировать baseline-показатели и решения по открытым вопросам (см. раздел 5).

DoD: `make check` зелёный с новыми тестами; скиллы зафиксированы в `.agents/skills` и
`skills-lock.json`.

### M1. Критические исправления и стабилизация контракта

Backend (этапы 0–1 из `02` + тесты из `04`):
- ownership API-ключей (`DeleteApiKey` по `user_id`), cookie `Secure`/`SameSite`, LBZ relay после
  валидации/аутентификации, `return`-баги, `WriteError` → JSON, утечка `err.Error()`;
- SQLite: deadlock-риски `UpdateTrack`/`GetUserUploadedImageIDs`, атомарность сущность+алиасы;
- изображения/провайдеры: таймауты/лимиты, закрытие тел, nil/len-проверки; очередь/memkv;
- CORS/статика/path traversal.

OpenAPI (этапы 0–1 из `05`):
- матрица статусов/ошибок, нормализация `WriteError`, `api/openapi.yaml` на 66 операций.

Frontend (P0 из `03` + тестируемость из `06`):
- баги `ChartLayout`, `PeriodControls`, `ImageDropHandler`, `AppProvider`/ErrorBoundary,
  мутации в рендере, `window.location.reload()`, `RedirectsPage`;
- удаление мёртвого кода и неиспользуемых зависимостей; обёртка API с absolute URL,
  `createQueryClient`/провайдеры, `reloadPage()`, изоляция `color.js`; первые тесты API/утилит.

DoD: закрыты high-риски B из `02`; контракт ошибок единый и покрыт тестами; фронт P0 исправлен,
тестовый фундамент работает в CI.

### M2. Границы backend + типизированный клиент

Backend (этапы 2–3 из `02`):
- разорвать циклы `sqlite → catalog` и `importer → handlers`, вынести DTO/URL-логику;
- DI: конфиг/логгер/часы/провайдеры/кэш через конструкторы, убрать глобальные `sync.Once`;
- выделить application-сервисы (catalog/listens, stats, auth, images, import/export), тонкие handlers,
  централизованная инвалидация кэша.

Frontend (P1 из `03`, этапы 2–4 из `05`):
- `make api.gen.ts` + `shared/api/client.ts` + генерация типов; мигрировать `api.ts` и прямые
  `fetch` на сгенерированный клиент и React Query; удалить ручные типы/`handleJson`;
- тесты API-слоя/loader-ов, медиа-маршрутов, Rewind, поиска, настроек на MSW.

DoD: `go list` без запрещённых импортов; handlers не ходят в БД/домен напрямую; на фронте один
API-клиент и один слой серверных данных; `grep fetch(` вне `shared/api` пуст.

### M3. Данные/транзакции, HTTP-контракт, фронтовые фичи и стили

Backend (этапы 4–5 из `02`):
- узкие репозитории/UnitOfWork, транзакции, `ErrNotFound/ErrConflict`, rows/rows.Err, N+1;
- решение по мультиюзерности и приведение схемы/запросов в соответствие;
- DTO/единый error middleware/валидация query/body; OpenAPI Go-модели и контрактные тесты,
  PoC `chi-server`/`strict-server` на одной группе; `make api.check`.

Frontend (P2–P3 из `03`):
- структура `features/*` + `shared/{ui,hooks,lib}`, примитивы (Modal, Button, ConfirmButton,
  Pagination, Card, Skeleton, Combobox), дедупликация и декомпозиция god-компонентов;
- единая система стилей/тем, удаление legacy-классов и неопределённых классов, lazy-load
  тяжёлых виджетов; strict TS-флаги, oxlint tech-debt → error, границы импортов;
- расширение Vitest-покрытия (чарты, world map, redirects, админ-модалки, компоненты с логикой).

DoD: транзакции атомарны, ошибки типизированы; spec ↔ код проверяются в CI; фронт соответствует
структуре `routes → features → shared`; `oxlint` без предупреждений, `tsc` strict-флаги включены.

### M4. Внешние интеграции и фронтовая финализация

1. Backend этап 6 из `02`: единый HTTP-клиент/таймауты/retry, context-aware очередь и
   graceful shutdown, провайдеры изображений, удаление мёртвого кода/дублирования, расширение тестов.
2. Frontend P4 из `03` + фазы 3–4 из `06`: `meta` в маршрутах, обработка 401/403, логгер/тосты,
   code splitting, coverage-пороги, ревизия `@react-router/serve`/`entry.server.tsx`/Dockerfile/шрифтов,
   финальная документация.

DoD: внешние вызовы не блокируют shutdown, нет утечек тел/горутин; фронтовые P4-задачи и
документация закрыты.

### M5. Отказ от bimg/libvips/CGO (2–4 дня после PoC)

CGO нужен проекту только из-за `bimg`/libvips в `imagecache` (ресайз/кроп и WebP); SQLite на
`modernc.org/sqlite` — чистый Go. Цель — `CGO_ENABLED=0`, статический бинарник и отсутствие
`libvips-dev`/`libvips42`/`pkg-config`/`build/cgo` в сборке, CI, Docker и `doctor`.

1. Зафиксировать поведение `imagecache` тестами/бенчмарками: размеры `64/128/300/640/1000` и
   source `1200`, квадратный кроп, качество, удаление метаданных/EXIF, MIME, ошибки; сравнить
   визуально, по размеру файла и скорости.
2. PoC pure-Go процессора за интерфейсом (`ImageProcessor`): декод JPEG/PNG/GIF стандартной
   библиотекой и WebP через `golang.org/x/image/webp`, размеры через `image.DecodeConfig`,
   ресайз/кроп через `golang.org/x/image/draw` или `disintegration/imaging`/`bild`.
   - Отдельно решить кодирование WebP: проверить зрелый pure-Go энкодер; если качества/скорости
     недостаточно — осознанно перейти на JPEG/PNG.
   - При смене формата обновить зашитые `.webp` в `internal/catalog/images.go`, MIME/путь кэша в
     `imagecache`, предусмотреть миграцию/перегенерацию кэша из `source.webp` (декодируется
     `x/image/webp`) и проверить `Content-Type`/фронт.
3. После успешного PoC убрать `bimg` из `go.mod`, удалить CGO-обвязку: `CGO_ENABLED=1`/`CGO_CFLAGS`
   в Makefile, `build/cgo`, установку libvips/pkg-config в CI, Docker, `scripts/doctor.sh` и
   документации; проверить `CGO_ENABLED=0 make check`, сборку и статичность бинарника (`ldd`).
4. Добавить/обновить тесты `imagecache` и HTTP-выдачи изображений, проверить регрессию
   существующего кэша. Если PoC покажет неприемлемое качество/скорость/формат — явно
   зафиксировать отказ от этапа и оставить libvips.

DoD: `go mod why github.com/h2non/bimg` пуст; `CGO_ENABLED=0` build/test/CI зелёные; Docker,
CI и `doctor` работают без libvips; изображения всех размеров корректны (размер/MIME/визуал/
бенчмарк); миграция кэша описана и проверена.

### M6. Финальная проверка и карта «после»

1. Финальный прогон `make check` (включая `CGO_ENABLED=0`, drift-проверки и тесты);
   постоянные конвенции/скиллы и `AGENTS.md` — только по отдельному решению после завершения
   рефакторинга.
2. `07-architecture-map-after.md`: та же структура, что `01`, + таблица «было / стало».

DoD: все проверки и тесты зелёные в CI; карта «до/после» показывает достигнутые границы;
isolation/security high-риски закрыты.

## 4. Приоритеты первых практических шагов

1. **Скиллы + guardrails** (быстро, влияет на все последующие изменения).
2. **Backend P0-тесты и исправление IDOR/безопасности** (не откладывать до архитектурных этапов).
3. **Frontend test spike + P0-баги/чистка** (без новых архитектурных зависимостей).
4. **OpenAPI spec-first** (начать параллельно с M1, чтобы не блокировать фронтовой P1).
5. **Backend M2 (границы/DI/сервисы)** — после стабилизации контракта и страховки тестами.

## 5. Открытые решения (нужны до соответствующих milestone)

| # | Вопрос | Предлагаемый вариант по умолчанию | Когда нужно |
| --- | --- | --- | --- |
| 1 | Скиллы: scope установки | решено: project-local набор в `.agents/skills` + lock (22 скилла через `npx skills`) | выполнено |
| 2 | Мультиюзерность backend | уточнить: полноценная поддержка или явно single-user с чисткой лишних полей/запросов | до M3 (этап 4 backend) |
| 3 | Стили frontend | Tailwind v4 + CSS-переменные из одного источника, убрать vanilla-extract после переноса тем | до M3 |
| 4 | Шрифты | определить канонический (Inter vs Jost/League Spartan) по реальному использованию в темах | M3/M4 |
| 5 | `entry.server.tsx`/`@react-router/serve`/`start` | проверить сборку SPA и удалить лишнее, оставив только нужное для `react-router build` | M4 |
| 6 | Формы | не добавлять `react-hook-form`/`zod`, пока не станет ясно, что локального состояния мало | после P2 |
| 7 | Проверка `LoginGate`/чтения без auth | подтвердить, что публичное чтение истории — осознанное поведение | до M3 |
| 8 | API-ключи в БД | проверить/подтвердить хеширование и политику `Secure` cookie за reverse proxy | M1 |
| 9 | Формат изображений после отказа от libvips | решено (T124): оставить WebP с `github.com/deepteams/webp v1.2.9`; запасной вариант JPEG/PNG не нужен — см. [D07-image-format-decision.md](D07-image-format-decision.md) | выполнено |

## 6. Риски

- **«Большой взрыв»** — всё переписать сразу: митигируем инкрементальными PR и зелёным
  `make check` на каждом шаге.
- **Ломка API/поведения** при нормализации статусов/`null`/ошибок: фиксируем контракт тестами,
  меняем поведение осознанными PR, фронт мигрируем после появления спецификации.
- **CSS-регрессии** при удалении legacy-классов/vanilla-extract: постраничная визуальная проверка
  (Orca browser/Playwright), не менять каскад без проверки.
- **Совместимость свежих версий** (Vitest 5/Vite 8/TS 6/React 19/vanilla-extract): сначала
  короткий spike с фиксацией точных версий в lockfile.
- **Флаки тестов** из-за дат/таймеров/глобального состояния: фиксированное время, изоляция
  `QueryClient`, `t.TempDir()`, `t.Cleanup`, MSW-фикстуры.
- **Дрейф OpenAPI** — `make api.check` в CI + запрет ручного редактирования сгенерированных файлов.
- **Замена libvips на pure Go** — возможны потери скорости/качества или отсутствие зрелого
  WebP-энкодера: обязательны PoC, бенчмарки и визуальные тесты; при неудаче зафиксировать
  отказ от этапа и оставить libvips.
- **Расползание объёма** — каждый milestone имеет собственный DoD; новые фичи не смешиваются
  с рефакторингом.

## 7. Критерии завершения всего цикла

- `make check` (Go + web tests + API drift + lint/fmt/typecheck) зелёный в CI;
- backend: thin transport, application-сервисы, порты, DI, атомарные транзакции, типизированные
  ошибки; high-риски из `02` закрыты;
- API: `api/openapi.yaml` — source of truth; Go-модели/контрактные тесты и TS-клиент генерируются
  и проверяются на drift; фронт не содержит ручных API-типов и прямых `fetch`;
- frontend: структура `routes → features → shared`, единая система стилей, нет мёртвого кода и
  неиспользуемых зависимостей, `oxlint` без предупреждений, strict TS;
- тесты: backend P0/P1-матрица закрыта, frontend покрывает критические сценарии по фазам 0–4;
- CGO не требуется: сборка/тесты/CI/Docker работают с `CGO_ENABLED=0` без `bimg`, libvips,
  `pkg-config` и `build/cgo` (M5 выполнен или решение об отмене явно зафиксировано);
- `07-architecture-map-after.md` создана и сопоставлена с `01-architecture-map-before.md`.
