# Code review follow-up plan

Ветка: `refactor/review-fixes` (от `refactor/m6`). Каждая задача — один субагент,
один коммит `Rnn: ...`, проверка `make check`, затем обновление этого трекера.

- [x] **R01** — `db/migrations_sqlite/002_unique_mbid.sql`: вернуть исходную миграцию
  002 без переписывания истории; если нужна корректировка схемы/индексов — новой
  миграцией; обновить тесты миграций и зафиксировать объяснение.
  Ответ: 002 восстановлена из `main` без изменений; переписывание в T104 маскировало
  баг: `PRAGMA foreign_keys = OFF` внутри goose-транзакции — no-op, поэтому `DROP TABLE`
  при включённых FK каскадно удалял дочерние строки. Корректировка схемы/индексов не
  понадобилась. Миграции теперь идут на отдельном соединении с `foreign_keys=OFF`
  (`migrateDBWithForeignKeysOff`), рантайм-пул остаётся с `foreign_keys=ON`; тесты
  проверяют пошаговую историю, upgrade legacy v1 с сохранением данных и откат при
  дубликатах MBID.
- [x] **R02** — `apps/web/app/shared/api/client.ts`: добавить линтер-правило, которое
  запрещает сырой `fetch` вне `shared/api/client.ts` (с явными исключениями для
  клиента/тестов/инфраструктуры), проверить срабатывание и обновить конфиг/доки.
  Ответ: в `apps/web/oxlint.config.ts` добавлено `eslint/no-restricted-globals`
  (`fetch`, `checkGlobalObject: true`), которое ловит `fetch(...)`, `globalThis.fetch`,
  `window.fetch` и `self.fetch` в коде приложения. Исключения: `app/shared/api/client.ts`,
  `**/*.test.{ts,tsx}`, `**/*.spec.{ts,tsx}`, `test/**/*.{ts,tsx}`. Проверено временным
  probe-файлом; описание — в `docs/testing.md`.
- [x] **R03** — `color.ts:25` (git blame: кто добавил `easedFadeGradient`/комментарий) и
  `worldMap.ts:42`: зафиксировать ответ по происхождению строки; убрать бесполезный
  комментарий или добавить тест, если поведение действительно важно.
  Ответ: `color.ts:25` и `easedFadeGradient` добавлены нами в T81 (`11db83e`), но это
  дословное вынесение inline-градиента с тем же комментарием из оригинальных
  `TopAlbumsCard`/`TopArtistsCard`/`SearchResultItem` (Gabe Farrell: `57d9033`,
  `655256d`; итоговые stops — `be92c4e`). В `worldMap.ts` комментарий про SSR удалён:
  приложение SPA-only (`ssr: false`), а модульный кэш делает функцию не строго чистой;
  поведение не менялось.
- [x] **R04** — `root.tsx`/`AppProviders`: `ThemeProvider` включить в единую композицию
  глобальных провайдеров, `root.tsx` оставить тонким (лейаут/роутинг); проверить
  специальные экспорты `Layout` и `ErrorBoundary` (используются ли React Router),
  убрать лишние реэкспорты/поправить импорты с сохранением поведения.
  Ответ: `AppProviders` перенесён в `app/providers/AppProviders.tsx` и теперь
  композирует `QueryClientProvider` (с опциональным `queryClient`) → `ToastProvider`
  → `AppProvider` → `ThemeProvider`; из `root.tsx`, `ErrorBoundary`, `test/render.tsx`
  и тестов убраны ручные обёртки `ThemeProvider`. `Layout` и `ErrorBoundary` в
  `root.tsx` — специальные экспорты root route React Router 7, они используются
  фреймворком и оставлены; подробности ниже.
- [x] **R05** — `shared/styles/themes.ts` ↔ `themes.css`: убрать дублирование цветов,
  сделать единый источник истины для тем (с сохранением начальной темы до hydration и
  кастомных тем), обновить тесты.
  Ответ: `themes.css` удалён; CSS для `[data-theme="..."]` генерируется из `themes`
  через `themeKeys`/`themeVars` в `shared/styles/vars.ts` (`themesCss`) и встраивается
  в `<head>` из `Layout` (`root.tsx`), поэтому правила есть уже в пререндеренном
  `index.html` до hydration; inline-скрипт `bgcolor` и custom-тема не менялись.
  Sync-тест заменён тестом генерации CSS, `root.test.tsx` проверяет наличие стилей в
  `<head>`.
