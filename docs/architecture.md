# Архитектура: границы и зависимости

Документ фиксирует только границы слоёв и направление зависимостей. Потоки запросов, маршруты и интеграции здесь намеренно не описываются. Термины для разговора об этом — в [`architecture-vocabulary.md`](architecture-vocabulary.md): «граница слоя» здесь означает правило направления зависимостей, а не шов между адаптерами.

## Backend (Go)

### Слои и направление зависимостей

- `cmd/api` → `engine`: единственная точка входа. `engine` — composition root: читает конфиг, собирает logger, SQLite, внешние клиенты и кэши, подключает адаптеры к интерфейсам `internal/application/ports` (`engine/app.go`) и связывает маршруты с handlers/middleware (`engine/router.go`, `engine/routes.go`). Только `engine` и `cmd/api` знают обо всех конкретных пакетах одновременно.
- `engine/handlers`, `engine/middleware`, `internal/transport/http/{dto,httperr,query}` — HTTP-слой: декодирование/валидация запросов, DTO, ошибки, middleware аутентификации. Handlers вызывают модули `internal/application`, а не репозитории/адаптеры напрямую; middleware получает узкий интерфейс (`middleware.Authenticator`).
- `internal/application` — модули, реализующие сценарии использования (в `application.App` — `Catalog`, `Stats`, `Analytics`, `Auth`, `Images`, `ImportExport`). Прямые импорты ограничены `internal/application/ports`, общими контрактами/типами (`internal/db`, `internal/models`, `internal/lbz`, `internal/utils`) и стандартной библиотекой/небольшими внешними зависимостями. `engine`, HTTP-слой, `cfg`/`logger` и конкретные адаптеры запрещены.
- `internal/application/ports` — интерфейсы на шве между `internal/application` и адаптерами: репозиториев, транзакций (`TxManager`/`UnitOfWork`), кэша, часов, MusicBrainz и изображений. Может опираться на `internal/db` и `internal/models`, но не на реализацию.
- Адаптеры и инфраструктура: `internal/db/sqlite` (реализует репозитории/транзакции `ports` и контракты `internal/db`), `internal/mbz`, `internal/images`, `imagecache`, `internal/memkv`, `queue`, `internal/httpclient`, `internal/imageproc`. Они удовлетворяют интерфейсам `ports` напрямую (`sqlite`, `mbz`) либо через адаптеры в `engine/app.go` (`images`, `imagecache`); зависеть от `internal/application` им нельзя.
- `internal/db` и `internal/models` — общие контракты/типы без зависимостей вверх; `internal/lbz` — DTO ListenBrainz без импорта `internal/application`.

Направление зависимостей:

```text
engine/handlers, engine/middleware, internal/transport/http/*
        ↓
internal/application → internal/application/ports
                              ↑
internal/db/sqlite, internal/mbz, internal/images,
imagecache, internal/memkv, queue
```

`engine` связывает application с адаптерами и HTTP-слоем. Go-компилятор дополнительно запрещает циклы импортов.

### Что запрещено и контролируется arch-тестами

- `internal/application` не импортирует `engine`, адаптеры, `cfg`, `logger`, `sqlite` и удалённые legacy-пакеты; каталог `internal/application/ports` существует и содержит production-файлы — `internal/application/arch_test.go`.
- Production-пакеты `internal/db/sqlite`, `internal/mbz`, `internal/images`, `imagecache`, `internal/logger` не импортируют `internal/cfg`; `internal/images` не держит глобальное состояние/`sync.Once`; `internal/memkv` не объявляет пакетные `Store`/`init`; в production-коде нет глобального `memkv.Store` и флага backfill; legacy `internal/catalog`, `internal/importer`, `internal/export` отсутствуют; `internal/lbz` не импортирует `internal/application` — `internal/application/arch_production_test.go`.
- Мигрированные HTTP-handlers не импортируют адаптеры/репозитории (`imagecache`, `internal/db`, `internal/images`, `internal/mbz`, `internal/memkv`, `internal/summary`, legacy-пакеты) — `engine/handlers/arch_test.go`.
- `engine/middleware/authenticate.go` не импортирует `internal/cfg` и `internal/db` — `engine/middleware/arch_test.go`.
- `internal/db/sqlite` не импортирует `internal/catalog` и не использует package-level API goose (`Set*`, `Up*`, `Down*`, `Reset*`) — `internal/db/sqlite/arch_test.go`.
- `internal/logger` не держит глобальный logger (`Init`/`Get`/пакетная переменная `logger`) — `internal/logger/arch_test.go`.

## Frontend (`apps/web`)

### Слои и направление зависимостей

```text
app/routes.ts, app/routes/*  →  app/features/*  →  app/shared/*
```

- `app/routes/*` и `app/routes.ts` — маршруты и композиция. Route-модули собирают страницы из features, app-level компонентов/провайдеров и `shared/lib`, но не импортируют другие routes, внутренности features по глубокому пути или `shared/api` напрямую; API доступен только через операции features. `app/root.tsx`, `app/providers`, `app/components` — общая оболочка приложения.
- `app/features/<name>/` — вертикальные срезы (`api`, `components`, `model`, ...). Интерфейс feature-модуля — только `index.ts`; другие features и routes импортируют feature через `~/features/<name>` (его `index.ts`), не по внутренним файлам. Feature может зависеть от `app/shared` и публичных `index.ts` других features, но не от routes.
- `app/shared/` — переиспользуемые примитивы (`api/client.ts`, `ui`, `lib`, `hooks`, `providers`, `styles`). Не импортирует features и routes. Сгенерированные типы контракта — `app/shared/api/generated/schema.d.ts` (из `api/openapi.yaml`).

Запрещённые направления: `shared → features/routes`, `features → routes`, `routes → routes`, `routes → ~/shared/api`, глубокие импорты `~/features/<name>/...` извне feature. Разрешённое направление — только сверху вниз по схеме выше.

### Контроль на frontend

- `apps/web/oxlint.config.ts` задаёт `no-restricted-imports` для `app/shared/**`, `app/features/**`, `app/routes/**` (тесты `*.test.*`/`*.spec.*` исключены). Запуск — `make web.lint` (входит в `make web.check` и `make check`).
- Смежные ограничения oxlint: запрет сырого `fetch` вне `app/shared/api/client.ts` и тестов, запрет `console` вне `app/shared/lib/logger.ts`; правила комментариев описаны в [`quality-gates.md`](quality-gates.md).

## Общие проверки границ

- `make check` запускает Go vet/lint/tests (включая arch-тесты), web typecheck/oxlint/coverage, проверку форматирования и OpenAPI drift. `make go.test` и `make web.lint` позволяют проверить конкретный слой отдельно.
- OpenAPI-контракт `api/openapi.yaml` — источник истины: Go-модели (`internal/api/openapi/openapi.gen.go`) и TS-типы (`apps/web/app/shared/api/generated/schema.d.ts`) генерируются командами `make api.gen.go api.gen.ts`; `make api.check` (`make check`, CI) ловит drift.
- Политика комментариев входит в линтеры: Go — module-плагин golangci-lint `tools/commentlint` (`nocomments` в `.golangci.yml`, custom-бинарник собирает `make tools`), web — правило oxlint `koito/no-comments` (`apps/web/oxlint-plugin-no-comments.mjs`). Исключения — только директивы инструментов/фреймворков и генерируемые маркеры.
- Внешние зависимости фиксируются в `go.mod`/`go.sum` и `apps/web/package.json`/`pnpm-lock.yaml`; зависимости слоёв от этого не меняются.
