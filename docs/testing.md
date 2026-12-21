# Тесты и coverage

Актуальные команды для локальной проверки и CI. Все проверки read-only, исходники меняют
только явные fix-цели (`make fix`).

## Быстрый старт

```bash
make setup
make check   # Go + web тесты с coverage-порогами + fmt + API drift
```

Веб-проверки по отдельности:

```bash
make web.typecheck       # react-router typegen + tsc
make web.lint            # oxlint, включая запрет комментариев в TS/TSX/JS/JSX
make web.fmt.check       # oxfmt --check
make web.test            # vitest run, без coverage (быстро)
make web.test.coverage   # vitest run --coverage + проверка порогов
make web.check           # CSS/SQL comments + typecheck + lint + test:coverage
```

Прямые pnpm-эквиваленты — в `apps/web/package.json`: `dev`, `test`, `test:watch`,
`test:coverage`, `typecheck`, `lint`, `fmt:check`, `build`. Отдельного Node-сервера (`start`)
нет: Go-сервер раздаёт собранный `apps/web/build/client`.

Go-проверки: `make go.check` (vet, lint, plugin tests, test), `make go.test` (можно сузить через
`GO_PKG=./pkg` / `GO_RUN=TestName`).

## Линтер и запрет сырого fetch

`apps/web/oxlint.config.ts` запрещает глобальный `fetch` (включая `globalThis.fetch`,
`window.fetch` и `self.fetch`) через `eslint/no-restricted-globals`. В приложении
используйте `shared/api/client.ts` и операции фич. Исключения: сам клиент
(`app/shared/api/client.ts`), тесты (`*.test.*`, `*.spec.*`) и тестовая инфраструктура
(`test/**`).

## Запрет комментариев

Поясняющие комментарии в исходниках запрещены (R08); допускаются только обязательные
директивы инструментов/фреймворков и генерируемые маркеры. Для Go проверка встроена в
`make go.lint` (и `make check`), для web — в `make web.lint`; CSS/SQL проверяются отдельно:

```bash
make go.lint             # golangci-lint, включая module-plugin nocomments (Go)
make comments.check      # только CSS/SQL (алиас comments.check.web)
make comments.check.web  # только CSS/SQL (TS/JS проверяет make web.lint)
```

- **Go** — локальный module-plugin golangci-lint `tools/commentlint` (линтер `nocomments`,
  `type: module` в `.golangci.yml`). Custom-бинарник `./bin/golangci-lint` собирается
  `make tools` через `.custom-gcl.yml`: `golangci-lint custom` клонирует свой репозиторий
  с GitHub, добавляет локальный модуль плагина через `replace` и пересобирает бинарник
  (нужны Go, git и сеть). Анализатор обходит AST комментариев всех `*.go`, кроме
  `*.gen.go` (включая `internal/api/openapi/openapi.gen.go`). Разрешены `//go:...`,
  `// +build`, `//nolint`, `//line `, `//export ` и
  `// Code generated ... DO NOT EDIT.`. Unit-тесты плагина — `make go.commentlint.test`
  (`cd tools/commentlint && go test ./...`).
- **Web TS/TSX/JS/JSX** — локальный JS-плагин oxlint
  `apps/web/oxlint-plugin-no-comments.mjs` (правило `koito/no-comments`, уровень `error`),
  подключённый через `jsPlugins` в `apps/web/oxlint.config.ts` и входящий в `make web.lint`
  (и `make check`/CI). Правило через `context.sourceCode.getAllComments()` сообщает о любом
  комментарии (`//`, `/* */`, trailing и JSX `{/* */}`) в файлах, которые линтует oxlint;
  `ignorePatterns` исключают `build`, `.react-router`, `node_modules`, `public` и
  `app/shared/api/generated`. Разрешены директивы `@ts-check`, `@ts-ignore`,
  `@ts-expect-error`, `@ts-nocheck`, `/// <reference ...>`, `oxlint-disable*`,
  `eslint-disable*`, `@vitest-environment`, `c8 ignore*` и shebang. Строковые литералы,
  шаблоны и JSX-текст комментариями не считаются.
- **CSS/SQL** (`scripts/check-comments.mjs`): скрипт оставлен только для CSS
  (`apps/web/app`, `apps/web/test`, `apps/docs/src`) и SQL (`db/migrations_sqlite`), потому
  что oxlint их не парсит. В CSS комментариев быть не должно; в SQL разрешены только
  `-- +goose ...`.
- Генерируемые файлы, `docs`/markdown и инфраструктурные комментарии Makefile, Dockerfile,
  CI/YAML не проверяются.

## Coverage web

Конфигурация — `apps/web/vitest.config.ts` (провайдер `v8`, отчёты `text`, `html`,
`json-summary`). `make web.test.coverage` проверяет пороги и при падении завершается
ненулевым кодом. Отчёты пишутся в `apps/web/coverage/` (каталог в `.gitignore`):
`index.html` для просмотра и `coverage-summary.json` для машинных метрик.

Baseline на 21.12.2026 (Vitest: 101 файл / 499 тестов):

| Метрика    | Порог (`thresholds`) | Факт       |
| ---------- | -------------------- | ---------- |
| statements | 95                   | 95.17%     |
| branches   | 88                   | 88.16%     |
| functions  | 94                   | 94.12%     |
| lines      | 96                   | 96.12%     |

Покрытие считается по `app/**/*.{ts,tsx}` без `entry.client.tsx`, `routes.ts`,
`app/data/**`, `app/shared/styles/**`, `app/components/icons/**`, `*.d.ts` и тестовых
файлов. `perFile` намеренно не включён: метрика общая, чтобы не требовать тестов
на чисто презентационные файлы.

### Ratchet: как обновлять baseline

Пороги — нижняя граница, а не целевое значение: их можно повышать при росте покрытия, но
нельзя снижать, чтобы скрыть регрессию.

1. Запустите `make web.test.coverage`.
2. Возьмите фактические значения из вывода или `apps/web/coverage/coverage-summary.json`.
3. Поднимите `test.coverage.thresholds` в `apps/web/vitest.config.ts` до округлённого вниз
   факта (например, факт 95.4% → порог 95), оставляя небольшой запас на рефакторинг.
4. Обновите таблицу baseline в этом файле и комментарий в `vitest.config.ts`.
5. Повторите `make web.test.coverage` и `make check`.

Если изменился `include`/`exclude` (появились новые исключённые или покрываемые области),
пересчитайте baseline и опишите причину в PR. Снижать существующий порог допустимо только
с явным обоснованием в PR.

## CI

`.github/workflows/ci.yml`:

- job **Web** запускает `make web.test.coverage`, поэтому пороги блокируют PR; отчёт
  загружается артефактом `web-coverage` из `apps/web/coverage/` (`if: always()`).
  В `coverage.reportOnFailure: true`, поэтому отчёт появляется и при падении порогов/тестов.
- job **Go** запускает `make go.test` с `-coverprofile=coverage.out` и загружает артефакт
  `go-coverage`; собранный custom `bin/golangci-lint` кэшируется через `actions/cache`
  по ключу из `.custom-gcl.yml`, `tools/commentlint/**` и `Makefile` (при промахе
  `make tools` пересобирает его).
- Оба job также запускают проверку комментариев: Go — `make go.lint` (module-plugin
  `nocomments`) и `make go.commentlint.test`, Web — `make web.lint` (TS/TSX/JS/JSX через
  oxlint) и `make comments.check.web` (CSS/SQL).

Локальный `make check` и CI проверяют те же пороги; `make web.test` нужен только для
быстрых прогонов без coverage.
