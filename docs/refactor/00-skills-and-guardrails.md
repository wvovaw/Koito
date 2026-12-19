# 00. Скиллы и guardrails для рефакторинга

Статус: исследование выполнено; по решению пользователя набор из 22 скиллов установлен
project-local через `npx skills add -p` в `.agents/skills`, lock-файл — `skills-lock.json`. Решения и границы на период рефакторинга живут в `docs/refactor/PLAN.md`.

## Зачем это нужно

Нужно сузить пространство решений модели при генерации и ревью кода: чтобы агент опирался на  
официальные и проверенные практики Go / React Router / React / Vitest, а не изобретал  
собственные паттерны на основе уже существующих решений, в частности плохих. Внешние скиллы — это «общий стандарт»; границы именно Koito на период рефакторинга описаны в `docs/refactor/PLAN.md`. Постоянные проектные скиллы и правки
`AGENTS.md` — только отдельным решением после завершения рефакторинга (или если конкретный
скилл требуется использовать всегда).

## Как OpenCode находит скиллы (проверено)

Официальная документация: <https://opencode.ai/docs/skills/>

| Scope | Пути |
| --- | --- |
| Global | `~/.config/opencode/skills`, `~/.claude/skills`, `~/.agents/skills` |
| Project | `.opencode/skills`, `.claude/skills`, `.agents/skills` |

- Проектные источники ищутся вверх от текущего каталога; приоритет выше у `.opencode/skills`.
- `npx skills add ... -p -y -a opencode` кладёт скиллы в `.agents/skills/<id>/SKILL.md` и
  создаёт `skills-lock.json` (проверено на временном каталоге). Это стандартный Agent Skills
  формат, его видят и другие агенты.
- Проектные скиллы стоит коммитить вместе с `skills-lock.json`, чтобы поведение не зависело от
  глобального окружения конкретной машины.

## Глобально доступные скиллы (релевантные)

Первые три (`frontend-design`, `ui-taste`, `vitest`) дополнительно установлены project-local
через `npx skills add -p`, несмотря на наличие глобально, — для воспроизводимости в репозитории.

| Скилл | Чем полезен |
| --- | --- |
| `frontend-design` | UI-дизайн, типографика, осознанные визуальные решения (установлен project-local: `anthropics/skills`) |
| `ui-taste` | UI/UX-ревью, anti-slop правила, работа с компонентами (установлен project-local: `uizze.sh`) |
| `vitest` | Vitest API, конфигурация, моки, coverage; в описании основан на Vitest 3.x — проверить актуальность после установки Vitest 5 (установлен project-local: `antfu/skills`) |
| `ponytail` | Минимальные изменения без over-engineering |
| `diagnosing-bugs` | Дисциплинированная диагностика багов/регрессий |
| `research` | Исследование по первоисточникам с записью в Markdown |
| `playwright-cli` | Браузерная проверка UI (пригодится для e2e/визуальной проверки) |
| `skill-creator` | Создание и улучшение собственных скиллов |
| `orca-cli` / `orca-computer-use` | Работа с Orca worktree/терминалами/браузером |

## Найденные внешние скиллы (проверка skills.sh)

Проверялись через `npx skills find` и страницы skills.sh (число установок и GitHub stars на
момент проверки).

| Репозиторий | Скилл | Установок / звёзд | Оценка |
| --- | --- | --- | --- |
| `samber/cc-skills-golang` | `golang-code-style`, `golang-naming`, `golang-error-handling`, `golang-context`, `golang-structs-interfaces`, `golang-design-patterns`, `golang-database`, `golang-testing`, `golang-stretchr-testify`, `golang-security`, `golang-lint`, `golang-refactoring`, `golang-project-layout`, `golang-modernize` | 44–49K у каждого / 4.2K | **Рекомендуется.** Самый сильный набор по Go, покрывает конвенции, границы, SQL, тесты, безопасность, рефакторинг. Часть скиллов про cobra/grpc/wire/viper нам не нужна. |
| `remix-run/react-router` | `react-router` | 3.6K / 56.7K | **Рекомендуется.** Официальный репозиторий React Router: различает Framework/Data/Declarative mode, заставляет сверяться с установленной версией. |
| `remix-run/agent-skills` | `react-router-framework-mode` | 3.8K / 135 | **Рекомендуется.** Официальный набор Remix/React Router: loaders/actions/forms/SSR/SPA. Дубляж с `react-router` минимальный, дополняет его. |
| `sergiodxa/agent-skills` | `frontend-react-router-best-practices`, `frontend-accessibility-best-practices`, `frontend-async-best-practices`, `frontend-testing-best-practices` | 415 / 92 (у репо) | **Выборочно.** Автор — контрибьютор React Router, правила конкретные. `frontend-react-router-best-practices` стоит взять; тестирование/a11y — после решения по стеку, чтобы не конфликтовать с нашим планом. |
| `vercel-labs/agent-skills` | `vercel-react-best-practices`, `vercel-composition-patterns` | 1.0M / 36.1K | **Рекомендуется.** Официальные правила Vercel для React (производительность, композиция, React 19). Учитывать, что часть правил заточена под Next.js. |
| `mattpocock/skills` | `tdd`, `code-review`, `codebase-design` | 1.4M / 352K | **Рекомендуется `tdd` и `code-review`.** TDD-скилл про поведенческие тесты на seams, хорошо ложится в план покрытия. |
| `oxc-project/oxc` | `migrate-oxlint` | 8K / 23.9K | Не нужен: проект уже на oxlint; миграция с ESLint не требуется. |
| `anthropics/skills` | `frontend-design` | — (Anthropic) | **Установлен project-local** по решению пользователя. |
| `uizze.sh` | `ui-taste` | 1.2M | **Установлен project-local** по решению пользователя. |
| `antfu/skills` | `vitest` | — (Anthony Fu) | **Установлен project-local** по решению пользователя; версия скилла основана на Vitest 3.x — проверить при переходе на Vitest 5. |
| разные | OpenAPI-скиллы (`wshobson/agents@openapi-spec-generation`, `softaworks/agent-toolkit@openapi-to-typescript` и т.п.) | 4–18K, авторы менее проверенные | Не брать вслепую. Правила codegen на период рефакторинга описаны в `docs/refactor/PLAN.md`; отдельный проектный скилл — только если понадобится после завершения. |