- [x] **R06** — `Makefile` (и связанные Docker/CI): убрать лишние явные `CGO_ENABLED`
  директивы, проверить сборку/тесты/Docker и зафиксировать результат.
  Ответ: убраны `CGO_ENABLED=0` из `go.build` (`Makefile`), `Dockerfile`
  (`ENV CGO_ENABLED=0`) и job Go в `.github/workflows/ci.yml`. Cgo-зависимостей больше нет,
  но при `CGO_ENABLED=1` стандартные `net`/`os/user` дают динамическую линковку, поэтому
  для сохранения статического stripped бинарника в `go.build` и `Dockerfile` добавлены
  теги `-tags netgo,osusergo`. В `docs/decisions.md` обновлено текущее описание сборки;
  исторические записи M5/T130/T133 оставлены как хронология. Проверено: обычный `make check`
  и `CGO_ENABLED=0 make check` зелёные (102 файла / 503 теста, coverage
  95.34/88.21/94.25/96.3), `make build` даёт `statically linked`, `stripped`,
  `ldd` — not a dynamic executable, `go list -deps -tags netgo,osusergo ./cmd/api/main.go`
  без `runtime/cgo`; `docker build` и smoke (`/health` 200, `/` 200, SIGTERM shutdown
  successful) прошли, бинарник в образе статический.
- [x] **R07** — логирование: описать архитектуру логирования, проверить запрет
  `console.*` правилом линтера и где/куда пишутся логи; при пробелах — закрыть.
  Ответ: архитектура зафиксирована в [`docs/logging.md`](logging.md). Backend —
  `zerolog` через `internal/logger`/`engine.initLogger`, вывод в `stdout` (JSON при
  `KOITO_ENABLE_STRUCTURED_LOGGING=true`, иначе `ConsoleWriter`), уровень
  `KOITO_LOG_LEVEL`, request-scoped логгер с `X-Request-ID` и access-log в
  `engine/middleware`; `internal/application` логгер не импортирует (arch-тест), ошибки
  логируются transport/engine. Frontend — `shared/lib/logger.ts`: уровни
  debug/info/warn/error, `Set` sinks, `defaultSink` в консоль (`[koito] `; в dev все
  уровни, в prod только warn/error, в test молчание), `addLogSink` для своих sinks.
  `no-console: error` запрещает прямой `console.*` везде кроме `logger.ts` (проверено
  probe-файлом: ловятся `console.debug/info/warn/error` и `console[...]`); добавлен
  `no-restricted-properties` против `globalThis.console`/`window.console`/`self.console`,
  добавлены тесты `defaultSink` в test/dev/production.
- [x] **R08** — комментарии: собрать/классифицировать все комментарии в коде,
  удалить необязательные (оставив обязательные директивы/генерируемые маркеры),
  зафиксировать политику.
  Ответ: инвентарь до удаления (область — Go `*.go` без
  `internal/api/openapi/openapi.gen.go`, frontend `apps/web/app` + `apps/web/test`
  без `generated`/`.react-router`, CSS и SQL-миграции; 167 изменённых файлов):
  - Go: 847 комментариев-строк в 136 файлах — 474 doc-комментария, 339 отдельных
    объясняющих, 31 inline/trailing, 3 директивы (`//go:embed *.sql`,
    `//nolint:staticcheck`, `//nolint:misspell`), 0 TODO/FIXME; среди объясняющих —
    закомментированная функция в `catalog_helpers_test.go`.
  - Frontend: 68 комментариев в 27 файлах — 47 line, 15 JSDoc, 6 block (4 из них
    JSX `{/* ... */}`), директив нет.
  - CSS: 6 block-комментариев в 2 файлах (`apps/docs/src/styles/global.css` — 4
    пояснения; `apps/web/app/app.css` — закомментированное правило `a:hover` и
    inline-пояснение у `position: relative`).
  - SQL-миграции: 55 строк `--`-комментариев в `001`–`005`, из них 13 директив
    `-- +goose` (Up/Down/StatementBegin/StatementEnd) и 42 поясняющих.
  Удалено 960 необязательных комментариев: Go — 844 (включая doc-комментарии и
  пояснения у `nolint`), frontend — 68, CSS — 6, SQL — 42; Go переформатирован
  `gofmt`, frontend — `oxfmt`. Сохранены только обязательные директивы: в Go —
  `//go:embed *.sql` в `db/migrations_sqlite/migrations.go`, `//nolint:staticcheck`
  в `engine/openapi_contract_test.go` и `//nolint:misspell` в
  `internal/transport/http/query/query.go` (у `nolint` убраны пояснения после `//`,
  линтер и embed работают); в SQL — 13 строк `-- +goose ...` в пяти миграциях; в
  frontend/CSS директив не было. Строковые литералы, в том числе inline-JS
  `// Ignore storage errors...` внутри `<script>` в `root.tsx`, не изменялись.
  Генерируемые файлы (`openapi.gen.go`, `apps/web/app/shared/api/generated/**`,
  `.react-router`) и инфраструктурные/доковые файлы (Makefile с `##`, Dockerfile,
  CI/YAML, `docs.md`, конфиги вне `apps/web/app` и `apps/web/test`) не трогались.
  Политика: комментарии в исходниках запрещены; допускаются только обязательные
  директивы инструментов/фреймворков и генерируемые маркеры; автоматическая
  проверка — в R09. Проверка: `CGO_ENABLED=0 make check` зелёная (go vet,
  golangci-lint `0 issues`, все Go-тесты, typecheck, oxlint, Vitest 102 файла /
  506 тестов, coverage 95.84/88.91/94.25/96.85, fmt-check Go/web, api.check).
