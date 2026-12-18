# Koito

## Основные правила

- Если не знаешь что-то, но проверить самому это не удается, не вспоминай и не выдумывай, а так и говори - "не знаю"


### Как проверять возможности Go

- `go help modfile` → `unknown help topic` ничего не доказывает. Верные темы: `go help go.mod`, `go help packages` (правила обхода `./...`), `go doc <pkg>`. Первоисточник установленной версии: `go help <topic>`, `$GOROOT/src/cmd/go/internal/help/helpdoc.go`, release notes.
- Дешевле проверить поведением: написать предполагаемый синтаксис и запустить.
- Всё прочитанное в интернете может описывать другую версию, чем стоит локально; смотри свою.


### Если запущен в среде orca:

- Для тестирования в браузере используй orca browser


## Command runner и инструменты

Получи актуальный список команд через `make help`.

- Все проверки read-only, фиксы применяются только явными командами.
- Инструменты лежат в `./bin` (gitignored) и ставятся `make tools`:
- версии пиннятся в Makefile — `golangci_lint_version`, `lefthook_version`, те же версии использует CI;
- `go install pkg@version` не смотрит в наш `go.mod`, поэтому тулы не конфликтуют по общим зависимостям (`gobwas/glob` у lefthook против golangci-lint) и `go`-директива проекта не меняется.


## Сетап в новой среде

Перед работой проверь окружение — read-only, `exit 1` если чего-то не хватает:

```
make doctor
```

Зависимости и где живёт их версия (не дублировать в других файлах):

| Что | Версия | Ставится |
| --- | --- | --- |
| Go-модули | `go.mod` + `go.sum` | `make go.deps` |
| Версия Go | директива `go` в `go.mod` (CI читает `go-version-file`, Docker получает build-arg) | — |
| npm-пакеты клиента | `client/package.json` + `client/yarn.lock` | `make web.deps` |
| Node.js | `client/.nvmrc` (CI: тот же файл, Docker: build-arg) | nvm |
| yarn | `packageManager` в `client/package.json` | corepack |
| `golangci-lint`, `lefthook` | `golangci_lint_version` / `lefthook_version` в `Makefile` | `make tools` |
| `libvips` (CGO) | не пинится, системный пакет: Arch `pacman -S libvips`, Debian `apt install libvips-dev` | пакетный менеджер |
| docs (`docs/`) | отдельный npm-проект: `docs/yarn.lock`, версии для Pages в `.github/workflows/astro.yml` | `make docs.dev` |
| служебные скрипты (`scripts/`) | TypeScript, запуск `node file.ts` (type stripping, без сборки) | ничего доставлять не нужно — тот же node |

Сетап проекта:

```
make setup
make check   # должно быть зелёным — можно работать
```

`make setup` идемпотентен, его же запускай в новом worktree.

`make setup` кладёт `golangci-lint` и `lefthook` в `./bin` текущего чекаута — глобальный `GOPATH/bin` и `PATH` не трогаются, шелл править не нужно.

Особенности worktree:
- `.git/hooks` общий на весь клон, а хук ссылается на `bin/lefthook` того worktree, где его ставили. Если тот worktree снесли — прогони `make hooks.install` в живом.
- `./bin` в git не лежит, так что в новом worktree делать `make tools`.

