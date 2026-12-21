# Стратегия фронтенд-тестов Koito: Vitest + Testing Library

> Актуальные команды, пороги и правила обновления baseline — в [`docs/testing.md`](../testing.md).
> Документ ниже — исходное исследование для планирования (19.12.2026); фактическая реализация
> и пороги введены в T100–T103 и T119.

> Исследование для планирования. Дата: 19.12.2026. Исходный код не менялся, зависимости не устанавливались, тесты не запускались.
>
> **Обозначения:**
> - ✅ — проверено по файлам репозитория или первоисточникам (документация, npm registry на 19.12.2026);
> - ⚠️ — не проверено выполнением в этом репозитории, требует спайка/подтверждения;
> - 💡 — рекомендация/предположение автора, не факт.

## Оглавление

1. [Резюме](#резюме)
2. [Текущее состояние](#текущее-состояние)
   - [Стек и версии](#стек-и-версии)
   - [Маршруты, SSR и загрузка данных](#маршруты-ssr-и-загрузка-данных)
   - [Провайдеры, состояние и браузерные API](#провайдеры-состояние-и-браузерные-api)
   - [Что из этого следует для тестов](#что-из-этого-следует-для-тестов)
3. [Стек и конфигурация тестов](#стек-и-конфигурация-тестов)
   - [Выбор пакетов и версии](#выбор-пакетов-и-версии)
   - [jsdom или happy-dom](#jsdom-или-happy-dom)
   - [Конфигурация Vitest](#конфигурация-vitest)
   - [React Router 7 в тестах](#react-router-7-в-тестах)
   - [React Query и общий wrapper](#react-query-и-общий-wrapper)
   - [vanilla-extract и CSS](#vanilla-extract-и-css)
   - [MSW или ручной mock fetch](#msw-или-ручной-mock-fetch)
   - [Недостающие API jsdom и моки](#недостающие-api-jsdom-и-моки)
4. [Стратегия и порядок покрытия](#стратегия-и-порядок-покрытия)
   - [Принципы и что не тестировать](#принципы-и-что-не-тестировать)
   - [Этапы и приоритеты](#этапы-и-приоритеты)
   - [Порядок по маршрутам и сценариям](#порядок-по-маршрутам-и-сценариям)
5. [Структура, скрипты, CI и coverage](#структура-скрипты-ci-и-coverage)
   - [Структура каталогов](#структура-каталогов)
   - [Скрипты package.json](#скрипты-packagejson)
   - [Makefile, lefthook и CI](#makefile-lefthook-и-ci)
   - [Coverage и пороги](#coverage-и-пороги)
6. [Что отрефакторить на фронте для тестируемости](#что-отрефакторить-на-фронте-для-тестируемости)
7. [Риски и зависимости](#риски-и-зависимости)
8. [Первый практический шаг](#первый-практический-шаг)
9. [Официальные источники](#официальные-источники)
10. [Сводка непроверенных мест](#сводка-непроверенных-мест)

---

## Резюме

- ✅ В `apps/web` сейчас **нет ни одного теста** и нет тестовых зависимостей: только `typecheck` (React Router typegen + `tsc`), `lint` (oxlint), `fmt` (oxfmt) и `build`. CI-джоба `Web` в `.github/workflows/ci.yml` проверяет typecheck/lint/format/build.
- ✅ Приложение — React Router **7 framework mode в SPA-режиме** (`ssr: false`), React 19, Vite 8, TypeScript 6, React Query 5, vanilla-extract 5. Маршруты описаны в `app/routes.ts` (12 маршрутов). Загрузка данных смешанная: `clientLoader`-ы с прямым `fetch`, React Query в ~15 компонентах, прямые `fetch` в `useEffect` (`WorldMapPage`, `AppProvider`) и слой `api/api.ts` (484 строки, типы + вызовы `fetch`, частично через `apiFetch`).
- ✅ Тестовый стек совместим по peer/engines: **Vitest 5.1.2** (Vite `^6.4 || ^7 || ^8`, Node `^22.12 || ^24 || >=26`) + Vite 8.4.4 + Node 24.15.0; **jsdom 31.3.0** (Node `^22.22.2 || ^24.15.0 || >=26`); **@testing-library/react 16.3.3** (React 18/19), **@testing-library/jest-dom 8.0.0** (Vitest `>=5 <6`), **msw 3.0.12** (Vite `>=6`).
- ⚠️ Главная техническая сложность — **React Router framework mode**: официальный плагин `reactRouter()` не предназначен для Vitest; официальная документация RR 7 рекомендует `createRoutesStub` для юнит-тестов компонентов с router-контекстом, а для тестов уровня маршрутов — Playwright/Cypress. В нашем коде нет `Route.*`-типизированных пропсов (только type-only импорт в `root.tsx`), поэтому маршрутные smoke/integration-тесты через собственный helper на `createRoutesStub` реальны, но это **отступление от официальной рекомендации** и требует проверки спайком.
- 💡 Рекомендуемый старт: отдельный `apps/web/vitest.config.ts` **без** `reactRouter()` (только `vanillaExtractPlugin()` + `resolve.tsconfigPaths`), окружение `jsdom`, `setupFiles` с jest-dom/RTL cleanup/MSW/polyfill-ами, MSW 3 через `msw/node`, свежий `QueryClient` на тест. Исключить из конфигурации Vitest `reactRouter()` и не мержить `vite.config.ts`.
- 💡 Стратегия «от общего к частному»: (0) инфраструктурный спайк и smoke Home через MSW → (1) чистые утилиты, API-слой и `clientLoader`-ы → (2) ключевые пользовательские сценарии по маршрутам на MSW (Home, поиск, медиа-страницы, графики, rewind, world-map, redirects, авторизация/настройки) → (3) сложные интерактивные компоненты → (4) поддержка/пороги покрытия. Визуал/скриншоты, CSS, внутренности recharts и E2E против реального бэкенда — отдельно (Playwright), не в Vitest.
- 💡 До/во время написания тестов нужен небольшой рефакторинг ради тестируемости: централизовать `fetch` в API-клиенте с абсолютным URL и общей обработкой ошибок; вынести загрузку из `AppProvider`/`WorldMapPage` в API-функции; создать `QueryClient` на тест (сейчас singleton в `root.tsx`); обернуть `window.location.reload()` и `color.js`; сделать `AppContext` инъектируемым.
- ✅ Первый практический шаг описан в [разделе 8](#первый-практический-шаг): минимальный PR-спайк с 3 тестами (утилиты, API-слой, smoke Home), затем отдельным PR — Makefile/CI/пороги.

---

## Текущее состояние

### Стек и версии

✅ По `apps/web/package.json`, `pnpm-lock.yaml` и установленным `node_modules`:

| Что | В `package.json` | Фактически в локе/`node_modules` |
| --- | --- | --- |
| Node.js (`.nvmrc`) | `24` | локально `v24.15.0` |
| pnpm (корневой `package.json`) | `pnpm@11.21.0` | `11.21.0` |
| React / React DOM | `^19.2.6` | `19.3.1` |
| React Router / `@react-router/dev` | `^7.15.0` | `7.18.8` |
| Vite | `^8.0.11` | `8.4.4` |
| TypeScript | `^6.0.3` | `6.0.3` |
| `@tanstack/react-query` | `^5.100.9` | `5.108.8` |
| `@vanilla-extract/css` / `@vanilla-extract/vite-plugin` | `^1.20.1` / `^5.2.2` | `1.21.3` / `5.2.6` |
| `vite-tsconfig-paths` | `^6.1.1` | установлен |
| oxlint / oxfmt | `^1.77.0` / `^0.62.0` | установлены |

✅ Конфигурация сборки:

- `apps/web/vite.config.ts`: плагины `tailwindcss()`, `reactRouter()`, `vanillaExtractPlugin()`; proxy `/apis` и `/image` на `http://localhost:4110`; `resolve.tsconfigPaths: true`; alias `react-dom/server` → `react-dom/server.node` при `BUILD_TARGET=docker`.
- `apps/web/react-router.config.ts`: `ssr: false` — **SPA-режим** framework mode. Официально это отключает runtime SSR, но root-маршрут всё равно пререндерится на этапе сборки в `index.html`, поэтому маршруты должны быть SSR-безопасны ([React Router SPA mode](https://reactrouter.com/how-to/spa)).
- `apps/web/tsconfig.json`: `strict`, `jsx: "react-jsx"`, `verbatimModuleSyntax`, `paths: { "~/*": ["./app/*"] }`, `baseUrl: "."` (импорты вида `api/api`), `types: ["node", "vite/client"]` — типов Vitest/Testing Library пока нет.
- `oxlint.config.ts`: `ignorePatterns: ["build", ".react-router", "node_modules", "public"]`; env `browser`, `es2024`. Тестовые файлы не исключены и будут линтиться (это плюс, но потребует аккуратных импортов, см. ниже).
- `oxfmt.config.ts`: те же `ignorePatterns`; сортировка импортов, `printWidth: 120`.

✅ Тестового тулинга нет: в `package.json` отсутствуют скрипты `test*`, в зависимостях нет `vitest`, `@testing-library/*`, `jsdom`/`happy-dom`, `msw`. Поиск по репозиторию не находит ни одного `*.test.*`, `*.spec.*` или `vitest.config.*`.

### Маршруты, SSR и загрузка данных

✅ `apps/web/app/routes.ts` — 12 маршрутов, все лежат в `app/routes/`:

| Путь | Модуль | Загрузка данных |
| --- | --- | --- |
| `/` | `routes/Home.tsx` | React Query в дочерних компонентах (`AllTimeStats`, `ActivityGrid`, `TopArtistsCard`, `TopAlbumsCard`, `TopTracks`, `LastPlayed`) |
| `/artist/:id` | `routes/MediaItems/Artist.tsx` | `clientLoader`: прямой `fetch('/apis/web/v1/artist/:id')`; ниже React Query (`ArtistAlbums`, `TopTracks`, `LastPlayed`) |
| `/album/:id` | `routes/MediaItems/Album.tsx` | `clientLoader`: `fetch('/apis/web/v1/album/:id')`; ниже React Query |
| `/track/:id` | `routes/MediaItems/Track.tsx` | `clientLoader`: два последовательных `fetch` (трек → альбом) |
| `/chart/top/albums` | `routes/Charts/AlbumChart.tsx` | `clientLoader`: `fetch('/apis/web/v1/top/albums?...')`; `ChartLayout` + `useFetcher().load(...)` для страниц |
| `/chart/top/artists` | `routes/Charts/ArtistChart.tsx` | аналогично |
| `/chart/top/tracks` | `routes/Charts/TrackChart.tsx` | аналогично |
| `/listens` | `routes/Charts/Listens.tsx` | `clientLoader`: `fetch('/apis/web/v1/listens?...')`; удаление через `deleteListen` из `api/api` |
| `/rewind` | `routes/RewindPage.tsx` | `clientLoader`: `fetch('/apis/web/v1/summary?year=&month=')`; даты/`firstActivity` из `AppContext` |
| `/world-map` | `routes/WorldMapPage.tsx` | два `useEffect` с прямым `fetch` и `AbortController`; таймер backfill 15 с |
| `/redirects` | `routes/RedirectsPage.tsx` | `useEffect` → `getRedirects()` из `api/api`; PATCH/DELETE через `api/api` |
| `/theme-helper` | `routes/ThemeHelper.tsx` | dev-подобный помощник темы (использует виджеты Home и `ThemeContext`) |

✅ Особенности загрузки:

- **Нет `loader`/`action` и форм** — только `clientLoader` (SPA-режим), действия — императивные вызовы API из обработчиков.
- `root.tsx`:
  - на уровне модуля создаёт **singleton** `QueryClient` (`const queryClient = new QueryClient()`) и вызывает `initTimezoneCookie()` (внутри проверка `typeof window === "undefined"`);
  - `App` оборачивает `AppProvider → ThemeProvider → QueryClientProvider → Sidebar + Outlet + Footer`;
  - есть `Layout`, `HydrateFallback`, `ErrorBoundary`.
- `entry.client.tsx`: `hydrateRoot` + `StrictMode` + `HydratedRouter`; `entry.server.tsx` — стандартный `renderToPipeableStream` для сборки/пререндера SPA (в тестах не нужен).
- `api/api.ts`: **все доменные типы** (`Track`, `Album`, `Artist`, `Listen`, `RewindStats`, `PaginatedResponse`, ...) и **28 вызовов `fetch`**. Новый код частично использует хелпер `apiFetch(path, params)` с `handleJson`, старые функции делают `fetch(...).then(r => r.json())` без проверки `r.ok` (например, `search`, `getCfg`, `getAlbum`). `handleJson` при ошибке читает `err.error`.
- Прямые `fetch` вне `api/api.ts` (кроме `AppProvider`): `routes/MediaItems/{Artist,Album,Track}.tsx`, `routes/Charts/{AlbumChart,ArtistChart,TrackChart,Listens}.tsx`, `routes/RewindPage.tsx`, `routes/WorldMapPage.tsx` (2), `components/modals/EditModal/ArtistManager.tsx` (4), `components/modals/EditModal/SetVariousArtist.tsx`, `components/modals/ExportModal.tsx`.

### Провайдеры, состояние и браузерные API

✅ Что важно для тестов:

- **`AppProvider`** (`app/providers/AppProvider.tsx`):
  - при монтировании делает 4 запроса: `/apis/web/v1/user`, `/apis/web/v1/first-activity`, `getCfg()` (`/apis/web/v1/config`), и **внешний** `https://api.github.com/repos/gabehf/koito/releases/latest` (проверка обновления);
  - **блокирует рендер** (`return null`), пока `user === undefined || defaultTheme === undefined`;
  - у `getCfg()` нет `.catch`: при ошибке `/config` `defaultTheme` навсегда остаётся `undefined` — приложение покажет пустой экран (потенциальный дефект, который легко поймать тестом);
  - контекст `AppContext` не экспортирован — снаружи доступны только `useAppContext` и `AppProvider`; подменить значение в тесте без MSW-заглушек всех 4 запросов сейчас нельзя.
- **`ThemeProvider`** (`app/providers/ThemeProvider.tsx`): читает/пишет `localStorage` (`theme`, `custom-theme`, `bgcolor`), ставит `data-theme` на `document.documentElement`, вызывает `useAppContext().defaultTheme` (значит требует `AppProvider`).
- **`PeriodSelector`**: кеширует выбор в `localStorage` по `window.location.pathname`; `PeriodControls` навигирует через `useNavigate`/`useLocation` (query-параметры `period`, `year`, `month`, `week`, `page`).
- **Браузерные API вне React-контекста**:
  - `color.js` (`average`) в `MediaLayout` и `ChartLayout` (получение цвета из изображения — в jsdom нет canvas/загрузки картинок);
  - `ResizeObserver` в `ActivityGrid`;
  - `window.matchMedia` в `Popup`;
  - `window.location.reload()` в `LoginForm`, `Account`, `MediaLayout`, `ImageReplaceModal`, `MergeModal`, `AliasManager`, `ArtistManager` и др.;
  - `navigator.clipboard` / `document.execCommand` в `ApiKeysModal`;
  - `URL.createObjectURL` в `ExportModal`;
  - порталы в `document.body` (`Modal`, `SearchModal`), слушатели `keydown`/`mousedown`, `useDeferredValue` в `SearchModal`, анимации закрытия 100 мс;
  - `recharts` в `InterestGraph`; `downshift` в `ComboBox`/`MergeComboBox`; `@radix-ui/react-tabs` в `SettingsModal`.
- **Чистые модули**, уже пригодные для юнит-тестов без DOM: `app/utils/worldMap.ts` (`getMapCountries` — явно написан как чистая SSR-безопасная функция), `countryName.ts`, `utils/utils.ts` (кроме `toLocale*`-зависимостей), `tz.ts` (проверяет `typeof window`).

### Что из этого следует для тестов

- ✅ SPA-режим означает, что `clientLoader`-ы выполняются в браузерном окружении — их можно вызывать как обычные функции в тестах (node или jsdom) и/или монтировать маршрут через memory-router.
- ✅ Нет серверных `loader`/`action` и `Route.*`-типизированных компонентных пропсов (в `root.tsx` только `import type { Route }`), что снижает риск конфликта с `createRoutesStub`.
- ✅ Для smoke-теста приложения придётся обрабатывать 4 стартовых запроса (включая внешний GitHub API) и блокирующий рендер `AppProvider`.
- ⚠️ Прямые `fetch('/apis/...')` с относительными URL в jsdom/Node — известная зона проблем (разрешение относительного URL зависит от окружения и обвязки `Request`/`fetch`); нужен либо базовый URL в API-клиенте, либо проверенный setup. Подробнее в [рисках](#риски-и-зависимости).
- ⚠️ Компоненты, использующие `AppContext`/`ThemeContext`/router hooks/React Query, требуют общего wrapper-а и/или MSW-заглушек.

---

## Стек и конфигурация тестов

### Выбор пакетов и версии

✅ Версии проверены в npm registry 19.12.2026 (последние опубликованные):

| Пакет | Версия | Зачем | Peer / engines (проверено) |
| --- | --- | --- | --- |
| `vitest` | `5.1.2` | раннер + Vite-трансформация | `vite: ^6.4.0 \|\| ^7.0.0 \|\| ^8.0.0`; `node: ^22.12.0 \|\| ^24.0.0 \|\| >=26.0.0` |
| `@vitest/coverage-v8` | `5.1.2` | покрытие (v8) | `vitest: 5.1.2` |
| `jsdom` | `31.3.0` | DOM-окружение | `node: ^22.22.2 \|\| ^24.15.0 \|\| >=26.0.0` |
| `@testing-library/react` | `16.3.3` | рендер/запросы | `react: ^18 \|\| ^19`, `react-dom: ^18 \|\| ^19`, `@testing-library/dom: ^10.0.0` |
| `@testing-library/dom` | `10.4.2` | обязательный peer для RTL 16 | `node: >=18` |
| `@testing-library/user-event` | `14.6.15` | пользовательские события | `@testing-library/dom: >=7.21.4` |
| `@testing-library/jest-dom` | `8.0.0` | матчеры DOM | `vitest: >=5 <6`, `@testing-library/dom: >=10 <11`; `node: >=22` |
| `msw` | `3.0.12` | мок HTTP на сетевом уровне | `vite: >=6`, `typescript: >=5.9`, `node: >=22.12.0` |

Выводы:

- ✅ Vitest 5 требует Vite `>= 6.4.0` и Node `>= 22.12.0` ([анонс Vitest 5](https://vitest.dev/blog/vitest-5)); установленный Vite `8.4.4` входит в диапазон peer-зависимостей, локальный Node `24.15.0` подходит. `@testing-library/jest-dom@8` требует именно Vitest 5 (`>=5 <6`) — версии нужно ставить вместе ([jest-dom README, With Vitest](https://github.com/testing-library/jest-dom#with-vitest)).
- ⚠️ `jsdom@31.3.0` требует Node `^22.22.2 || ^24.15.0 || >=26`. Локально ровно `24.15.0` (минимально допустимая версия). В CI `.nvmrc` содержит `24`, а `actions/setup-node` ставит последний релиз 24.x — на 19.12.2026 это должно быть `>= 24.15.0`, но если CI/локальная машина зафиксирует более старый 24.x, jsdom не запустится. Стоит зафиксировать в `.nvmrc` минимум `24.15.0` или проверить фактическую версию в CI (⚠️ не проверялось).
- ✅ `@testing-library/react@16` требует отдельно установленный `@testing-library/dom` ([RTL README, Installation](https://github.com/testing-library/react-testing-library#installation)).
- 💡 `@vitejs/plugin-react` для тестов **не обязателен**: Vite 8 сам трансформирует TSX по `tsconfig.json` (`jsx: "react-jsx"`); плагин нужен для Fast Refresh/React Compiler, в Vitest они не требуются. ⚠️ Если в спайке JSX-трансформация или React 19 automatic runtime дадут сбой, добавить `@vitejs/plugin-react@6.3.1` (peer `vite ^8.0.0`).
- 💡 Ставить пакеты только в `devDependencies` пакета `@koito/web` (монорепо pnpm workspace, корневой `package.json` не трогать). Прод-сборка/Docker используют `pnpm install --frozen-lockfile --filter @koito/web...`, devDeps в прод-образ не попадают по смыслу сборки, но lockfile обновится (✅ структура подтверждена по `Dockerfile`).

### jsdom или happy-dom

💡 **Выбор: `jsdom`.**

- ✅ Vitest: `happy-dom` считается быстрее, но «lacks some API» ([Vitest, Test Environment](https://vitest.dev/guide/environment)).
- ✅ В экосистеме MSW есть известная проблема с `happy-dom` и `fetch(Request)`: happy-dom не поддерживает `Request` как вход `fetch`, из-за чего возникают `TypeError: Failed to parse URL from [object Request]` (обсуждение в [mswjs/msw#2191](https://github.com/mswjs/msw/issues/2191)).
- ✅ `jsdom` — дефолтный выбор в официальных примерах Testing Library/MSW для Vitest, лучше покрывает DOM-семантику (фокус, события, порталы). Недостающие API (`ResizeObserver`, `matchMedia`, canvas, clipboard) всё равно придётся полифилить/мокать в обоих окружениях — см. [таблицу](#недостающие-api-jsdom-и-моки).
- 💡 Если скорость станет проблемой на больших наборах, можно позже ввести отдельные проекты Vitest (node для `api/` и `utils/`, jsdom для UI) — см. [projects](https://vitest.dev/guide/projects). Начинать с одного jsdom-конфига проще.

### Конфигурация Vitest

✅ По [документации Vitest](https://vitest.dev/config/): если есть `vite.config.ts`, Vitest читает его; но при наличии `vitest.config.ts` он имеет приоритет и **полностью перекрывает** конфиг Vite (плагины и `resolve` из `vite.config.ts` перестают действовать). Альтернативы — условно включать плагины по `process.env.VITEST` или `mergeConfig`, но тогда в тесты попадёт `reactRouter()`.

⚠️ **`reactRouter()` в Vitest включать не следует.** Официальная документация React Router 7 по тестированию не даёт рецепта для Vitest; в сообществе и старых документациях Remix/RR Vite-плагин описан как предназначенный только для dev-сервера и сборки приложения, а не для Vite-based инструментов вроде Vitest/Storybook; при включении в Vitest сообщают об ошибках вида «React Router Vite plugin can't detect preamble» / «requires the use of a Vite config file». Это не проверялось на нашей версии 7.18.8 — поэтому **отдельный `vitest.config.ts` без `reactRouter()`** является способом вообще обойти вопрос.

💡 Предлагаемый `apps/web/vitest.config.ts`:

```ts
import { vanillaExtractPlugin } from "@vanilla-extract/vite-plugin";
import { defineConfig } from "vitest/config";

export default defineConfig({
  // Не мержим vite.config.ts: там reactRouter() (не для Vitest) и tailwindcss() (в тестах не нужен).
  plugins: [vanillaExtractPlugin()],
  resolve: {
    // Как в vite.config.ts. ⚠️ Проверить, что резолвятся и "~/*", и baseUrl-импорты вида "api/api";
    // если baseUrl не подхватится — fallback на уже установленный vite-tsconfig-paths.
    tsconfigPaths: true,
  },
  test: {
    environment: "jsdom",
    environmentOptions: {
      jsdom: { url: "http://localhost:3000" },
    },
    setupFiles: ["./test/setup.ts"],
    include: ["app/**/*.{test,spec}.{ts,tsx}", "api/**/*.{test,spec}.{ts,tsx}", "test/**/*.{test,spec}.{ts,tsx}"],
    css: false,
    restoreMocks: true,
    // globals: false (по умолчанию) — импортируем describe/it/expect/vi из "vitest" явно.
    coverage: {
      provider: "v8",
      reporter: ["text", "html", "json-summary"],
      include: ["app/**/*.{ts,tsx}", "api/**/*.ts"],
      exclude: [
        "app/entry.client.tsx",
        "app/entry.server.tsx",
        "app/routes.ts",
        "app/data/**",
        "app/styles/**",
        "app/components/icons/**",
        "**/*.d.ts",
        "**/*.test.{ts,tsx}",
      ],
      // Пороги включать после накопления базовой линии; см. раздел Coverage.
      thresholds: { lines: 0, functions: 0, branches: 0, statements: 0 },
    },
  },
});
```

Пояснения и непроверенные места:

- ✅ `environment: "jsdom"` и `environmentOptions.jsdom.url` — штатные опции ([environment](https://vitest.dev/config/environment), [environmentOptions](https://vitest.dev/config/environmentoptions)).
- ✅ `setupFiles` выполняются перед каждым тестовым файлом в том же процессе ([setupFiles](https://vitest.dev/config/setupfiles)).
- ✅ `globals: false` по умолчанию; при `globals: true` нужно добавить `vitest/globals` в `tsconfig.json#compilerOptions.types`, а Testing Library полагается на глобальный `afterEach` для авто-cleanup ([globals](https://vitest.dev/config/globals)). 💡 Без глобальных переменных меньше сюрпризов для oxlint/typescript, поэтому в примере `globals` выключены, а `cleanup()` вызывается явно в `test/setup.ts`. ⚠️ Если решите включить `globals: true` — проверить, что oxlint не ругается на глобалы, и добавить типы в `tsconfig.json`.
- ⚠️ `resolve.tsconfigPaths: true` в отдельном конфиге: Vite-документация говорит про `paths` из tsconfig ([Vite resolve.tsconfigPaths](https://vite.dev/config/shared-options.html)); в проекте также используются импорты по `baseUrl` (`api/api`). Проверить в спайке; fallback — `vite-tsconfig-paths` (уже в devDependencies).
- ✅ `css: false` отключает обработку CSS (CSS-импорты заменяются пустыми строками) ([css option](https://vitest.dev/config/css)).
- 💡 `restoreMocks: true` — авто-восстановление `vi.spyOn`/`vi.fn` между тестами; при необходимости также `clearMocks`/`mockReset`.

💡 Пример `apps/web/test/setup.ts` (эскиз, не запускался):

```ts
import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterAll, afterEach, beforeAll, vi } from "vitest";

import { server } from "./mocks/server";

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));

afterEach(() => {
  cleanup();
  server.resetHandlers();
  localStorage.clear();
  document.documentElement.removeAttribute("data-theme");
  vi.restoreAllMocks();
});

afterAll(() => server.close());

// jsdom: недостающие API
if (!window.matchMedia) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: true,
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }));
}

if (!globalThis.ResizeObserver) {
  class ResizeObserverStub {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  globalThis.ResizeObserver = ResizeObserverStub as unknown as typeof ResizeObserver;
}

// color.js тянет canvas/Image — в jsdom не работает; см. раздел рефакторинга
vi.mock("color.js", () => ({
  average: vi.fn().mockResolvedValue([128, 128, 128]),
}));
```

⚠️ `onUnhandledRequest: "error"` сразу поймает забытые запросы, в том числе внешний запрос к GitHub API из `AppProvider` — для него нужен handler (или рефакторинг, см. ниже). ⚠️ Глобальный `vi.mock("color.js")` — временное решение для спайка; целевое — вынести `average` в тонкую обёртку и мокать её (раздел 6).

### React Router 7 в тестах

✅ Официальная документация (снимок для установленной версии `react-router@7.18.8` лежит в `apps/web/node_modules/react-router/docs/start/framework/testing.md`, онлайн — [React Router Testing](https://reactrouter.com/start/framework/testing)):

- Для компонентов, использующих router-контекст (`useLoaderData`, `useActionData`, `<Link>`, `useLocation` и т.п.), предоставляется `createRoutesStub(routes)` ([API](https://reactrouter.com/api/utils/createRoutesStub)). Он принимает массив объектов-маршрутов с `Component`, `loader`, `action`, `HydrateFallback`, `ErrorBoundary`, `path`/`index`/`children`; возвращает компонент, принимающий `initialEntries`, `initialIndex`, `hydrationData`.
- Документация **прямо предупреждает**: `createRoutesStub` предназначен для юнит-тестирования переиспользуемых компонентов с router-контекстом. Он «не предназначен (и, возможно, несовместим)» с прямым тестированием route-компонентов, типизированных через `Route.*` из framework mode — из-за несовпадения типов `matches`/`loaderData`. Для тестирования маршрутов целиком документация рекомендует интеграционные/E2E-тесты (Playwright, Cypress) против запущенного приложения.
- ✅ В нашем коде `Route.*` не используется в пропсах (в `root.tsx` только `import type { Route } from "./+types/root"`), поэтому типового конфликта из документации быть не должно. Но это всё равно **отступление от официальной рекомендации**, помечаем ⚠️.

💡 Как тестировать маршруты в Vitest, если очень нужно (и как проверить в спайке):

1. **`clientLoader`-ы как обычные функции** — самый дешёвый и надёжный путь: у нас 8 `clientLoader`-ов (`Artist`, `Album`, `Track`, `AlbumChart`, `ArtistChart`, `TrackChart`, `Listens`, `RewindPage`). Их можно вызывать напрямую:
   ```ts
   const data = await clientLoader({ request: new Request("http://localhost/listens?page=2"), params: {}, context: {} as never });
   ```
   и проверять результат/выброшенный `Response` с MSW или моком API-функции. ⚠️ `createRoutesStub` здесь не нужен, роутер не нужен; сигнатура `LoaderFunctionArgs` совместима.
2. **Маршрут целиком (smoke/integration)** — собрать `createRoutesStub` из route-модулей вручную, замапив `clientLoader` → `loader` (в `StubRouteObject` поля `clientLoader` нет, есть только `loader` — ✅ проверено по типам `index.d.ts`). Пример эскиза:
   ```tsx
   import { createRoutesStub } from "react-router";
   import * as HomeRoute from "~/routes/Home";
   import * as AlbumRoute from "~/routes/MediaItems/Album";

   const Stub = createRoutesStub([
     { path: "/", Component: HomeRoute.default },
     { path: "/album/:id", Component: AlbumRoute.default, loader: AlbumRoute.clientLoader },
     // ...
   ]);
   render(<Stub initialEntries={["/album/1"]} />);
   ```
   ⚠️ В спайке проверить: (а) что `loader: AlbumRoute.clientLoader` вызывается и данные попадают в `useLoaderData`; (б) что `fetcher.load("/chart/top/albums?...")` из `ChartLayout` находит маршрут в stub-дереве и возвращает данные (`ChartLayout` читает `fetcher.data?.[endpoint]`, где `endpoint = "chart/top/albums"` — это выглядит как потенциальный баг/несоответствие ключа, тест может это вскрыть); (в) как ведёт себя `ErrorBoundary` при выброшенном `Response`.
3. **Дублирование таблицы маршрутов** — если строить stub вручную, список путей нужно синхронизировать с `app/routes.ts`. 💡 Можно либо держать helper в `test/router.tsx` с явным списком (12 маршрутов — немного), либо попробовать импортировать `app/routes.ts` и сопоставить `file` с модулями через `import.meta.glob` — ⚠️ не проверялось, `@react-router/dev/routes` может требовать плагин. Начать с явного списка.
4. **Официально-совместимая альтернатива для будущего**: Playwright E2E против запущенного Koito (реальный Go-бэкенд, роутер, SPA-навигация, авторизация, редиректы). В этот документ не входит, но именно она закрывает то, что официально не рекомендуется делать через `createRoutesStub`.

### React Query и общий wrapper

✅ Сейчас `QueryClient` создаётся один раз на модуль в `root.tsx`, поэтому кэш запросов живёт между рендерами и тестами. Для тестов это источник протеканий состояния.

💡 Рекомендация (подтверждается [TanStack Query Testing guide](https://tanstack.com/query/latest/docs/framework/react/guides/testing)):

- Для каждого теста — **новый `QueryClient`** с `defaultOptions.queries.retry = false` (иначе ошибки ждут ретраев и тесты тормозят/флакают), `gcTime: 0`, при необходимости `staleTime: Infinity` для детерминизма.
- Общий helper `test/render.tsx` (см. [структуру](#структура-каталогов)):

```tsx
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, type RenderOptions } from "@testing-library/react";
import { createRoutesStub } from "react-router";

export function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, staleTime: Infinity } },
  });
}

export function renderWithRouter(
  Component: React.ComponentType,
  opts: { route?: string; path?: string; loader?: () => unknown } = {},
) {
  const queryClient = createTestQueryClient();
  const Stub = createRoutesStub([{ path: opts.path ?? "/", Component, loader: opts.loader }]);
  const result = render(
    <QueryClientProvider client={queryClient}>
      <Stub initialEntries={[opts.route ?? "/"]} />
    </QueryClientProvider>,
  );
  return { queryClient, ...result };
}
```

- Для компонентов, которым нужен `AppContext` (почти все страницы), варианты: (а) оборачивать в `AppProvider` + MSW-хендлеры `/user`, `/config`, `/first-activity`, GitHub — честно, но 4 запроса на каждый тест; (б) после рефакторинга экспортировать `AppContext`/провайдер значения и передавать фикстуру `{ user, firstActivity, defaultTheme, ... }` напрямую — быстрее и точнее для юнит-тестов. 💡 Рекомендую (б) как целевое состояние, (а) — для интеграционных и smoke-тестов.

### vanilla-extract и CSS

- ✅ В коде используются `.css.ts` (`app/styles/themes.css.ts`, `vars.css.ts`) и импорты вида `import { themes } from "~/styles/themes.css"`: JS-значения (`themes`, `themeVars`) реально нужны `ThemeProvider` и `ThemeSwitcher`; классы/цвета CSS в тестах не проверяем.
- ⚠️ В отдельном `vitest.config.ts` нужен `vanillaExtractPlugin()`, чтобы Vite резолвил/компилировал `.css.ts`. С `css: false` сами CSS-файлы не обрабатываются, но JS-экспорты `.css.ts` должны остаться. Это требует проверки в спайке (совместимость `@vanilla-extract/vite-plugin@5.2.6` с Vitest 5/Vite 8).
- ✅ Tailwind-плагин в тестах не нужен: классы — обычные строки в JSX, CSS-файлы не загружаются (`css: false`); проверять наличие Tailwind-классов не следует (это детали реализации).
- 💡 Fallback, если плагин даст сбой: `vi.mock("~/styles/themes.css", ...)` с фикстурой `themes` (но тогда проверка ThemeProvider будет проверять мок, поэтому лучше сначала попробовать плагин).
- ✅ Официальная документация vanilla-extract по Vite-интеграции: [vanilla-extract + Vite](https://vanilla-extract.style/documentation/integrations/vite/).

### MSW или ручной mock fetch

💡 **Выбор: MSW 3 (`msw/node`)** для интеграционных/маршрутных/компонентных тестов с данными; точечный `vi.fn()` для `fetch` — только для юнит-тестов самого API-клиента (сериализация query-параметров, обработка ошибок).

Обоснование и факты:

- ✅ Testing Library в официальном примере прямо рекомендует MSW вместо стабов `window.fetch` ([RTL Example](https://testing-library.com/docs/react-testing-library/example-intro)).
- ✅ Для Node.js тестов MSW предоставляет `setupServer` из `msw/node`; типовой setup с хуками Vitest: `beforeAll(() => server.listen())`, `afterEach(() => server.resetHandlers())`, `afterAll(() => server.close())` ([MSW Node.js](https://mswjs.io/docs/integrations/node/), [MSW Vitest](https://mswjs.io/docs/integrations/vitest/)).
- ✅ MSW в Node-тестах требует базовый URL для относительных путей: относительные предикаты резолвятся от `location.href` в jsdom, а в Node `location` нет ([MSW Intercepting requests](https://mswjs.io/docs/http/intercepting-requests/)). В jsdom `environmentOptions.jsdom.url = "http://localhost:3000"` даёт `location.href`; но в реальных запросах участвует `fetch`/`Request` из Node/Vitest, поэтому надёжнее:
  - 💡 в API-клиенте строить абсолютный URL от `window.location.origin` (одинаково работает в браузере и jsdom, снимает вопросы разрешения относительных URL);
  - в хендлерах MSW использовать абсолютный URL (`http://localhost:3000/apis/web/v1/...`) или wildcard (`*/apis/web/v1/...`) — ⚠️ проверить в спайке, какой вариант стабильно матчится.
- 💡 Плюсы MSW против `vi.fn(fetch)`: компоненты делают несколько параллельных запросов (Home делает ~6–8), важно проверять метод/URL/query/тело; MSW ловит неожидаемые запросы (`onUnhandledRequest: "error"`), позволяет имитировать 500/сетевую ошибку через `HttpResponse.error()`, переопределять хендлеры на тест (`server.use(...)`). Ручной мок `fetch` для таких сценариев хрупок (порядок вызовов, forgot mock).
- ✅ Пример хендлера MSW 3 (эскиз):
  ```ts
  import { http, HttpResponse } from "msw";

  export const handlers = [
    http.get("*/apis/web/v1/user", () => HttpResponse.json({ error: "unauthorized" })),
    http.get("*/apis/web/v1/config", () => HttpResponse.json({ default_theme: "yuu" })),
    http.get("*/apis/web/v1/first-activity", () => HttpResponse.json({ time: "2024-01-01T00:00:00Z" })),
    http.get("https://api.github.com/repos/gabehf/koito/releases/latest", () =>
      HttpResponse.json({ tag_name: "0.0.0" }),
    ),
  ];
  ```
  ⚠️ Обратите внимание: `AppProvider` считает пользователя залогиненным, если `data.error` ложно; для фикстуры гостя можно вернуть `{ error: "..." }` или `null` (⚠️ проверить, как ведёт себя `res.json()` при `204`/пустом теле — сейчас код всегда ждёт JSON). Ответы GitHub API обязательны только потому, что `AppProvider` его дергает; в перспективе этот запрос лучше изолировать/мокать на уровне модуля.

### Недостающие API jsdom и моки

| API / поведение | Где используется | Проблема в jsdom | Решение |
| --- | --- | --- | --- |
| `window.matchMedia` | `components/Popup.tsx` | не реализовано в jsdom (⚠️ проверить в jsdom 31) | stub в `setup.ts` (возвращает `matches`, `addEventListener`) |
| `ResizeObserver` | `components/ActivityGrid.tsx` | отсутствует | stub-класс в `setup.ts`; для тестов ширины — вызывать сохранённый callback/мокать `getBoundingClientRect` |
| canvas/`Image` (`color.js.average`) | `MediaLayout`, `ChartLayout` | jsdom не рисует canvas и не грузит изображения | вынести в util и мокать; временно `vi.mock("color.js")` |
| `window.location.reload` | `LoginForm`, `Account`, `MediaLayout`, `ImageReplaceModal`, `MergeModal`, `AliasManager`, `ArtistManager` | навигация jsdom не реализована (ошибка «Not implemented») | рефакторинг: `reloadPage()` из `utils/browser.ts`, в тестах `vi.spyOn`/`vi.mock` |
| `navigator.clipboard` | `ApiKeysModal` (есть fallback на `document.execCommand`) | clipboard отсутствует; `execCommand` не реализован | `userEvent.setup()` подменяет clipboard; fallback-ветку тестировать с моком `document.execCommand` |
| `URL.createObjectURL`/`revokeObjectURL` | `ExportModal` | отсутствуют в jsdom | stub в тесте или отложить тест экспорта до рефакторинга |
| `Intl.Locale.prototype.getWeekInfo` | `ActivityGrid` | в Node 24/ICU вероятно есть; код уже обёрнут в try/catch | проверить; при необходимости стабилизировать дату через `vi.setSystemTime` |
| Таймеры/даты | `RewindPage`, `ActivityGrid`, `WorldMapPage` (15 с backfill), `Modal`/`SearchModal` (100 мс) | зависимость от текущей даты/реального времени | `vi.setSystemTime` (лучше, чем полные fake timers, чтобы не ломать React Query/анимации); для backfill — управляемые фикстуры |
| `getBoundingClientRect` | `MergeComboBox`, `ActivityGrid`, `ApiKeysModal` | возвращает нули | для логики позиционирования не критично; при необходимости мокать |
| `document.cookie` | `tz.ts` (`initTimezoneCookie`) | работает в jsdom | чистить cookies/проверять отдельным тестом |

---

## Стратегия и порядок покрытия

### Принципы и что не тестировать

💡 Принципы:

1. **Сверху вниз, от общего к частному**: сначала доказать, что приложение монтируется и ключевые пользовательские пути работают на моках API; затем углубляться в компоненты и чистые функции. Не начинать с сотни юнит-тестов кнопок.
2. **Поведение пользователя, а не реализация**: запросы по ролям/лейблам (`getByRole`, `getByLabelText`), сценарии через `userEvent.setup()`, а не проверка классов, состояния или количества рендеров. Приоритет селекторов — [Testing Library Queries](https://testing-library.com/docs/queries/about/#priority).
3. **Тестировать риски и ценность**: центральный API-контракт, загрузка приложения, навигация/поиск, ошибки/пустые состояния, админские мутации; не дублировать один сценарий на каждом уровне.
4. **Ошибки и пустые состояния — часть сценария**: у компонентов с React Query есть `isPending`/`isError`/`Nothing to show` — это дешёвые и ценные кейсы.
5. **Без snapshots** (или почти без них): снимки разметки хрупки при редизайне и не проверяют поведение. Исключение — редкий точечный snapshot для чистой функции, но обычно хватает явных ожиданий.
6. **Детерминизм**: фиксированное время (`vi.setSystemTime`), фикстуры-типы из `api/api.ts`, свежий `QueryClient`, явные MSW-хендлеры, `onUnhandledRequest: "error"`.

Что **не** стоит тестировать в Vitest:

- визуал/скриншоты/точные цвета и тему (визуальная регрессия — отдельный инструмент, например Playwright);
- CSS, Tailwind-классы, сгенерированные class name vanilla-extract;
- внутренности SVG-графиков recharts и `d3-geo` (проверяем доступный заголовок/данные/отсутствие ошибки, а не геометрию);
- `entry.client.tsx`, `entry.server.tsx`, `routes.ts`, сгенерированные `.react-router/types`, статические данные `app/data/*.json` (кроме функции `getMapCountries`, которую можно проверить как контракт);
- полноценный E2E-сценарий логина с cookie/бэкендом, реальные загрузки изображений `/image/...`, сетевые запросы к GitHub API (всё это — либо MSW-фикстуры, либо будущий Playwright против реального Go-сервера);
- `window.location.reload()`-навигацию как таковую (проверяем, что вызван наш `reloadPage`, а не перезагрузку jsdom).

### Этапы и приоритеты

| Фаза | Что делаем | Зачем / критерий выхода |
| --- | --- | --- |
| **0. Инфраструктурный спайк** | devDeps, `vitest.config.ts`, `test/setup.ts`, `test/render.tsx`, MSW-сервер и базовые хендлеры; 3 теста: утилиты, `apiFetch`, smoke `Home` (или старт приложения) | Доказать связку Vitest 5 + Vite 8 + React 19 + jsdom + vanilla-extract + MSW + `createRoutesStub`. Выход: `pnpm --filter @koito/web test` зелёный, typecheck/lint/fmt зелёные |
| **1. Фундамент (без UI-роутинга)** | `utils/utils.ts`, `utils/countryName.ts`, `utils/worldMap.ts`, `tz.ts`; `api/api.ts` (`apiFetch`, `handleJson`, контракты эндпоинтов через MSW/fetch-мок); прямые тесты `clientLoader`-ов (8 шт.); тест `AppProvider` (успешная загрузка / `/config` 500) | Дешёвые быстрые тесты, фиксируют контракт загрузки и ловят баги вроде «пустой экран при ошибке config». Выход: покрыты API-клиент, утилиты, загрузчики; базовый coverage снят |
| **2. Ключевые пользовательские сценарии** | Интеграционные тесты на app shell/маршруты через `createRoutesStub` + MSW: Home smoke, поиск, медиа-страницы, графики/пагинация, rewind, world-map, redirects, настройки/тема/авторизация | Главная ценность: ловят поломки на стыках провайдеров, роутинга, React Query и API. Выход: все 12 маршрутов хотя бы на happy path + ключевые error/empty |
| **3. Компоненты** | Интерактивные и разделяемые компоненты: `Modal`, `SearchModal`, `AsyncButton`, `PeriodSelector`/`PeriodControls`, `ActivityGrid`, `ListensTable`, `TopItemList`, `ComboBox`/`MergeComboBox`, `ImageDropHandler`, `AliasManager`, `ArtistManager`, `ApiKeysModal`, `ThemeSwitcher` | Углубление в сложную логику/клавиатуру/фокус/формы. Выход: компоненты с ветвлениями покрыты, дублирующие сценарии с фазой 2 не размножаем |
| **4. Поддержка и углубление** | Пороги покрытия (ratchet), при необходимости split на node/jsdom проекты, Playwright E2E отдельно, visual regression отдельно | Устойчивость и скорость. Выход: стабильный CI-гейт, понятные правила что/как тестировать |

### Порядок по маршрутам и сценариям

| Приоритет | Сценарий / маршрут | Уровень и инструменты | Заметки и риски |
| --- | --- | --- | --- |
| **P0** | Boot приложения + Home (`/`) | Smoke: `AppProviders`/страница Home + MSW (`user`, `config`, `first-activity`, GitHub, stats, activity, top\*, listens, now-playing) | Проверяет провайдеры, React Query, vanilla-extract, JSON-импорт `package.json` в `AppProvider`, блокирующий рендер. Самый рискованный для инфраструктуры тест — делать первым |
| **P0** | API-слой и `clientLoader`-ы | Юнит: `apiFetch`, `handleJson`, каждый эндпоинт; прямые вызовы loader-функций | Быстро, стабильно, ловит несоответствия URL/методов/ошибок. Лучше в `// @vitest-environment node` для чистой части или в jsdom |
| **P1** | Медиа-страницы: `/artist/:id`, `/album/:id`, `/track/:id` | Интеграция: `createRoutesStub` + loader + MSW (`artist/album/track`, `top/tracks`, `listens`, `now-playing`, `interest`) | Для `/track/:id` проверить цепочку track → album и ошибку на любом шаге. `color.js` замокать |
| **P1** | Rewind (`/rewind`) | Интеграция + `vi.setSystemTime`: месячный/годовой режим, параметры `?year=&month=`, недоступные будущие месяцы и месяцы до `firstActivity`, переключение «Show time listened?» | Много логики дат (`parseParams`, `getRewindParams`, `isFuture`, `isBeforeFirstActivity`); фиксируйте системное время |
| **P1** | Поиск (`SidebarSearch` / `SearchModal`) | Интеграция/компонент: открытие, ввод запроса → `/apis/web/v1/search?q=`, результаты, выбор → навигация, закрытие Escape/кликом вне, пустой/ошибочный ответ | `useDeferredValue`, портал в `body`, слушатели на `document`; использовать `findBy*`, не полагаться на синхронность |
| **P1** | Настройки и тема (Sidebar Settings → `SettingsModal`, вкладка Appearance) | Интеграция: открытие по клику и клавише `\`, вкладки Radix, выбор темы → `data-theme`/`localStorage`, закрытие modal по Escape/оверлею | Проверить, нужен ли `ResizeObserver` для Radix Tabs (⚠️); не проверять CSS-цвета |
| **P1/P2** | Графики: `/chart/top/{albums,artists,tracks}`, `/listens` | Интеграция: загрузка страницы 1, кнопки Next/Prev, disabled-состояния, `PeriodControls` (обновление query-параметров), удаление listen | `ChartLayout` использует `useFetcher().load`; ⚠️ проверить поведение под `createRoutesStub` и возможный баг с ключом `fetcher.data?.[endpoint]` |
| **P2** | World map (`/world-map`) | Интеграция + юнит `utils/worldMap.ts`: загрузка `artist-countries`, выбор страны → запрос артистов, поиск/пагинация, состояния `unknown`, `pending_artist_count`/`country_backfill_active` | Два `useEffect` с `AbortController`, таймер 15 с; в фикстурах избегать бесконечного backfill или использовать fake timers |
| **P2** | Redirects (`/redirects`) | Интеграция: список, фильтры all/active/paused, переключатель enabled → PATCH, удаление с подтверждением → DELETE, busy/error-состояния | Проверяет админские мутации без реального бэкенда; таймер сброса подтверждения 3 с |
| **P2** | Авторизация и админ-модалки (`LoginForm`, `Account`, `ApiKeysModal`, `ExportModal`, `EditModal`, `MergeModal`, `DeleteModal`, `AddListenModal`, `TrackMergeModal`, `ImageReplaceModal`) | Интеграция/компоненты с MSW: успех/ошибка логина, logout, обновление пользователя, создание/удаление ключа, копирование, merge/delete запросы | После рефакторинга `reloadPage`/экспорта; проверить видимость админ-элементов при `user` и без; формы и валидация — отличные кандидаты для `userEvent` |
| **P2/P3** | Компоненты общего назначения | Юнит/компонент: `PeriodSelector`, `PeriodControls`, `AsyncButton`, `Modal`, `SearchResultItem`, `TopItemList`, `ListensTable`, `ComboBox`, `MergeComboBox`, `ImageDropHandler`, `WorldMap` (компонент), `ThemeSwitcher` | Только там, где есть логика/ветвления; чисто презентационные (иконки, `Footer`, скелетоны) не тестировать |
| **P2/P3** | `ThemeHelper` (`/theme-helper`) | Низкий приоритет: вспомогательная страница | Покрыть только если используется в разработке/пользователями |
| **P3** | Сквозные сценарии в реальном браузере | Playwright (отдельный трек) | Авторизация с реальными cookie, SPA-навигация, загрузки изображений, редиректы, визуал |

---

## Структура, скрипты, CI и coverage

### Структура каталогов

💡 Предлагаемая структура `apps/web`:

```text
apps/web/
  vitest.config.ts              # отдельный конфиг, без reactRouter()
  test/
    setup.ts                    # jest-dom, cleanup, MSW lifecycle, polyfills, глобальные моки
    render.tsx                  # renderWithProviders / renderWithRouter, createTestQueryClient
    router.tsx                  # сборка createRoutesStub из route-модулей (clientLoader -> loader)
    mocks/
      server.ts                 # setupServer(...handlers)
      handlers.ts               # дефолтные MSW-хендлеры (включая GitHub API)
      fixtures/                 # типизированные фикстуры ответов API
    integration/                # smoke/сценарные тесты уровня приложения (опционально)
  app/
    routes/.../*.test.tsx       # или тесты рядом с компонентами/в test/integration
    components/.../*.test.tsx
    utils/utils.test.ts
    utils/worldMap.test.ts
  api/
    api.test.ts
```

- 💡 Юнит/компонентные тесты — рядом с кодом (`*.test.ts(x)`), общие инфраструктурные и интеграционные — в `test/`. Это упрощает навигацию и не конфликтует с `routes.ts` (маршруты заданы явно, тестовые файлы в него не попадают).
- ✅ `tsconfig.json` уже включает `**/*`, поэтому тесты и `test/` попадут в `tsc` (`make web.typecheck`). Нужно будет убедиться, что типы `vitest`/`@testing-library/jest-dom` видны (см. [конфигурацию](#конфигурация-vitest)).
- 💡 Имена: `*.test.ts(x)`; фикстуры — `test/mocks/fixtures/*.ts` с типами `Album`, `Track`, ... из `api/api.ts` (после рефакторинга — из `api/types.ts`).

### Скрипты package.json

💡 В `apps/web/package.json`:

```json
{
  "scripts": {
    "test": "vitest run",
    "test:watch": "vitest",
    "test:coverage": "vitest run --coverage"
  }
}
```

- ✅ `vitest` без аргументов в TTY уходит в watch, в CI/не-TTY автоматически `run`; явный `vitest run` в `test` безопаснее ([CLI](https://vitest.dev/guide/cli)).
- 💡 `test:watch` — для локальной разработки; в CI использовать только `test`/`test:coverage`.

### Makefile, lefthook и CI

✅ Сейчас в `Makefile`: `web.check: web.typecheck web.lint`; `web.fmt.check` отдельно; `check: go.check web.check fmt.check`; CI-джоба `web` повторяет шаги typecheck → lint → fmt → build.

💡 Изменения в `Makefile` (минимальные, в стиле текущих целей):

```makefile
# .PHONY: добавить web.test web.test.coverage

web.check: web.typecheck web.lint web.test ## web: typecheck, lint, tests

web.test: ## vitest run
	$(PNPM) --filter $(WEB) test

web.test.coverage: ## vitest run с coverage (пороги проверяются здесь)
	$(PNPM) --filter $(WEB) test:coverage
```

- `make check` и `make all` начнут прогонять тесты (без coverage — быстро).
- В `.github/workflows/ci.yml`, джоба `web`, добавить шаг после Lint/Check formatting и до Build:

```yaml
      - name: Test
        run: make web.test.coverage

      - name: Upload coverage
        if: always()
        uses: actions/upload-artifact@v4
        with:
          name: web-coverage
          path: apps/web/coverage/
          if-no-files-found: ignore
```

(аналогично шагу `go-coverage` в джобе Go). ⚠️ Проверить, что пороги coverage не ломают CI при первом включении — начинать с 0 или с порогов ниже фактической базы.

- 💡 `.gitignore` (корневой или `apps/web/.gitignore`): добавить `coverage/` (или `apps/web/coverage/`), чтобы отчёты не попадали в git.
- 💡 `lefthook.yml`: на первом этапе тесты в pre-push **не добавлять** (или добавить только после того, как весь набор стабильно быстрый, например < 10–15 с). Текущие хуки: pre-commit — lint/fmt, pre-push — `go.vet` и `web.typecheck`. Если добавлять, то по аналогии:
  ```yaml
  web-test:
    glob: "apps/web/**/*.{ts,tsx}"
    run: make web.test
  ```
- ⚠️ `scripts/doctor.sh` не проверяет тестовые зависимости; после добавления пакетов достаточно `make web.deps`. Возможно, стоит расширить `doctor` сообщением о node-версии для jsdom (не обязательно на первом этапе).

### Coverage и пороги

✅ Vitest поддерживает `v8` и `istanbul`; по умолчанию `v8`, пакет `@vitest/coverage-v8` ставится отдельно ([Vitest Coverage](https://vitest.dev/guide/coverage), [конфиг coverage](https://vitest.dev/config/coverage)). Пороги задаются в `test.coverage.thresholds` (`lines`, `functions`, `branches`, `statements`, опционально `perFile`); проверяются при запуске с coverage.

💡 Практичная политика:

> Реализовано в T119: глобальные пороги в `apps/web/vitest.config.ts` — statements 95,
> branches 88, functions 94, lines 96 при факте 95.17 / 88.16 / 94.12 / 96.12 (101 файл /
> 499 тестов). `make web.check` и CI (`make web.test.coverage`) проверяют пороги; порядок
> обновления baseline — в [`docs/testing.md`](../testing.md).

1. **Фаза 0–1**: coverage собирать (`test:coverage`), но пороги не блокируют (0 или не задавать) — нужно увидеть реальную базу.
2. **Фаза 2**: включить глобальные пороги чуть ниже достигнутого уровня и постепенно поднимать («ratchet»). Ориентир для старта — например, `lines/functions/statements: 50`, `branches: 40` при исключении entry/static/styles/components/icons и тестовых файлов (💡 цифры — рекомендация, не факт; подстроить под фактический baseline).
3. **Не включать `perFile: true`** для всех UI-файлов — он будет требовать покрытия презентационных компонентов и провоцировать «тесты ради процента». Позже `perFile` в виде объекта можно применить только к `api/**` и `utils/**`.
4. Честно исключать из `include/exclude`: `entry.*`, `routes.ts`, `app/data/**`, `app/styles/**`, `app/components/icons/**`, `*.d.ts`, тестовые файлы, `test/**`. Иначе метрика будет разбавлена.
5. Основной сигнал качества — сценарные тесты фаз 2–3 и отсутствие флаков, а не сам процент.

---

## Что отрефакторить на фронте для тестируемости

Ниже — оценка по коду. Ничего из этого не сделано (исследование только для планирования).

| # | Что | Где сейчас | Зачем для тестов | Приоритет |
| --- | --- | --- | --- | --- |
| 1 | **Единый API-клиент**: вынести все `fetch` в `api/` (или `api/client.ts` + доменные модули), нормализовать URL через `window.location.origin`/базовый URL, единая проверка `r.ok` и разбор ошибок, единая сериализация query-параметров | `api/api.ts` (28 `fetch`), `AppProvider`, 8 `clientLoader`-ов, `WorldMapPage`, `ArtistManager`, `SetVariousArtist`, `ExportModal` | Убирает относительные URL в jsdom/Node, позволяет MSW-хендлеры на абсолютные URL, даёт один слой для контрактных тестов; уменьшает дублирование | **P0** (до основных тестов; хотя бы URL/клиент) |
| 2 | **`QueryClient` на тест**: вынести создание клиента (`createQueryClient()`), не держать singleton на уровне модуля; выделить `AppProviders`/`AppShell` из `root.tsx` | `app/root.tsx` (`const queryClient = new QueryClient()` на module scope) | Изоляция кэша между тестами, возможность рендерить приложение/страницы в тестах без импорта root и без протекания React Query | **P0** |
| 3 | **Инъектируемый `AppContext`**: экспортировать контекст/провайдер значения или разделить загрузку данных и контекст; обработать ошибку `getCfg()` (сейчас `.then` без `.catch` → пустой экран) | `app/providers/AppProvider.tsx` | Юнит-тесты компонентов с `useAppContext` без 4 сетевых запросов; тест ошибки загрузки конфига | **P0/P1** |
| 4 | **Обёртка `reloadPage()`** вместо прямых `window.location.reload()` | `LoginForm`, `Account`, `MediaLayout`, `ImageReplaceModal`, `MergeModal`, `AliasManager`, `ArtistManager` и др. | jsdom не умеет reload; в тестах проверяем вызов обёртки через мок | **P0/P1** |
| 5 | **Изоляция `color.js.average`** в util/hook (например, `useImageColor`/`extractImageColor`) | `MediaLayout`, `ChartLayout` | jsdom не поддерживает canvas/Image; мок одного модуля вместо глобального мока библиотеки | **P0/P1** |
| 6 | **Вынести `clientLoader`-логику в именованные API-функции** и типизировать результаты (сейчас ручные касты `as Album`, `as RewindStats`, `as PaginatedResponse<...>`); отделить чистый парсинг параметров (`parseParams` в Rewind, сборка query в Chart) | `routes/MediaItems/*`, `routes/Charts/*`, `RewindPage` | Лоадеры и парсеры параметров тестируются напрямую без роутера/DOM; меньше дублирования `new URL(request.url)` | **P1** |
| 7 | **Доступные имена для иконочных кнопок/контролов**: `aria-label` для стрелок Rewind, кнопки закрытия `×` в `Modal`, иконок в формах; исправить `htmlFor="kotio-remember"` vs `id="koito-remember"` в `LoginForm` | `RewindPage`, `Modal`, `LoginForm`, другие иконочные кнопки | Тесты по ролям/лейблам становятся надёжными без `data-testid`; заодно исправляется a11y | **P1** (по мере написания тестов) |
| 8 | **Моки внешних зависимостей на границе**: запрос GitHub API в `AppProvider` вынести в `checkForUpdates()` и не блокировать им UI; переключатель «ломать/не ломать» в тестах | `app/providers/AppProvider.tsx` | Тесты не должны зависеть от внешнего API; MSW-хендлер всё равно понадобится, но изоляция упрощает unit-тесты | **P1** |
| 9 | **Локализация браузерных обращений**: `PeriodSelector` читает `window.location.pathname` — в роутере логичнее `useLocation()`; `localStorage`-ключи собрать в маленький модуль (или оставить, но чистить в setup) | `PeriodSelector`, `ThemeProvider`, `root.tsx` | Меньше скрытого глобального состояния, проще тестировать смену периода и темы | **P2** |
| 10 | **Явная работа со временем**: прокидывать `now`/`today` или использовать `vi.setSystemTime`; пересмотреть бесконечный таймер backfill в `WorldMapPage` (возможно, вынести в хук) | `RewindPage`, `ActivityGrid`, `WorldMapPage`, `utils/utils.ts` | Предсказуемые тесты дат без fake timers-ада | **P2** |
| 11 | **Разделить `api/api.ts`**: типы в `api/types.ts`, функции по доменам (`top.ts`, `media.ts`, `user.ts`, ...) | `api/api.ts` | Уменьшает связность и размер графа импортов; type-only импорты и так стираются, но читаемость/моки упрощаются | **P2** (не блокирует) |
| 12 | **Потенциальные баги, которые стоит проверить тестами** (не чинить вслепую): необработанная ошибка `getCfg`; `ChartLayout` читает `fetcher.data?.[endpoint]` при `endpoint = "chart/top/albums"`; `console.log(album)` в `Album.tsx`; `Image.tsx` экспортирует компонент под именем `ActivityGrid`; `AlbumChart`/`ArtistChart` типизируют `top_artists` как `PaginatedResponse<Album>` | — | Тесты зафиксируют фактическое поведение и помогут решить, баг это или совместимость | **P2** |

---

## Риски и зависимости

| Риск | Вероятность / влияние | Что делаем |
| --- | --- | --- |
| `reactRouter()` Vite-плагин несовместим с Vitest (preamble/конфиг-ошибки) | ⚠️ Высокая, если включать / высокое | Не включать в `vitest.config.ts`; отдельный конфиг; не мержить `vite.config.ts` |
| Тесты уровня маршрутов через `createRoutesStub` — вне официальной рекомендации; поведение `clientLoader`/`fetcher.load`/`ErrorBoundary` под stub может отличаться | ⚠️ Средняя / высокое | Спайк на Home + один loader-маршрут + ChartLayout; при проблемах — ограничить stub компонентными тестами, лоадеры тестировать напрямую, а маршруты/навигацию — Playwright |
| Относительные `fetch('/apis/...')` + jsdom/undici/MSW: `Failed to parse URL`, несовпадение `Request`/`URL`, необходимость base URL | ⚠️ Высокая / высокое | Абсолютный URL в API-клиенте (P0); `environmentOptions.jsdom.url`; MSW-хендлеры на абсолютный/wildcard URL; проверить в спайке до написания десятков тестов |
| Несовместимость версий в свежей экосистеме (Vitest 5 / Vite 8 / vanilla-extract plugin 5.2.6 / TS 6 / React 19) | ⚠️ Средняя / высокое | Спайк первым делом; при необходимости `@vitejs/plugin-react@6.3.1`; зафиксировать точные версии в lockfile; не обновлять мажоры в одиночку |
| Node-версия: `jsdom@31.3.0` требует `^24.15.0`; `.nvmrc` = `24`, CI ставит последний 24.x | ⚠️ Низкая-средняя / высокое | Проверить фактическую версию Node в CI-логе; при необходимости зафиксировать `.nvmrc` на `24.15.0`+ (и обновить Docker ARG/доки, если требуется) |
| Недостающие API jsdom (ResizeObserver, matchMedia, canvas, clipboard, createObjectURL) | ✅ Известно / среднее | Полифилы/стабы в `test/setup.ts`; изоляция `color.js`; `userEvent.setup()`; моки для специфичных тестов |
| Флаки из-за таймеров/дат/анимаций (`SearchModal` `useDeferredValue` + 100 мс, `Modal` 100 мс, `RewindPage` даты, `WorldMapPage` 15 с) | ⚠️ Средняя / среднее | `vi.setSystemTime`; `findBy*`/`waitFor`; фикстуры без активного backfill; не использовать fake timers без необходимости |
| Протекание состояния между тестами (module-level `QueryClient`, `localStorage`, `document.cookie`, `data-theme`) | ✅ Есть в коде / среднее | Новый `QueryClient` на тест; очистка в `afterEach`; рефакторинг `root.tsx`/`AppProvider` |
| Шум в выводе/ошибки из-за `console.log` и unhandled rejections (например, `average`/fetch) | ⚠️ Средняя / низкое | Моки; при необходимости `vi.spyOn(console, "error")`; починить необработанные промисы в коде |
| Замедление CI/локальной разработки при росте набора | 💡 Низкая / среднее | Начать с малого; позже `projects` (node vs jsdom), `vitest --changed` / `--shard`; не тащить Playwright в тот же прогон |
| Стоимость поддержки тестов/хрупкость | 💡 Средняя / среднее | Запросы по ролям, без снапшотов и проверок классов; тестировать поведение; не тестировать визуал в Vitest |
| Внешний запрос `api.github.com` в `AppProvider` уронит тесты при `onUnhandledRequest: "error"` или создаст сетевой флейк | ✅ Есть в коде / среднее | MSW-хендлер для GitHub API; в перспективе вынести проверку обновлений из блокирующего пути |
| Скрытые баги, которые всплывут при тестах, смешаются с инфраструктурным PR | ⚠️ Средняя / низкое | Спайк и инфраструктуру — отдельным PR; найденные баги исправлять отдельными маленькими PR с тестом-регрессией |

---

## Первый практический шаг

💡 Цель шага — **за один короткий PR-спайк доказать, что стек работает в этом репозитории**, не переписывая приложение. Всё ниже — план; в рамках этого исследования ничего не устанавливалось и не менялось.

1. **Установить devDependencies в `@koito/web`** (обновить `apps/web/package.json` + `pnpm-lock.yaml`):
   - `vitest@^5.1.2`, `@vitest/coverage-v8@^5.1.2`
   - `jsdom@^31.3.0`
   - `@testing-library/react@^16.3.3`, `@testing-library/dom@^10.4.2`, `@testing-library/user-event@^14.6.15`, `@testing-library/jest-dom@^8.0.0`
   - `msw@^3.0.12`
   - (опционально/если понадобится: `@vitejs/plugin-react@^6.3.1`)
   - ⚠️ Проверить `node -v` (нужно `>= 24.15.0`, локально уже `24.15.0`).
2. **Создать каркас**:
   - `apps/web/vitest.config.ts` (без `reactRouter()`, только `vanillaExtractPlugin()`, `resolve.tsconfigPaths: true`, `environment: "jsdom"`, `setupFiles`, `css: false`, coverage-блок закомментирован/с нулевыми порогами);
   - `apps/web/test/setup.ts` (jest-dom/vitest, `cleanup`, MSW `listen/resetHandlers/close`, `matchMedia`/`ResizeObserver` стабы, мок `color.js`, чистка `localStorage`);
   - `apps/web/test/mocks/server.ts` + `handlers.ts` (4 стартовых хендлера: `user`, `config`, `first-activity`, GitHub API);
   - `apps/web/test/render.tsx` (`createTestQueryClient`, `renderWithRouter`).
3. **Написать 3 первых теста** (проверяют разные слои и все риски сразу):
   - `app/utils/utils.test.ts` — чистые функции (`timeSince` с `vi.setSystemTime`, `timeListenedString`, `hexToHSL`, `blendColors`, `formatPlays`, `getRewindParams`); окружение можно пометить `// @vitest-environment node`.
   - `api/api.test.ts` — `apiFetch` (сериализация `params`, пропуск `undefined`) и `handleJson`/ошибки через MSW или мок `fetch`; проверить относительный/абсолютный URL.
   - `test/integration/home.test.tsx` — smoke: замокать (или обернуть) провайдеры, отрендерить Home через `createRoutesStub`, отдать MSW-фикстуры для `stats`, `listen-activity`, `top/artists`, `top/albums`, `top/tracks`, `listens`, `now-playing`, дождаться заголовков/данных. Если полноценный `AppProvider` + `QueryClientProvider` — ок; если `QueryClient` singleton мешает — временно обернуть Home самодельным провайдером с фикстурой контекста.
4. **Прогнать проверки**:
   ```bash
   pnpm --filter @koito/web test
   pnpm --filter @koito/web typecheck
   pnpm --filter @koito/web lint
   pnpm --filter @koito/web fmt:check
   ```
   ⚠️ Убедиться, что `make web.typecheck` (react-router typegen + tsc) не ругается на типы jest-dom/vitest; при необходимости добавить `@testing-library/jest-dom` в `tsconfig.json#compilerOptions.types` и/или включить `vitest/globals` (если решим использовать глобалы).
5. **Критерии успеха спайка**:
   - Home-smoke рендерит загруженные данные с MSW (или, в худшем случае, зафиксирован конкретный блокер RR/vanilla-extract и выбран fallback: компонентные тесты с `createRoutesStub` без app shell + прямые тесты лоадеров);
   - типчек/линт/формат зелёные;
   - нет реальных сетевых запросов (MSW `onUnhandledRequest: "error"`).
   ❌ Если спайк упирается в `reactRouter()`/vanilla-extract/`clientLoader` — **не тащить `reactRouter()` в Vitest**, а зафиксировать выводы и перейти к плану Б: (а) `clientLoader`/API/утилиты в node/jsdom без маршрутов; (б) компоненты через `createRoutesStub`; (в) маршруты целиком — Playwright.
6. **Следующими отдельными PR**:
   - wiring в `Makefile` (`web.check`, `web.test`, `web.test.coverage`), `.github/workflows/ci.yml`, `.gitignore` (`coverage/`);
   - рефакторинги P0 из раздела 6 (API-клиент, `QueryClient`, `reloadPage`, `color.js`) — до того, как тестов станет много;
   - фаза 1 (утилиты, API, лоадеры, AppProvider), затем фаза 2 (ключевые сценарии).

---

## Официальные источники

**React Router 7**
- Testing (framework mode, `createRoutesStub`, ограничения): <https://reactrouter.com/start/framework/testing>
- `createRoutesStub` API: <https://reactrouter.com/api/utils/createRoutesStub>
- SPA mode: <https://reactrouter.com/how-to/spa>
- Локальный снимок документации установленной версии `react-router@7.18.8`: `apps/web/node_modules/react-router/docs/start/framework/testing.md`, `.../docs/how-to/spa.md`

**Vitest**
- Конфигурация (приоритет `vitest.config.ts` над `vite.config.ts`): <https://vitest.dev/config/>
- CLI (`vitest run`): <https://vitest.dev/guide/cli>
- Окружения (`jsdom`, `happy-dom`): <https://vitest.dev/guide/environment>
- `environmentOptions`: <https://vitest.dev/config/environmentoptions>
- `setupFiles`: <https://vitest.dev/config/setupfiles>
- `globals`: <https://vitest.dev/config/globals>
- `css`: <https://vitest.dev/config/css>
- Coverage (v8, пороги): <https://vitest.dev/guide/coverage>, <https://vitest.dev/config/coverage>
- Проекты (node/jsdom): <https://vitest.dev/guide/projects>
- Моки: <https://vitest.dev/guide/mocking>
- Анонс Vitest 5 (требования Vite/Node): <https://vitest.dev/blog/vitest-5>

**Testing Library**
- React Testing Library (установка, `@testing-library/dom`): <https://github.com/testing-library/react-testing-library>
- Setup/cleanup: <https://testing-library.com/docs/react-testing-library/setup>
- Пример с MSW и `userEvent`: <https://testing-library.com/docs/react-testing-library/example-intro>
- Приоритет запросов: <https://testing-library.com/docs/queries/about/#priority>
- `user-event`: <https://testing-library.com/docs/user-event/intro>
- `jest-dom` с Vitest: <https://github.com/testing-library/jest-dom#with-vitest>

**MSW**
- Node.js: <https://mswjs.io/docs/integrations/node/>
- Vitest: <https://mswjs.io/docs/integrations/vitest/>
- Intercepting requests (относительные URL/базовый URL): <https://mswjs.io/docs/http/intercepting-requests/>
- Известная проблема happy-dom + Request: <https://github.com/mswjs/msw/issues/2191>

**React Query**
- Testing guide: <https://tanstack.com/query/latest/docs/framework/react/guides/testing>

**Vite / vanilla-extract / jsdom / happy-dom**
- Vite `resolve.tsconfigPaths`: <https://vite.dev/config/shared-options.html>
- vanilla-extract Vite integration: <https://vanilla-extract.style/documentation/integrations/vite/>
- jsdom: <https://github.com/jsdom/jsdom>
- happy-dom: <https://github.com/capricorn86/happy-dom>

---

## Сводка непроверенных мест

Всё ниже не проверялось запуском (в рамках исследования нельзя было менять код/устанавливать зависимости):

1. Совместная работа `vitest@5.1.2` + `vite@8.4.4` + `react@19.3.1` + `react-router@7.18.8` + `@vanilla-extract/vite-plugin@5.2.6` + `typescript@6.0.3` именно в этом проекте.
2. `resolve.tsconfigPaths: true` в отдельном `vitest.config.ts`: резолвит ли импорты `~/*` и `api/api` (baseUrl); fallback — `vite-tsconfig-paths`.
3. `vanillaExtractPlugin()` под Vitest с `css: false` (резолв `~/styles/themes.css` → `.css.ts` и JS-экспорты).
4. `createRoutesStub` с маппингом `loader: module.clientLoader`: вызов `clientLoader`, `useLoaderData`, `useFetcher().load` в `ChartLayout`, `ErrorBoundary` при `throw new Response(...)`, поведение `AppProvider`/`ThemeProvider` под stub.
5. Поведение `fetch('/apis/...')` в `jsdom`-окружении Vitest 5 с `msw/node` (разрешение относительных URL, совместимость `Request`/`URL`); выбор wildcard vs абсолютных хендлеров MSW.
6. Необходимость `@vitejs/plugin-react` для TSX/React 19 в Vitest (по умолчанию считаем, что не нужна).
7. Авто-cleanup RTL и типы матчеров `jest-dom` при `globals: false`; необходимость добавления `@testing-library/jest-dom` в `tsconfig.json#compilerOptions.types`.
8. Поведение `oxlint`/`oxfmt` на тестовых файлах (в т.ч. если включить `globals: true`).
9. Фактическая версия Node, которую установит `actions/setup-node` в CI по `.nvmrc=24`, и удовлетворяет ли она `jsdom@31.3.0` (`>=24.15.0`).
10. Работа `recharts`/Radix Tabs/`downshift` в jsdom без дополнительных полифилов (`ResizeObserver` и др.) — возможно, потребуются точечные стабы.
11. Численные пороги coverage и распределение покрытия по файлам — рекомендации, требуют калибровки после первых тестов.
12. Наличие/отсутствие скрытых дефектов, перечисленных в разделе 6 (`getCfg` без catch, `ChartLayout` `fetcher.data?.[endpoint]` и др.) — это гипотезы по чтению кода.