- [x] **R09** — добавить автоматическую проверку запрета комментариев (с исключениями
  для обязательных директив/генерируемых файлов) в `make check`/CI и документацию.
  Ответ: добавлена цель `make comments.check` (`comments.check.go` + `comments.check.web`),
  включена в `make check`, `go.check` и `web.check`; CI job Go запускает
  `make comments.check.go`, Web — `make comments.check.web`. Go-проверка — тест
  `internal/commentpolicy` (`go/parser` по всем `*.go`, кроме
  `internal/api/openapi/openapi.gen.go`), allow-list: `//go:...`, `// +build`, `//nolint`,
  `//line `, `//export `, `// Code generated ... DO NOT EDIT.`. Web/SQL/CSS —
  `scripts/check-comments.mjs`: TypeScript compiler API для TS/TSX/JS/JSX в `apps/web/app` и
  `apps/web/test` (исключены `app/shared/api/generated`, `.react-router`), CSS-сканер для
  `apps/web/app`, `apps/web/test`, `apps/docs/src` и SQL-сканер для `db/migrations_sqlite`.
  Allow-list TS/JS: `@ts-check`, `@ts-ignore`, `@ts-expect-error`, `@ts-nocheck`,
  `/// <reference ...>`, `oxlint-disable*`, `eslint-disable*`, `@vitest-environment`,
  `c8 ignore*`, shebang; SQL — только `-- +goose ...`; CSS — ничего. Строки, template-литералы
  и JSX-текст комментариями не считаются. Временными probe-файлами проверено: запрещённые
  комментарии Go/TSX/CSS/SQL ловятся (exit 1), разрешённые директивы, shebang, goose и
  generated-файлы проходят (exit 0); probe удалены. Политика и команды описаны в
  `docs/testing.md` и `docs/decisions.md`. Проверка: `CGO_ENABLED=0 make check` зелёная
  (go vet, golangci-lint 0 issues, Go-тесты, typecheck, oxlint, Vitest 102 файла / 506 тестов,
  coverage 95.84/88.91/94.25/96.85, fmt-check, api.check), `make comments.check`,
  `pnpm --filter @koito/web lint/typecheck/test`, `.github/workflows/ci.yml` — валидный YAML.
- [x] **R10** — баг `ACTIVITY` → `Error: invalid month parameter`: `ActivityGrid`
  отправляет `month=0/year=0/artist_id=0/album_id=0/track_id=0` на Home/Media без
  фильтров, а backend с T69 отклоняет нулевые значения; не отправлять незаданные
  фильтры и покрыть тестом.
  Ответ: `ActivityGrid` больше не подставляет `0` по умолчанию, а `ListenActivityQuery`
  сделал фильтры опциональными; в query попадают только заданные ненулевые
  `month/year/artist_id/album_id/track_id` (при `0`/`undefined` ключи не добавляются),
  `step`/`range` отправляются как раньше. Причина бага: дефолты `= 0` в пропсах
  `ActivityGrid` всегда сериализовались в URL, а backend с T69 требует `month` 1..12,
  `year >= 1` и ID `> 0`, поэтому Home/Media/ThemeHelper без фильтров получали 400
  `invalid month parameter`. Тесты `ActivityGrid.test.tsx` проверяют отсутствие нулевых
  фильтров для `<ActivityGrid />` и явных нулей, а также сохраняют кейс с явными
  фильтрами; в `query_test.go` добавлен Go-тест на разбор реального запроса фронтенда
  `?step=day&range=252`.