## Установленный набор (project-local)

Все 22 скилла установлены через `npx skills add ... -p` из корня репозитория в `.agents/skills`
с фиксацией в `skills-lock.json`:

```bash
# Go: конвенции, границы, БД, тесты, безопасность, рефакторинг
npx skills add samber/cc-skills-golang -p -y -a opencode \
  --skill golang-code-style \
  --skill golang-naming \
  --skill golang-error-handling \
  --skill golang-context \
  --skill golang-structs-interfaces \
  --skill golang-design-patterns \
  --skill golang-database \
  --skill golang-testing \
  --skill golang-stretchr-testify \
  --skill golang-security \
  --skill golang-lint \
  --skill golang-refactoring \
  --skill golang-project-layout

# React Router: официальные правила framework mode
npx skills add remix-run/react-router -p -y -a opencode --skill react-router
npx skills add remix-run/agent-skills -p -y -a opencode --skill react-router-framework-mode

# React Router best practices от контрибьютора (второе мнение, не официальное)
npx skills add sergiodxa/agent-skills -p -y -a opencode --skill frontend-react-router-best-practices

# React: производительность и композиция (Vercel)
npx skills add vercel-labs/agent-skills -p -y -a opencode \
  --skill vercel-react-best-practices \
  --skill vercel-composition-patterns

# Тесты: поведенческие тесты на seams
npx skills add mattpocock/skills -p -y -a opencode --skill tdd

# UI и Vitest — также в проект, несмотря на глобальную установку
npx skills add anthropics/skills -p -y -a opencode --skill frontend-design
npx skills add uizze.sh -p -y -a opencode --skill ui-taste
npx skills add antfu/skills -p -y -a opencode --skill vitest
```

Замечание: `samber/cc-skills-golang` — большой набор; ставить все 46 скиллов не нужно, он
замусорит список доступных скиллов и увеличит `.agents/skills`. Указанный выше список — 13
самых релевантных. `-a opencode` в CLI кладёт файлы в универсальный `.agents/skills`, а не в
`.opencode`; для проектов с несколькими агентами это подходящий путь.

## Проектные скиллы

Собственные `koito-*` скиллы не создавались: на этапе рефакторинга это было преждевременно и
смешивало временный план с постоянными правилами. Границы и решения зафиксированы в
`docs/refactor/PLAN.md` и отчётах `01`–`06`; после завершения рефакторинга эти артефакты
удаляются. Если постоянные проектные правила понадобятся, их можно оформить отдельно (и
разместить в `.agents/skills`, чтобы было доступно всем агентам). `AGENTS.md` как правило не меняется; туда имеет смысл добавлять только жёсткое правило или требование всегда использовать конкретный скилл, если это действительно нужно.

## Guardrails, которые стоит усилить вместе со скиллами

- Oxlint: в `apps/web/oxlint.config.ts` сейчас 8 React-правил понижены до `warn` с пометкой
  «Tech debt». После рефакторинга поднять их до `error` (поэтапно, начиная с
  `exhaustive-effect-dependencies`, `set-state-in-effect`, `purity`, `jsx-no-constructed-context-values`).
- Golangci-lint: после фиксации границ добавить проверку импортов (например, `depguard` или
  архитектурный тест), чтобы слой handlers не мог импортировать `internal/db/sqlite` напрямую.
- CI: добавить проверку drift для сгенерированного OpenAPI-клиента/типов и `vitest`-тесты в
  `make web.check`.
- `AGENTS.md`: не менять; при необходимости обязательного использования конкретного скилла
  добавить только короткое требование об этом (отдельным решением).

## Открытые вопросы

- Решено: набор из 22 скиллов ставится project-local через `npx skills add -p` (воспроизводимость для всех агентов и машин); `frontend-design`, `ui-taste`, `vitest` также в проекте.
- Дополнительные скиллы (`frontend-accessibility-best-practices`, `frontend-testing-best-practices`,
  `code-review`) можно добавить позже, если минимального набора не хватит.
- Собственные проектные скиллы и правки `AGENTS.md` — отложены до завершения рефакторинга или отдельного решения.
