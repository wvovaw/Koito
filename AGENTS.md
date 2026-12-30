# Koito

## Основные правила

- Если не знаешь что-то, но проверить самому это не удается, не вспоминай и не выдумывай, а так и говори - "не знаю"
- В `main` не коммитить без явного требования пользователя: изменения делай в отдельной ветке и оформляй через PR. Пушить только после окончания итерации, в т.ч. всех субагентов. Тег и деплой — только по явной просьбе.
- Не пиши тесты на отсутствие удалённой функциональности: если что-то удалено, удали и проверявший это тест, а не заменяй его проверкой, что элемента больше нет.
- Термины: доменные — в [`GLOSSARY.md`](GLOSSARY.md), архитектурные (модуль, интерфейс, реализация, адаптер, глубина, шов, отдача, локальность) — в [`docs/architecture-vocabulary.md`](docs/architecture-vocabulary.md). В разговоре о дизайне и в ревью используй их вместо «сервис», «компонент», «API», «граница». Ревьюер перед ревью сверяется с архитектурным словарём явно; имплементеру читать его целиком не обязательно — достаточно этой ссылки.

### PR и скриншоты

- В описании PR и комментариях не ссылаться на локальные пути (`/tmp/...`, `~/...`, файлы только на своей машине): ревьюер их не увидит.
- Скриншоты, если они нужны, прикладывать нативными вложениями GitHub через `gh pr edit/create/comment --attach <file>` (например, `gh pr edit 35 --attach ./before.png --attach ./after.png`). В тексте можно ссылаться на файл (`![alt](./before.png)`), `gh` заменит путь на загруженный asset URL.
- Не создавать отдельные ветки только для скриншотов/ассетов (например, `pr-*-assets`) и не вставлять ссылки на `raw.githubusercontent.com` или ветки с картинками.
- Для UI-изменений прикладывать скриншоты «до» и «после».

### Как проверять возможности Go

- `go help modfile` → `unknown help topic` ничего не доказывает. Верные темы: `go help go.mod`, `go help packages` (правила обхода `./...`), `go doc <pkg>`. Первоисточник установленной версии: `go help <topic>`, `$GOROOT/src/cmd/go/internal/help/helpdoc.go`, release notes.
- Дешевле проверить поведением: написать предполагаемый синтаксис и запустить.
- Всё прочитанное в интернете может описывать другую версию, чем стоит локально; смотри свою.

### Если запущен в среде orca

- Для тестирования в браузере используй orca browser

## Command runner и инструменты

Получи актуальный список команд через `make help`.

- Все проверки read-only, фиксы применяются только явными командами.
- Инструменты лежат в `./bin` (gitignored) и ставятся `make tools`:
- версии пиннятся в Makefile — `golangci_lint_version`, `lefthook_version`, `oapi_codegen_version`, `vacuum_version`, `rumdl_version`, те же версии использует CI;
- `golangci-lint` собирается как custom-бинарник с module-плагином `tools/commentlint` (`make tools`, `.custom-gcl.yml`, `golangci-lint custom`); ему нужны git и сеть, а `make go.lint` проверяет в том числе запрет комментариев в Go;
- `go install pkg@version` не смотрит в наш `go.mod`, поэтому тулы не конфликтуют по общим зависимостям (`gobwas/glob` у lefthook против golangci-lint) и `go`-директива проекта не меняется.
- OpenAPI/API: `api/openapi.yaml` — источник истины; после правок запусти `make api.gen.go api.gen.ts` и закоммить сгенерированные файлы, `make api.check` ловит drift, `make api.lint` проверяет спеку (оба входят в `make check` и CI). Правила дизайна и порядок работы — в [`docs/api.md`](docs/api.md).
- Тесты и coverage: `make web.test` (без coverage), `make web.test.coverage` (Vitest + пороги), `make check` (включая web coverage-пороги и Go-тесты). Baseline, правила ratchet и описание CI-артефактов — в [`docs/quality-gates.md`](docs/quality-gates.md). Правила проверок в Go-тестах — в [`docs/testing.md`](docs/testing.md).

## Релиз

Образ в GHCR публикует только `.github/workflows/docker.yml`, и только по тегу:

```text
git tag v1.2.3 && git push origin v1.2.3
```

Тег прогоняет CI как обязательный шаг, затем собирает и пушит образ (`v1.2.3`, `v1.2`, `v1`, `sha-<commit>`, `latest`). Пуш в `main` и PR-ы запускают только `ci.yml` — проверки без образа.

## Сетап в новой среде

Перед работой проверь окружение — read-only, `exit 1` если чего-то не хватает:

```text
make doctor
```

Зависимости и где живёт их версия (не дублировать в других файлах):

| Что                                                                                                     | Версия                                                                                                                                                                  | Ставится        |
| ------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------- |
| Go-модули                                                                                               | `go.mod` + `go.sum`                                                                                                                                                     | `make go.deps`  |
| Версия Go                                                                                               | директива `go` в `go.mod` (CI читает `go-version-file`, Docker получает build-arg)                                                                                      | —               |
| npm-пакеты (весь workspace)                                                                             | `apps/*/package.json` + корневой `pnpm-lock.yaml`                                                                                                                       | `make web.deps` |
| Node.js                                                                                                 | `.nvmrc` (CI: тот же файл, Docker: build-arg)                                                                                                                           | nvm             |
| pnpm                                                                                                    | `packageManager` в корневом `package.json`                                                                                                                              | corepack        |
| `golangci-lint` (custom с module-плагином `commentlint`), `lefthook`, `oapi-codegen`, `vacuum`, `rumdl` | `golangci_lint_version` / `lefthook_version` / `oapi_codegen_version` / `vacuum_version` / `rumdl_version` в `Makefile`; версия golangci-lint также в `.custom-gcl.yml` | `make tools`    |
| docs (`apps/docs`)                                                                                      | пакет `@koito/docs` в том же workspace                                                                                                                                  | `make docs.dev` |
| служебные скрипты (`scripts/`)                                                                          | shell: `make doctor` должен работать до установки go/node                                                                                                               | —               |

Сетап проекта:

```text
make setup
make check   # должно быть зелёным — можно работать
```

`make setup` идемпотентен, его же запускай в новом worktree.

`make setup` кладёт custom `golangci-lint` (собирается `golangci-lint custom` по `.custom-gcl.yml` из локального модуля `tools/commentlint`; нужны git и сеть для клонирования golangci-lint), `lefthook`, `oapi-codegen`, `vacuum` и `rumdl` (npm-пакет) в `./bin` текущего чекаута — глобальный `GOPATH/bin` и `PATH` не трогаются, шелл править не нужно.

Структура (pnpm workspace, два пакета):

```text
apps/web    @koito/web    React Router + Vite, собирается в apps/web/build/client
apps/docs   @koito/docs   Astro/Starlight, собирается в apps/docs/dist
```

Go-сервер раздаёт статику из `apps/web/build/client` и `apps/web/public` относительно cwd — при переименовании пакета это правится в `engine/routes.go` (константы `webDir`/`webBuildDir`/`webPublicDir`) и в `Dockerfile`, других мест нет.

Особенности worktree:

- `.git/hooks` общий на весь клон, а хук ссылается на `bin/lefthook` того worktree, где его ставили. Если тот worktree снесли — прогони `make hooks.install` в живом.
- `./bin` в git не лежит, так что в новом worktree делать `make tools`.