- [x] **R11** — финальная проверка review-доработок, обновить `docs/decisions.md` и
  `docs/review-fixes.md`, проверить CI/PR.
  Ответ: `CGO_ENABLED=0 make check` и `make check` — exit 0 (`golangci-lint` 0 issues,
  `oxlint`/typecheck exit 0, Go-тесты зелёные, Vitest **102 файла / 508 тестов**, coverage
  **95.84 / 88.94 / 94.25 / 96.85** при порогах 95/88/94/96); `make comments.check`,
  `make fmt.check`, `make api.check` — exit 0; `go test -race -shuffle=on -count=1 ./...` —
  exit 0; `make web.build` — SPA `build/client/index.html`, `build/server` отсутствует;
  grep по сырому `fetch(`/`globalThis.fetch`/`window.fetch`/`self.fetch` вне разрешённых
  мест пуст. Флейк `LazyInterestGraph.test.tsx` подтверждён в полном web-прогоне (4/10
  падений: `findByText` с дефолтным таймаутом 1000 мс не дожидался lazy-импорта
  `InterestGraph`/`recharts`); исправлен только тест (таймауты `findByText` 5000 мс и теста
  10 000 мс), после чего 12/12 полных прогонов web прошли. PR #18 на head `0e87cf1` (R10)
  имел зелёные Go/Web; итоги зафиксированы в [`docs/decisions.md`](decisions.md) (раздел 8),
  коммит R11 не пушился — push и финальный CI выполняет ведущий.
- [x] **R12** — перенести запрет комментариев для web с `scripts/check-comments.mjs` на
  JS-плагин oxlint (`jsPlugins`, кастомное правило с allow-list директив), удалить
  дублирующую проверку/скрипт и обновить docs/CI.
  Ответ: добавлен локальный JS-плагин `apps/web/oxlint-plugin-no-comments.mjs` (meta
  `koito`, правило `no-comments`) и подключён через
  `jsPlugins: ["./oxlint-plugin-no-comments.mjs"]` с правилом
  `koito/no-comments: "error"` в `apps/web/oxlint.config.ts`. Правило через
  `context.sourceCode.getAllComments()` сообщает о любом комментарии (`//`, `/* */`,
  trailing, JSX `{/* */}`), кроме allow-list директив: `@ts-check`, `@ts-ignore`,
  `@ts-expect-error`, `@ts-nocheck`, `/// <reference ...>`, `oxlint-disable*`,
  `eslint-disable*`, `@vitest-environment`, `c8 ignore*`, shebang;
  `app/shared/api/generated` и `.react-router` уже в `ignorePatterns`. Probe-файлами
  проверено: 4 запрещённых комментария (line/block/trailing/JSX) дают 4 error, все
  разрешённые директивы, shebang и комментарий в generated-файле проходят; probe удалены.
  Из `scripts/check-comments.mjs` удалён TypeScript-сканер и зависимость от TS API; скрипт
  оставлен только для CSS и SQL, т.к. oxlint не парсит эти языки (`comments.check.web` —
  CSS/SQL; TS/TSX/JS/JSX проверяются в `make web.lint`/CI Lint; скрипт и цель позже удалены
  в R15). В CI шаг Web переименован
  в `Check CSS/SQL comments`; `make web.check` и `docs/testing.md`/`docs/decisions.md`
  обновлены. Удалены поясняющие комментарии из `apps/web/vitest.config.ts` и
  `apps/web/react-router.config.ts`, раз oxlint линтует и конфиги. Проверка:
  `pnpm --filter @koito/web lint` — 0 errors/0 warnings, `typecheck`, `test` (102 файла /
  508 тестов), `fmt:check`, `build` и `CGO_ENABLED=0 make check` (golangci-lint 0 issues,
  Go-тесты, комментарии Go/CSS/SQL, coverage 95.84/88.94/94.25/96.85, fmt, api.check) —
  зелёные; `ci.yml` — валидный YAML.
