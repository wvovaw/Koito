# Тесты и проверки

`make check` — единая read-only проверка локально и в CI. Исходники меняют только явные fix-цели (`make fix`, `make *.fix`); `make doctor` проверяет окружение, `make setup` ставит зависимости, tools в `./bin` и git hooks.

## Быстрый старт

```bash
make setup
make check
```

Цели по частям:

```bash
make go.check             # go.vet + go.lint + go.commentlint.test + go.test
make go.test              # go test; сужение: GO_PKG=./internal/application, GO_RUN=TestName
make web.check            # web.typecheck + web.lint + web.test.coverage
make web.test             # vitest run без coverage
make web.typecheck        # react-router typegen + tsc
make web.lint             # oxlint: импорты, комментарии, fetch/console
make web.fmt.check        # oxfmt --check
make api.check            # drift Go + TS типов относительно api/openapi.yaml
make api.lint             # vacuum lint OpenAPI (ruleset api/vacuum.yaml)
make md.lint              # rumdl lint Markdown (vendored skills from skills-lock.json excluded)
make md.lint.fix          # rumdl auto-fix Markdown
```

`make check` = `go.check` + `web.check` + `fmt.check` + `api.check` + `api.lint` + `md.lint`: Go vet, golangci-lint (включая commentlint-плагин), тесты плагина и Go-тесты; web typecheck, oxlint (включая `koito/no-comments`), Vitest с coverage-порогами; форматирование Go/web; drift сгенерированных OpenAPI-файлов; vacuum lint спецификации; rumdl lint Markdown. Автоисправление Markdown — `make md.lint.fix` (в `make fix`). Сборка (`go build`, `make web.build`) в `make check` не входит — её отдельно запускает CI.

`make go.lint`/`make go.fmt.check` требуют custom `./bin/golangci-lint`: его собирает `make tools` (`golangci-lint custom` по `.custom-gcl.yml`, module-плагин `tools/commentlint`; нужны Go, git и сеть). `make api.lint` использует `./bin/vacuum` (ставит `make tools`) и ruleset `api/vacuum.yaml`. `make md.lint` использует `./bin/rumdl` (npm-пакет, ставит `make tools`) и `scripts/md-lint.sh`, который исключает вендорные скиллы из `skills-lock.json`; правила — в `.rumdl.toml`. В CI rumdl ставит официальный action `rvben/rumdl@v0` (`install-only`), без Node. `make web.deps` ставит пакеты workspace (web + docs).

### Где лежат тесты

- **Go**: `*_test.go` рядом с пакетом. Unit-тесты сервисов используют fake-порты (`internal/application`, `ports`); HTTP-контракты — `engine/openapi_contract*_test.go`, `engine/handlers/*_contract_test.go`; интеграционные сценарии — `engine/integration_*_test.go` и тесты `internal/db/sqlite` на in-memory SQLite; fuzz-цели `Fuzz*` (например, `imagecache`, `internal/images`, `internal/transport/http/query`, `internal/utils`); benchmarks — `*_benchmark_test.go`, `internal/db/sqlite/sqlite_load_test.go`; arch-тесты перечислены в [`architecture.md`](architecture.md).
- **Web**: Vitest + jsdom + Testing Library; тесты лежат рядом с кодом (`app/**/*.test.{ts,tsx}`), общий setup — `apps/web/test/setup.ts`, рендер — `test/render.tsx`, интеграционные сценарии — `test/integration/`, HTTP мокается через MSW (`test/mocks/server.ts`, `test/mocks/handlers.ts`). Конфиг — `apps/web/vitest.config.ts`.

## Coverage и ratchet

Покрытие считается по `apps/web/app/**/*.{ts,tsx}` без исключений из `vitest.config.ts`; `perFile` выключен. Пороги — нижняя граница, а не цель; понижать их без обоснования в PR нельзя.

| Метрика    | Порог |
| ---------- | ----- |
| statements | 96    |
| branches   | 89    |
| functions  | 94    |
| lines      | 97    |

Отчёты пишутся в `apps/web/coverage/` (каталог в `.gitignore`): `index.html` и `coverage-summary.json`.

Обновление baseline:

1. Запусти `make web.test.coverage`.
2. Возьми фактические значения из вывода или `apps/web/coverage/coverage-summary.json`.
3. Подними `test.coverage.thresholds` в `apps/web/vitest.config.ts` до факта, округлённого вниз с небольшим запасом.
4. Обнови таблицу порогов в этом файле.
5. Повтори `make web.test.coverage` и `make check`.

При изменении `include`/`exclude` пересчитай baseline и опиши причину в PR.

## Политика комментариев

Обычные комментарии в коде запрещены; допускаются только обязательные директивы инструментов/фреймворков и генерируемые маркеры.

- **Go**: линтер `nocomments` из module-плагина `tools/commentlint`, подключён в `.golangci.yml`; проверяется в `make go.lint` и `make check`, тесты плагина — `make go.commentlint.test`. Пропускаются `*.gen.go`; разрешены `//go:`, `// +build`, `//nolint`, `//line`, `//export` и `// Code generated ... DO NOT EDIT.`.
- **Web TS/TSX/JS/JSX**: правило `koito/no-comments` (`apps/web/oxlint-plugin-no-comments.mjs`) в `apps/web/oxlint.config.ts`, проверяется в `make web.lint`/`make check`; генерируемый `app/shared/api/generated` исключён.
- CSS и SQL линтером пока не проверяются.

## CI-артефакты

`.github/workflows/ci.yml` разделён на job'ы **Go** и **Web**: оба делают checkout, ставят зависимости/инструменты, проверяют API drift (`make api.check.go` / `make api.check.ts`), линт, формат, тесты и собирают приложение. В job **Go** также входят `make api.lint` (vacuum) и `make md.lint` (rumdl). Coverage-артефакты загружаются всегда (`if: always()`):

- `web-coverage` — `apps/web/coverage/` после `make web.test.coverage` (пороги блокируют job);
- `go-coverage` — `coverage.out` после `make go.test` с `-coverprofile`.

Custom `bin/golangci-lint` в CI кэшируется по ключу из `.custom-gcl.yml`, `tools/commentlint/**` и `Makefile` (с `restore-keys` на предыдущую версию кэша); остальные Go-инструменты (`lefthook`, `oapi-codegen`, `vacuum`) кэшируются отдельным кэшем по `Makefile` и `go.mod`. `make tools.go` идемпотентен: переустанавливает бинарник, только если он отсутствует или маркер версии рядом с ним не совпадает, поэтому при попадании в кэш установка инструментов занимает секунды. Устаревшие запуски CI отменяются через `concurrency`, а `docker.yml` переиспользует слои сборки через BuildKit-кэш GitHub Actions.