- [x] **R13** — перенести запрет комментариев для Go с теста `internal/commentpolicy` на
  кастомный module-plugin golangci-lint (`golangci-lint custom` + `.custom-gcl.yml` +
  локальный модуль плагина), включить линтер в `.golangci.yml`, обновить `make tools`/CI/доки
  и удалить дублирующий тест.
  Ответ: добавлен локальный Go-модуль `tools/commentlint` (`github.com/gabehf/koito/tools/commentlint`)
  с плагином `nocomments` (`register.Plugin("nocomments", New)`, `LinterPlugin`,
  `analysis.Analyzer`, `LoadModeSyntax`); анализатор репортит любые комментарии в AST, кроме
  allow-list (`//go:...`, `// +build`, `//nolint`, `//line `, `//export `,
  `// Code generated ... DO NOT EDIT.`), и пропускает файлы `*.gen.go` (включая
  `internal/api/openapi/openapi.gen.go`). В `.custom-gcl.yml` — `version: v2.16.0`,
  `name: golangci-lint`, `destination: ./bin`, локальный `path: ./tools/commentlint`;
  в `.golangci.yml` добавлены `linters.enable: nocomments` и
  `linters.settings.custom.nocomments` (`type: module`, `description`). `make tools`
  ставит базовый `golangci-lint` во временный `GOBIN`, запускает `golangci-lint custom
  --version ... --destination ./bin` и кэширует сборку по `cksum` `.custom-gcl.yml` и
  исходников плагина в `bin/.golangci-lint.hash`; `tools.check` проверяет, что бинарник
  собран как `custom-gcl`; `scripts/doctor.sh` — что у `bin/golangci-lint` есть плагин.
  Удалены `internal/commentpolicy/commentpolicy_test.go` и цель `comments.check.go`;
  `comments.check` оставлен алиасом `comments.check.web` (CSS/SQL; удалён в R15),
  Go-комментарии теперь проверяются в `make go.lint` (`go.check`/`make check`/CI), добавлена цель
  `make go.commentlint.test` (`cd tools/commentlint && go test ./...`) в `go.check` и CI;
  CI кэширует `bin/golangci-lint` + `.golangci-lint.hash` через `actions/cache` по ключу из
  `.custom-gcl.yml`, `tools/commentlint/**` и `Makefile`, шаг `Check comments` удалён,
  добавлен `Test commentlint plugin`. Probe-файлом проверено: обычный комментарий даёт
  `comment is not allowed ... (nocomments)` (exit 1), директивы и `*.gen.go` — `0 issues`
  (exit 0); probe удалены. Проверено: `make tools` (custom-сборка и повторный запуск из
  кэша), `go vet ./...`, `make go.lint` (0 issues), `make go.commentlint.test` (включая
  `-race`), `make go.fmt.check`, `make comments.check`, `make check` и
  `CGO_ENABLED=0 make check` (Go-тесты, web 102 файла / 508 тестов, coverage
  95.84/88.94/94.25/96.85), `scripts/doctor.sh` — exit 0; `.github/workflows/ci.yml` —
  валидный YAML. Особенности: `make tools` требует
  git и сеть (клонирует golangci-lint с GitHub) и при изменении `.custom-gcl.yml`/плагина
  пересобирает custom-бинарник; повторный запуск без изменений использует hash-кэш.
- [x] **R14** — финальная проверка linter-решения комментариев (oxlint + golangci-lint),
  обновить трекер/decision-доки, push/CI PR #18.
  Ответ: `pnpm --filter @koito/web lint` (0 errors/0 warnings) и `make go.lint` (custom
  `golangci-lint` с модулем `tools/commentlint`, 0 issues) проверяют запрет комментариев;
  probe-файлы подтвердили ошибки на обычных комментариях и прохождение директив/
  сгенерированных файлов. `make tools` собирает custom-бинарник (хэш-кэш), CI PR #18
  зелёный (Go/Web pass). `docs/decisions.md` обновлён; `docs/architecture.md` не трогался.
- [x] **R15** — удалить `scripts/check-comments.mjs` и убрать его из сборки/CI/доков;
  CSS и SQL пока не линтятся (единичные случаи).
  Ответ: удалён `scripts/check-comments.mjs`; из `Makefile` убраны цели
  `comments.check`/`comments.check.web` (`.PHONY`, `web.check`, help), из
  `.github/workflows/ci.yml` — шаг `Check CSS/SQL comments`. Обновлены
  `docs/testing.md` и `docs/decisions.md`; `docs/architecture.md` не трогался.
  Go-комментарии проверяются линтером golangci-lint (module-plugin `nocomments` в
  `make go.lint`), TS/TSX/JS/JSX — oxlint (плагин `koito/no-comments` в `make web.lint`);
  CSS/SQL пока не линтятся. Проверка: `pnpm --filter @koito/web lint` — exit 0,
  `CGO_ENABLED=0 make check` — exit 0 (golangci-lint 0 issues, Go-тесты, typecheck, oxlint,
  Vitest 102 файла / 508 тестов, coverage 95.84/88.94/94.25/96.85, fmt-check, api.check),
  `.github/workflows/ci.yml` — валидный YAML; grep по `check-comments`/`comments.check`
  вне исторических записей в `docs/review-fixes.md`/`docs/decisions.md` пуст.

## Ответы на вопросы ревью (будут заполнены в R03/R07)

- `color.ts:25` — комментарий `// Eased with https://larsenwork.com/easing-gradients/` и
  `easedFadeGradient` в `apps/web/app/shared/lib/color.ts` добавлены нами в T81
  (`11db83e`, 2026-12-21, Vladimir Ivakhno), но не придуманы: это вынесение без изменения
  содержимого inline-градиента с тем же комментарием из `TopAlbumsCard.tsx`,
  `TopArtistsCard.tsx` и `SearchResultItem.tsx`, которые существовали до T81
  (`11db83e^`) с этим кодом. В оригинальном Koito (Gabe Farrell) комментарий и
  eased-градиент добавлены в `57d9033` (2026-05-21, `chore: ui tweaks and fixes (#280)`)
  и `655256d` (2026-05-25, `fix: ui tweaks`), а актуальные stops
  (`99%, transparent) 5%` … `transparent 65%`) — в `be92c4e` (2026-06-18,
  `fix: text wrapping, text shadow, alter gradient (#313)`). Происхождение —
  оригинальный Koito; наш вклад только в дедупликации (в исходниках комментарий был с
  маленькой буквы `eased`, в `color.ts` — `Eased`).
- `worldMap.ts:42` — комментарий `// Чистая функция: ... безопасна при SSR` добавлен нами
  в `4c2aa97`, в R03 удалён. Фронтенд работает в SPA-режиме (`ssr: false`, D03),
  SSR-контракта нет; к тому же модульный кэш `cachedCountries` не делает функцию строго
  чистой. Поведение `getMapCountries` не менялось, отдельный тест не нужен.
- `AppProvider.tsx:32` / `root.tsx:72` (R04) — `AppProvider` даёт данные приложения
  (`user`, `defaultTheme`, `firstActivity`, ...), а `AppProviders` — единая точка
  композиции глобальных провайдеров. Раньше `ThemeProvider` стоял в `root.tsx`, потому
  что `shared` не может импортировать `features` (`oxlint.config.ts`,
  `no-restricted-imports` для `app/shared/**`), а `ThemeProvider` живёт в
  `features/theme`. В R04 `AppProviders` перенесён на верхний уровень
  `app/providers/AppProviders.tsx` и включил `ThemeProvider` в композицию:
  `QueryClientProvider` → `ToastProvider` → `AppProvider` → `ThemeProvider`.
  Возможность передать `queryClient` сохранена. `root.tsx` теперь отвечает только за
  HTML-shell (`Layout`), `meta`/`links`, `AppProviders` + вёрстку
  (`Sidebar`/`Outlet`/`Footer`), `HydrateFallback` и `ErrorBoundary`. Тест
  `AppProviders.test.tsx` проверяет и переданный `queryClient`, и наличие theme context.
- `root.tsx:30` (`Layout`, R04) — `Layout` не импортируется в исходниках, но это не
  мёртвый код, а специальный root-only экспорт route module в React Router framework
  mode: в установленном `react-router@7.18.8` тип `RouteModule.Layout?: LayoutComponent`
  (`node_modules/react-router/dist/development/data-DNyB6ouY.d.ts`) описан как
  «Optional, root-only `<Route Layout>` component to wrap the root content in...
  document shell shared by the Component, HydrateFallback, and ErrorBoundary».
  В рантайме `getRouteComponents`
  (`node_modules/react-router/dist/development/chunk-RDDDY3DX.mjs:9162-9171`) при
  `route.id === "root" && routeModule.Layout` оборачивает `Component`,
  `ErrorBoundary` и `HydrateFallback` в `routeModule.Layout`; без экспорта React Router
  использует свой fallback `<html>` shell (`BoundaryShell`). `@react-router/dev` также
  перечисляет `"Layout"` в `CLIENT_ROUTE_EXPORTS`
  (`node_modules/@react-router/dev/dist/vite.js`). Экспорт оставлен; тест
  `app/root.test.tsx` фиксирует наличие `Layout` и `ErrorBoundary` в root module и
  HTML-shell у `Layout`.
- `root.tsx:89` (`ErrorBoundary`, R04) — строка `export { ErrorBoundary } from
  "./components/ErrorBoundary"` — не лишний реэкспорт для тестов, а специальный экспорт
  root route. React Router определяет его статически (`hasErrorBoundary:
  sourceExports.includes("ErrorBoundary")` в
  `node_modules/@react-router/dev/dist/vite.js`) и без него отрендерит
  `RemixRootDefaultErrorBoundary` вместо нашего UI. `test/integration/errorBoundary.test.tsx`
  импортирует компонент напрямую через `createRoutesStub`, поэтому проверяет компонент,
  но не факт подключения root route; теперь это покрывает `app/root.test.tsx`.
  Компонент оставлен в `app/components/ErrorBoundary.tsx`: перенос в `shared/ui`
  нарушил бы lint-границу (`shared` не может импортировать `features/theme`). Сам
  компонент теперь использует общий `AppProviders` без ручной обёртки `ThemeProvider`.
  Реэкспорт из `root.tsx` удалять нельзя.
- Логирование (`apps/web/app/shared/lib/logger.ts`, `internal/logger`, R07) — на
  frontend логирование централизовано в `apps/web/app/shared/lib/logger.ts`: уровни
  `debug | info | warn | error`, запись `{ level, message, error? }` и `Set` sinks
  (`addLogSink` возвращает отписку; ошибки sink подавляются). Встроенный `defaultSink`
  пишет в браузерную консоль с префиксом `[koito] ` через
  `console.debug/info/warn/error`: в test-режиме молчит, в dev выводит все уровни, в
  production — только `warn`/`error`; своего удалённого sink нет. Сейчас `logger`
  используется в `shared/providers/AppProvider.tsx` (warn по ошибкам сессии/API).
  Прямые `console.*` запрещены правилом oxlint `no-console: "error"` (проверено:
  ловятся `console.debug/info/warn/error` и `console[...]`); единственный override —
  `app/shared/lib/logger.ts`. Дополнительно `no-restricted-properties` запрещает
  `globalThis.console`/`window.console`/`self.console`; в `apps/web/app` других
  `console.*`/`print` нет. На backend логирование централизовано через `zerolog`:
  `engine.initLogger` создаёт логгер через `internal/logger.New(cfg.LogLevel())`
  (уровень из `KOITO_LOG_LEVEL`: debug/info/warn/error/fatal), подключает
  `middleware.RequestIDHook` и пишет в `w` = `os.Stdout` из `cmd/api/main.go` —
  структурированный JSON при `KOITO_ENABLE_STRUCTURED_LOGGING=true`, иначе
  `zerolog.ConsoleWriter` (RFC3339, цветной префикс). Файловых sink/ротации нет; в
  Docker логи идут в stdout контейнера. `WithRequestID` кладёт 8-символьный ID в
  `X-Request-ID` и контекст, `middleware.Logger` создаёт request-scoped логгер с
  `request_id` и query-параметрами (кроме ключей с `password`), пишет access-log
  (`/apis/*` — info, остальное — debug) и ловит паники с логированием stack + JSON 500.
  Логгер из контекста (`logger.FromContext`/`Inject`/`NewContext`) используют
  `engine/engine.go`, `engine/middleware`, `engine/handlers`,
  `internal/transport/http/query`, `internal/images`, `internal/mbz`; фоновые задачи
  старта получают `NewContext(l)`. `internal/application` логгер не импортирует
  (arch-тест) — ошибки возвращаются в transport/engine и логируются там, поэтому
  наблюдаемость внутри сервисов ограничена. Подробнее — `docs/logging.md`.
