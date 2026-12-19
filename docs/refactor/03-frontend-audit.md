# 03. Аудит фронтенда Koito (`apps/web`)

Дата: 2026-12-19. Режим: **read-only** (исходники не изменялись, зависимости не устанавливались и не удалялись). Область: `apps/web/app`, `apps/web/api`, конфиги `apps/web/*`, `apps/web/public`, `apps/web/Dockerfile`; корневой `Dockerfile` использован для сверки способа раздачи статики. `apps/docs` в аудит не входит.

Если не указано иное, пути ниже даны **относительно `apps/web/`** (`app/root.tsx` = `apps/web/app/root.tsx`, `api/api.ts` = `apps/web/api/api.ts`, `package.json` = `apps/web/package.json`). Версии пакетов взяты из `package.json` и `pnpm-lock.yaml`; для новых зависимостей версии намеренно не выдумываются — указано «проверить актуальную».

## Содержание

1. [Краткое резюме](#1-краткое-резюме)
2. [Факты о текущем состоянии](#2-факты-о-текущем-состоянии)
3. [Нарушения и технический долг](#3-нарушения-и-технический-долг)
4. [Зависимости](#4-зависимости)
5. [Выводы oxlint / tsc / oxfmt](#5-выводы-oxlint--tsc--oxfmt)
6. [Целевая архитектура и правила](#6-целевая-архитектура-и-правила)
7. [Поэтапный план рефакторинга](#7-поэтапный-план-рефакторинга)
8. [Риски и ограничения](#8-риски-и-ограничения)
9. [Открытые вопросы и что проверить](#9-открытые-вопросы-и-что-проверить)
10. [Приложение: воспроизводимость проверок](#10-приложение-воспроизводимость-проверок)

## 1. Краткое резюме

- Фронтенд — SPA на React Router 7 (`react-router.config.ts:6`, `ssr: false`), React 19, Vite 8; ~8.3 тыс. строк TS/TSX, 92 `.tsx`, 73 файла компонентов, 12 маршрутов в `app/routes.ts` (14 файлов в `app/routes`, включая `ChartLayout`/`MediaLayout`). Тестов нет.
- Архитектура «большой кучи»: компоненты и маршруты одновременно ходят в API тремя способами — React Query (16 файлов), route `clientLoader` + сырой `fetch` (8 файлов), ручные `useEffect`/`fetch` (21 сырой `fetch` вне `api/api.ts`). UI-компоненты знают URL API, а `api/api.ts` — god-file на 484 строки с 30 функциями, из которых 17 возвращают сырой `Response`.
- Критичные дефекты: сломанная пагинация/ключ данных в `ChartLayout`; неверный расчёт `yearLowerLimit` в `PeriodControls`; вечное пустое приложение при ошибке `getCfg()` в `AppProvider`; `ErrorBoundary` вне `QueryClientProvider`; загрузка картинки трека уходит на эндпоинт альбома; мутации кэша React Query/loader-данных прямо в рендере; 6 вызовов `window.location.reload()`.
- Единый слой данных отсутствует: типы API и функции свалены в `api/api.ts`, ошибки обрабатываются неоднородно, `handleJson` падает на не-JSON теле ответа, у части мутаций нет `Content-Type`, `getExport()` — пустая заглушка, `getRewindStats()` не используется.
- Мёртвый код и зависимости: 15 неиспользуемых компонентов/иконок, `types/timeframe.ts`, часть утилит, `ThemeHelper` (dev-песочница) доступен в проде по `/theme-helper`; не используются `react-is`, `@recharts/devtools`, `vite-tsconfig-paths`; `@react-router/serve` нужен только для локального `start`; `apps/web/Dockerfile` устарел (npm/package-lock вместо pnpm-воркспейса).
- Стили фрагментированы: Tailwind v4 + legacy helper-классы в `app/themes.css` + vanilla-extract (`app/styles/themes.css.ts`) + 74 строки inline `style={{`/градиентов; есть неопределённые классы (`fg`, `text-muted`, `hover:color-fg`) и конфликт `.border`.
- Дублирование: `TopAlbumsCard`/`TopArtistsCard`, `AlbumChart`/`ArtistChart`/`TrackChart`, `Modal`/`SearchModal`, три разных механизма подтверждения удаления, одинаковый паттерн «setLoading(true) → promise.then → setLoading(false)».
- `oxlint`: exit 0, 0 errors и **54 warning** в 24 файлах; все 54 — из секции «Tech debt» (`oxlint.config.ts:17-25`). `typecheck`: exit 0, 3 предупреждения `envFile is deprecated`; `tsc --noUnusedLocals --noUnusedParameters` — чисто; `oxfmt --check` — чисто (112 файлов).
- В репозитории не найдена OpenAPI-спецификация (grep по `openapi` пуст). Для будущего генератора клиента спецификацию сначала нужно получить/зафиксировать на стороне бэкенда; это не блокирует P0.
- Целевая структура: тонкие `app/routes/*`, фичи `app/features/{tracks,artists,albums,listens,charts,search,redirects,world-map,rewind,theme,auth}`, `app/shared/{api,ui,hooks,lib,providers,styles}`. Единственный источник серверных данных — React Query + сгенерированный OpenAPI-клиент; URL API живут только в `shared/api` и `features/*/api`; `fetch` вне `shared/api` запрещён правилами.
- План: P0 баги и безопасная чистка → P1 API/данные (OpenAPI + React Query) → P2 декомпозиция фич и UI-примитивы → P3 стили/типы/линт-правила → P4 тесты, meta, ленивые тяжёлые экраны.

## 2. Факты о текущем состоянии

### 2.1 Размеры и состав

| Показатель | Значение | Источник |
| --- | --- | --- |
| `.tsx`-файлы в `app/` | 92 | `find` |
| `app/routes/` | 12 маршрутов + 2 layout-компонента (`ChartLayout`, `MediaLayout`), всего 14 файлов | `app/routes.ts:3-16`, `find app/routes` |
| `app/components/` | 73 `.tsx` | `find` |
| Строк TS/TSX в `app/` | 8348 | `wc -l` |
| `api/api.ts` | 484 строки, 30 функций, 17 возвращают `Promise<Response>` | `api/api.ts` |
| `fetch(` в `api/api.ts` / вне него | 28 / 21 | `grep` |
| `@tanstack/react-query` | 16 файлов | `grep -rl` |
| `window.location.reload()` | 6 мест | `grep` |
| `console.log/error/warn` | 25 вхождений в 16 файлах | `grep` |
| Тесты (`*.test.*`, `*.spec.*`) | 0 | `find` |

Крупнейшие файлы (строк):

| Файл | Строк | Роль |
| --- | ---: | --- |
| `app/components/ActivityGrid.tsx` | 415 | календарь активности + tooltip + клавиатура + запрос |
| `app/routes/RedirectsPage.tsx` | 322 | страница редиректов: fetch, busy-состояния, фильтры, UI |
| `app/routes/WorldMapPage.tsx` | 250 | карта мира: URL-состояние, два fetch, debounce, пагинация |
| `app/routes/MediaItems/MediaLayout.tsx` | 229 | layout трека/альбома/артиста + все модалки + кнопки |
| `app/components/MergeComboBox.tsx` | 216 | combobox слияния |
| `app/components/PeriodControls.tsx` | 213 | селектор периода + вся логика дат |
| `app/routes/RewindPage.tsx` | 205 | rewind: loader, локальное состояние, навигация |
| `app/components/LastPlayed.tsx` | 193 | последние прослушивания + now playing |
| `app/components/modals/ApiKeysModal.tsx` | 178 | ключи API: список, создание, копирование |
| `app/components/ListensTable.tsx` | 177 | таблица прослушиваний + удаление + merge |
| `app/components/modals/MergeModal.tsx` | 171 | модалка слияния |
| `app/components/modals/EditModal/ArtistManager.tsx` | 157 | управление артистами альбома/трека |
| `app/components/TopItemList.tsx` | 149 | список топ-элементов |
| `app/components/modals/SearchModal/SearchResults.tsx` | 142 | результаты поиска |
| `app/components/TopAlbumsCard.tsx` | 140 | карточка топ-альбомов |

### 2.2 Роутинг, рендеринг, метаданные

- `react-router.config.ts:6`: `ssr: false` — SPA-режим. `app/entry.client.tsx` монтирует `HydratedRouter` в `StrictMode`. `app/entry.server.tsx` остаётся в проекте и импортирует `@react-router/node`, `isbot`, `renderToPipeableStream`; прод раздаётся Go-сервером из статики, собранной корневым `Dockerfile:26-28,58-60` (копируются `apps/web/build` и `apps/web/public`).
- Маршруты (`app/routes.ts`): `/` (`Home`), `/artist/:id`, `/album/:id`, `/track/:id`, `/chart/top/albums`, `/chart/top/artists`, `/chart/top/tracks`, `/listens`, `/rewind`, `/world-map`, `/redirects`, `/theme-helper`. Последний — dev-песочница `ThemeHelper.tsx:1-122`, включённая в прод-бандл.
- `react-router typegen` генерирует типы в `.react-router/types` (16 файлов), но из приложения их использует только `app/root.tsx:6` (`./+types/root`). Остальные маршруты используют ручные generic/касты: `Album.tsx:19`, `Artist.tsx:20`, `Track.tsx:25`, `RewindPage.tsx:62`, `AlbumChart.tsx:23-25` и т. п.
- Метаданные несогласованы: `meta` экспортируется только в `routes/Home.tsx:10-12`; остальные страницы рендерят `<title>`/`<meta>` прямо в JSX (`ChartLayout.tsx:67-69`, `MediaLayout.tsx:86-88`, `RewindPage.tsx:106-108`, `RedirectsPage.tsx:110-112`, `WorldMapPage.tsx:170-172`). В `RedirectsPage.tsx:112` ошибка: `property="description"` вместо `name="description"`.
- Провайдеры (`app/root.tsx`): `QueryClient` создаётся на уровне модуля (`root.tsx:17`), затем `AppProvider` → `ThemeProvider` → `QueryClientProvider` (`root.tsx:73-85`). `ErrorBoundary` (`root.tsx:94-136`) оборачивает только `AppProvider`/`ThemeProvider` и рендерит `Sidebar`/`Footer` — без `QueryClientProvider`. При переходе в настройки на вкладку API Keys (`SettingsModal.tsx:57-59` → `ApiKeysModal.tsx:53`) `useQuery` кинет ошибку «No QueryClient set». Картинка ошибки — `src="../yuu.jpg"` (`root.tsx:119`), при этом в `public/` лежит `yuu.jpg`.
- Шрифты: `root.tsx:19-30` подключает Google Fonts Inter, `app/app.css:1` дополнительно импортирует Jost и League Spartan; `--font-sans` (`app/app.css:5-7`) начинается с Jost, заголовки — League Spartan (`app/app.css:143-167`). Итого три семейства и дублирующие внешние запросы.

### 2.3 Глобальное состояние и провайдеры

`app/providers/AppProvider.tsx`:

- Контекст (`AppProvider.tsx:14-25`) содержит `user`, `configurableHomeActivity`, `homeItems`, `defaultTheme`, `currentVersion`, `updateAvailable`, `firstActivity` и сеттеры `setConfigurableHomeActivity`, `setHomeItems`, `setUsername`.
- `useEffect` (`AppProvider.tsx:55-86`) делает сырой `fetch("/apis/web/v1/user")` (`:56`), вызывает `getCfg()` без `.catch` (`:70`), делает `fetch("/apis/web/v1/first-activity")` (`:78`). `setConfigurableHomeActivity(true)` и `setHomeItems(12)` (`:67-68`) — эти поля и сеттеры больше нигде не читаются (проверено `grep` по `useAppContext()`); мёртвое состояние.
- `if (user === undefined || defaultTheme === undefined) return null` (`:98-100`): если `getCfg()` отклонён (сеть/500/не-JSON), `defaultTheme` навсегда `undefined`, приложение показывает пустой экран без ошибки и ретрая. Для `user` ошибка обрабатывается (`:56-65`), но `res.ok` не проверяется.
- Второй эффект (`:88-95`) ходит в GitHub releases API (`https://api.github.com/repos/gabehf/koito/releases/latest`) и логирует ошибку в консоль. `currentVersion = import.meta.env.VITE_KOITO_VERSION || pkg.version` (`:50`), `package.json:3` — `"version": "dev"`; `VITE_KOITO_VERSION` задаётся только в корневом `Dockerfile:8-9` (`ENV VITE_KOITO_VERSION=$KOITO_VERSION`). Без build-arg semver-проверка обновлений не работает.
- Значение контекста собирается новым объектом на каждом рендере (`:102-115`) — lint `react(jsx-no-constructed-context-values)` на `:115`.

`app/providers/ThemeProvider.tsx`:

- `localStorage.getItem("theme")` читается прямо в теле рендера (`:51`); начальное состояние вычисляется из `defaultTheme` и `themes` (`:54-61`).
- В эффекте (`:103-115`) навешиваются `data-theme` и `localStorage.setItem("bgcolor", ...)`. Inline-скрипт в `root.tsx:36-49` читает только `bgcolor`, но не `data-theme` — тема применяется уже после гидратации (потенциальный flash).
- `value={{ ... }}` (`:118-126`) создаётся заново каждый рендер — lint `react(jsx-no-constructed-context-values)` на `:119`.
- `setTheme`/`getCustomTheme`/`resetTheme` — обычные функции, пересоздаются каждый рендер; `useCallback` есть только у `setCustomTheme` (`:91-97`).

Прочее:

- `app/hooks/useWindowWidth.ts:4`: `useState(window.innerWidth)` — обращение к `window` в инициализаторе (не SSR/тест-безопасно).
- `app/tz.ts:1-10`: `initTimezoneCookie()` вызывается на верхнем уровне модуля `root.tsx:14`; внутри есть guard `typeof window === "undefined"` (`tz.ts:2`), но побочный эффект происходит при импорте модуля.
- `app/hooks/useTheme.ts` — тонкая обёртка над `ThemeContext`.

### 2.4 Слой данных и API: три параллельных механизма

**A. React Query (`@tanstack/react-query`)** — 16 файлов (`root.tsx` + 15 компонентов/модалок). Каждый компонент сам объявляет функцию запроса и `queryKey`:

- `TopAlbumsCard.tsx:18-26`, `TopArtistsCard.tsx:17-25`, `TopTracks.tsx:18-30`, `LastPlayed.tsx:20-50`, `ArtistAlbums.tsx:9-27`, `AllTimeStats.tsx:6-11`, `InterestGraph.tsx:16-27`, `ActivityGrid.tsx:27-35,74-77`, `ApiKeysModal.tsx:53`, `AliasManager.tsx:20-35`, `ArtistManager.tsx:24-34`, `SetVariousArtist.tsx:16-19`.
- Ключи запросов разбросаны и не нормализованы: `["top/albums", args]`, `["top/artists", args]`, `["listen-activity", args]`, `["get-album", id]`, `["aliases", {...}]`, `["get-artists-album", {id}]` и т. д. Инвалидация в одном месте не знает о ключах в другом.
- Мутации (`useMutation`) почти не используются: почти все изменения — `fetch`/функции из `api.ts` с `.then(...)`, ручными `setLoading` и `window.location.reload()`.

**B. Route `clientLoader` + `useLoaderData`** — 8 файлов:

- `app/routes/Charts/AlbumChart.tsx:8-20`, `ArtistChart.tsx:8-20`, `TrackChart.tsx:8-20`, `Listens.tsx:10-22`, `RewindPage.tsx:42-52`, `MediaItems/Album.tsx:8-16`, `MediaItems/Artist.tsx:10-17`, `MediaItems/Track.tsx:8-22`.
- Внутри — сырой `fetch` и `res.ok`-проверка вручную; возвращаемые типы теряются (`useLoaderData()` без generic в `Track.tsx:25`, касты в `Album.tsx:19`, `Artist.tsx:20`).
- Итог: при навигации один и тот же API может грузиться либо через loader, либо через React Query, либо через `useEffect`, с разными правилами кэширования/ошибок.

**C. Ручной `fetch` в `useEffect`/обработчиках** — 21 вызов вне `api/api.ts`:

- `providers/AppProvider.tsx:56,78,89`; `routes/RewindPage.tsx:46`; `routes/WorldMapPage.tsx:53,87`; `routes/Charts/AlbumChart.tsx:13`, `ArtistChart.tsx:13`, `TrackChart.tsx:13`, `Listens.tsx:15`; `routes/MediaItems/Track.tsx:9,14`, `Artist.tsx:11`, `Album.tsx:10`; `components/modals/ExportModal.tsx:12`, `About.tsx:18`; `components/modals/EditModal/ArtistManager.tsx:26,53,78,99`; `components/modals/EditModal/SetVariousArtist.tsx:37`.
- `app/components/ImageDropHandler.tsx:25-29` берёт `id` из `window.location.pathname` (последний сегмент), а `MediaLayout.tsx:83` для любого типа, кроме `artist`, передаёт `itemType="album"`. Для трека это даёт PATCH `/apis/web/v1/album/{trackId}/image` — реальный баг загрузки обложки трека.

**`api/api.ts` (484 строки)**:

- `handleJson` (`:33-39`) при `!r.ok` всегда делает `await r.json()` — если бэкенд/прокси вернул HTML/текст, вместо осмысленной ошибки будет `SyntaxError`.
- `apiFetch` (`:41-52`) — только GET, без `AbortSignal`, без проверки `r.ok` кроме `handleJson`; параметры сериализует через `URLSearchParams`.
- GET-функции, которые сами делают `r.json()` без проверки `r.ok`: `search` (`:63-67`), `getCfg` (`:127-129`), `getApiKeys` (`:147-149`), `getAliases` (`:205-207`), `getAlbum` (`:232-234`), `getRedirects` (`:236-238`).
- Мутации возвращают `Promise<Response>` (`replaceImage:74-79`, `mergeTracks:81-89`, `mergeAlbums:90-98`, `mergeArtists:99-107`, `login:108-120`, `logout:121-125`, `submitListen:131-146`, `deleteApiKey:173-177`, `updateApiKeyLabel:178-187`, `deleteItem:188-192`, `updateUser:193-203`, `createAlias:208-213`, `deleteAlias:214-219`, `setPrimaryAlias:220-225`, `updateMbzId:226-231`, `setTrackRedirectEnabled:240-247`, `deleteTrackRedirect:248-253`, `deleteListen:254-258`), поэтому `r.ok` и разбор ошибок дублируются в каждом UI-обработчике.
- `updateUser` (`:193-203`) создаёт `const form = new URLSearchParams(); form.append(...)` (`:194-196`), который нигде не используется: тело отправляется через `JSON.stringify`.
- `getExport() {}` (`:259`) — пустая функция-заглушка; `getRewindStats` (`:261-266`) экспортируется, но нигде не вызывается (`RewindPage` ходит в `/summary` своим `fetch` в loader).
- Непоследовательные заголовки: JSON-мутации `mergeTracks`/`mergeAlbums`/`mergeArtists`, `createAlias`, `deleteAlias`, `setPrimaryAlias`, `updateMbzId`, `setTrackRedirectEnabled` не выставляют `Content-Type: application/json`, тогда как `login`, `submitListen`, `updateUser`, `createApiKey`, `updateApiKeyLabel` — выставляют.
- Именование: интерфейсы `getItemsArgs`, `getActivityArgs`, `getInterestArgs`, `timeframe` в нижнем регистре (`:1,9,18,26`); типы `ImageList`, `Track`, `Album` — PascalCase (`:299-484`); значения экспортируются отдельным блоком в конце (`:268-298`), типы — ещё одним (`:459-484`).
- 17 функций возвращают сырой `Response`; исключений — 4 типизированных ответа (`handleJson`) и 6 `r.json() as Promise<...>`.

### 2.5 Компоненты и маршруты: ключевые факты

- **`ChartLayout.tsx`** (общий layout для 4 страниц):
  - `endpoint` — строка (`:11`), по ней строится URL для `fetcher.load` (`:46`, `:52-53`) и ключ данных `fetcher.data?.[endpoint]` (`:30`). `AlbumChart.tsx:31` передаёт `endpoint="chart/top/albums"`, а loader возвращает `{ top_albums }` (`AlbumChart.tsx:19`), поэтому после навигации `fetcher.data["chart/top/albums"]` === `undefined` и всегда используются `initialData` со старой страницы. Аналогично `ArtistChart`/`TrackChart`; для `Listens` (`endpoint="listens"`, loader возвращает `{ listens }`) ключ случайно совпадает.
  - Эффект `useEffect(() => { fetcher.load(\`/${endpoint}?...\`) }, [location.search])` (`:45-47`) срабатывает и при маунте, и при каждом изменении `location.search`; `setPage` (`:49-55`) дополнительно вызывает `fetcher.load(url)` и `navigate(url)`, то есть один клик по пагинации даёт два запроса.
  - `page` по умолчанию: loader `url.searchParams.get("page") || "0"` (`AlbumChart.tsx:10` и аналоги), UI — `parseInt(currentParams.get("page") || "1", 10)` (`ChartLayout.tsx:28`); рассинхрон нумерации страниц на первом заходе.
  - `const img = (data.items[0] as any)?.item?.image` (`ChartLayout.tsx:37`) — `as any`; `average(img.small, ...)` (`:40-42`) без отмены/защиты от гонок.
- **`PeriodControls.tsx`**:
  - `const now = new Date()` в рендере (`:91`, lint `react(purity)`).
  - `const yearLowerLimit = firstActivity?.getFullYear() || now.setFullYear(now.getFullYear() - 10)` (`:93`): при отсутствии `firstActivity` выражение возвращает **timestamp** (результат `setFullYear`), а также мутирует `now` на 10 лет назад. Далее `length: now.getFullYear() - yearLowerLimit + 1` (`:95-99`) отрицателен → `Array.from` даёт пустой список лет, а `now` используется в `getDateRange()` (`:104+`) уже с изменённым годом.
  - `new Date().getFullYear()` внутри `Array.from` (`:99`); вся логика `getDateRange` (`:104-176`) живёт в компоненте.
- **`PeriodSelector.tsx`**: пропс `setter: Function` (`:4`), `localStorage`-кэш (`:22-36`) с эффектом на пустых зависимостях (`:29-36`); вызовы в `TopTracks.tsx:36`, `TopAlbumsCard.tsx:32`, `TopArtistsCard.tsx:31` передают `disableCache`, то есть кэш фактически отключён везде.
- **`ActivityGrid.tsx`**: в `Props` объявлены `step`, `range`, `month`, `year`, `configurable`, `autoAdjust` (`:10-18`), но деструктурируются только `month/year/artistId/albumId/trackId` (`:64`), а запрос всегда идёт с `step: "day"`, `range: NUM_WEEKS * 7` (`:65-67`); `Home.tsx:25` передаёт `configurable`, который игнорируется. В рендере: `navigator.language` (`:103`) и `new Date()` (`:110`), 415 строк с логикой календаря/tooltip/клавиатуры.
- **`ActivityOptsSelector.tsx`** — мёртвый файл (0 импортов), содержит TODO (`:46`) и те же lint-ошибки/легаси-классы `text-muted hover:color-fg` (`:62`).
- **`TopItemList.tsx:31`**: `if (startIndex) data.items.splice(0, startIndex - 1);` — мутация массива из пропсов/кэша React Query прямо в рендере. `TopArtists.tsx:45-47` делает то же (компонент мёртвый, но паттерн показателен). `MediaItems/Artist.tsx:23-26`: `artist.aliases.splice(index, 1)` мутирует данные loader'а в рендере.
- **`ArtistAlbums.tsx`**: принимает `period: string` (`:19`), но `getArtistAlbums` (`:9-13`) жёстко передаёт `period: "all_time"`. **`LastPlayed.tsx:38`** тоже жёстко фиксирует `period: "all_time"`.
- **`ImageDropHandler.tsx`**: `onComplete: Function` (`:6`), эффект с пустыми зависимостями (`:52`) при использовании `itemType`/`onComplete` (lint), `console.log` (`:12,33,36,41`), ошибка грузится через `r.json().then((body) => console.log(...))` (`:35-37`); тип и id не переданы явно — id вычисляется из URL (`:25-29`).
- **`MediaLayout.tsx`** (229 строк): god-component — 5 состояний модалок (`:47-50`), расчёт среднего цвета обложки (`:53-59`), `useWindowWidth` (`:64`), все кнопки и модалки (`:140-187`), `replaceImageCallback` с `window.location.reload()` (`:41`). `musicbrainzId: string` в `Props`, но проверяется `props.musicbrainzId != null` (`:68`).
- **`RedirectsPage.tsx`**: состояние `redirects/loading/error/filter/busyIds/pendingDeleteId` (`:20-25`), загрузка в эффекте (`:27-37`), 3-секундный таймер подтверждения удаления (`:39-43`), `setBusy` (`:45-52`), `toggle` (`:54-70`), `remove` (`:72-91`), `useMemo`-фильтры (`:93-106`), ручной UI (`:108+`).
- **`WorldMapPage.tsx`**: URL-параметры разбираются вручную (`:31-43`), два fetch-эффекта с `AbortController` (`:50-72`, `:74-97`), синхронизация `search` с URL (`:99-101`), debounce-навигация (`:103-118`), опрос при `country_backfill_active` через `setTimeout` (`:63-65`).
- **`RewindPage.tsx`**: `parseParams` с `new Date()` (`:27-40`), loader с сырым fetch (`:42-52`), `useLoaderData` (`:62`), локальные `year/month/showYearly/showTime`, инициализируемые из URL (`:65-70`), `updateParams` (`:72-82`), `new Date()` в рендере (`:119`, `:159`).
- **`TopAlbumsCard.tsx` / `TopArtistsCard.tsx`**: почти идентичные файлы (одинаковая структура запроса, `PeriodSelector`, error/loading/retry, градиент). Дублируется также блок градиента в `SearchResultItem.tsx:53-77`.
- **`AlbumChart.tsx` / `ArtistChart.tsx` / `TrackChart.tsx`**: по 55 строк, отличаются только типом, URL и названием — копипаста.
- **`Modal.tsx` и `SearchModal.tsx`**: дублируют focus-trap/клик-вне/анимацию (`Modal.tsx:37-81`, `SearchModal.tsx:45-81`), оба имеют lint-предупреждения `set-state-in-effect`/`exhaustive-effect-dependencies`.
- **Три способа подтверждения удаления**: `AsyncButton`/локальное подтверждение, `ListensTable.tsx` (`pendingDeleteId`), `RedirectsPage.tsx` (`pendingDeleteId` + таймер).
- **Асинхронные loading-состояния**: шаблон `setLoading(true); promise.then(...); setLoading(false)` (то есть `setLoading(false)` выполняется синхронно сразу после старта промиса) встречается в `AliasManager.tsx:50-58,67-75,80-88`, `ArtistManager.tsx:52,77,98`, `UpdateMbzID.tsx:24-32`, `ApiKeysModal.tsx:98-105,110-118`, `Account.tsx:19-25,40-43`, `LoginForm.tsx:16-24`, `DeleteModal.tsx:22-30`, `AddListenModal.tsx:32-39`, `ImageReplaceModal.tsx:23-30`, `MergeModal.tsx:58+`, `ExportModal.tsx:11-17`.
- **`SetVariousArtist.tsx:37-49`**: PATCH `/album/{id}` без инвалидации `["get-album", id]`; интерфейс не обновляется до перезагрузки. `ArtistManager.tsx` инвалидирует только свой ключ `["get-artists-..."]`, не обновляя данные артиста/альбома.
- **`window.location.reload()`**: `routes/MediaItems/MediaLayout.tsx:41`, `components/modals/ImageReplaceModal.tsx:30`, `LoginForm.tsx:20`, `MergeModal.tsx:49`, `Account.tsx:23`, `AliasManager.tsx:53`.
- **Формы**: `LoginForm.tsx:40` и `Account.tsx:72,89` используют `<form action="#">` + ручной `preventDefault`; валидация и ошибки пишутся вручную. `SearchResults.tsx:11-12`: `onSelect: Function`; `ComboBox.tsx:6,13`: `onSelection: (selection: any) => void`, `useState<any[]>([])`; `useEffect` без зависимостей (`:18`, `:22`).
- **`Popup.tsx`**: `extraClasses?` (`:7`) и `hint?` (`:8`) объявлены, но не используются (`hint` даже не деструктурируется в `:11`); `top-${space}` (`:31`) — динамическая конкатенация класса, сканер Tailwind не увидит полное имя; `setShowPopup` в эффекте (`:22`, lint).
- **`AlbumDisplay.tsx`**, `Album.tsx:22` (`console.log(album)`), `MergeModal.tsx:92`, `About.tsx:21`, `DeleteModal.tsx:27` и др. — отладочные логи в коде (всего 25 `console.*`).

### 2.6 Стили и темы

- **Tailwind v4** — основной слой: `app/app.css:2` (`@import "tailwindcss"`), `@theme` (`app/app.css:4-53`), `vite.config.ts:9` (`tailwindcss()`). В `className` около 602 уникальных токенов.
- **Legacy helper-классы** — `app/themes.css` (104 строки): `.color-fg`, `.color-fg-secondary`, `.hover-color-fg`, `.bg`, `.bg-secondary`, `.border`, `.error`, `.warning`, `.success`, `.info`, `.link` и т. д. `.border` (`themes.css:50-52`) пересекается с утилитой Tailwind `.border`; `.link` (`:97-104`) использует неопределённые переменные `--color-link`/`--color-link-hover`. В `app.css` также legacy-классы `button.default`, `button.danger`, `button.period-selector`, `.card` (`:241-306`).
- **vanilla-extract** — единственный файл `app/styles/themes.css.ts` (`@vanilla-extract/css`, `globalStyle` для `[data-theme]`, `:221-242`) + `app/styles/vars.css.ts` (`themeVars`). `THEME_KEYS = ["--color"]` (`themes.css.ts:22`) не используется. Плагин подключён в `vite.config.ts:2,9`.
- **Наслоение и баги классов**: не определены ни в CSS, ни в Tailwind `fg` (17 использований), `text-muted` (3), `hover:color-fg` (1, в мёртвом `ActivityOptsSelector.tsx:62`); `border-1` (1) стоит проверить; `bg`/`error`/`card` определены в legacy CSS и смешиваются с Tailwind-утилитами; 74 строки с `style={{` или `linear-gradient` (включая дублирующиеся градиентные блоки).
- Два файла с именем тем: `app/themes.css` (legacy helper-классы) и `app/styles/themes.css.ts` (данные тем и `globalStyle`). Данные тем — в TS-объекте `themes` (`themes.css.ts:24-217`); `ThemeProvider` читает `themes`/`themeVars`.
- `ThemeHelper.tsx` — 122 строки, использует legacy-классы (`fg bg`, `success`, `error`, `info`, `warning`) и `console.log`; доступен по маршруту `/theme-helper`.

### 2.7 Сборка, конфиги, инфраструктура

- `vite.config.ts`: плагины `tailwindcss()`, `reactRouter()`, `vanillaExtractPlugin()` (`:9`); proxy `/apis` и `/image` → `http://localhost:4110` (`:10-21`); `resolve.tsconfigPaths: true` (`:23`) — нативная поддержка `paths` из `tsconfig.json`; alias `react-dom/server: react-dom/server.node` только при `BUILD_TARGET=docker` (`:24`).
- `tsconfig.json`: `strict: true` (`:21`), `verbatimModuleSyntax`, `moduleResolution: "bundler"`, `paths: { "~/*": ["./app/*"] }`; импорт API идёт через `baseUrl: "."` (`from "api/api"`). `noUnusedLocals`/`noUnusedParameters` в конфиге не включены.
- `react-router.config.ts`: только `ssr: false` (`:6`).
- `oxlint.config.ts`: плагины `react`, `typescript`, `unicorn`, `oxc`; категории `correctness`, `suspicious`, `perf` — `error`; 8 react-правил вынесены в `warn` под комментарием `// Tech debt` (`:17-25`); `ignorePatterns`: `build`, `.react-router`, `node_modules`, `public` (`:27`). Стилевые правила не включены.
- `oxfmt.config.ts`: `printWidth: 120`, `sortImports` по группам, `sortPackageJson`.
- `apps/web/Dockerfile`: отдельный устаревший Dockerfile на `node:20-alpine`, `npm ci` и `package-lock.json` (`:1-22`), при этом репозиторий — pnpm-workspace без `package-lock.json`; не используется корневой сборкой (корневой `Dockerfile:20-26` ставит pnpm и собирает `@koito/web`, затем Go раздаёт статику). `apps/web/.dockerignore` относится к нему же.
- `apps/web/public`: `favicon*`, `apple-touch-icon.png`, `web-app-manifest-*.png`, `site.webmanifest`, `yuu.jpg` используются; `chart.svg`, `home.svg`, `search.svg` нигде не упоминаются (`grep`).
- В `apps/web/package.json:9` есть скрипт `start: react-router-serve ./build/server/index.js` и зависимость `@react-router/serve` (`:19`); импортов `@react-router/serve` в коде нет. В прод-образе сервер не используется — Go раздаёт статику.

## 3. Нарушения и технический долг

Severity: **high** — ломает функциональность/данные или блокирует целевую архитектуру; **medium** — устойчивые баги/долг, мешающие развитию и тестированию; **low** — гигиена, мусор, стиль.

### 3.1 High

| ID | Проблема | Где | Последствие | Направление исправления |
| --- | --- | --- | --- | --- |
| H1 | Сломанный ключ данных `fetcher.data?.[endpoint]` + двойной fetch + рассинхрон `page` | `app/routes/Charts/ChartLayout.tsx:30,45-55,28`; `AlbumChart.tsx:10,19,31`, `ArtistChart.tsx:19,31`, `TrackChart.tsx:19,31` | После перехода по страницам показываются старые данные (`initialData`), на каждый клик два запроса, первая страница может считаться как 0/1 | Убрать `useFetcher` в пользу React Query (`useQuery` с `page` из URL) или вернуть контракт `{ data }`; один источник запроса; `page` по умолчанию `1` в одном месте |
| H2 | `yearLowerLimit` возвращает timestamp и мутирует `now` | `app/components/PeriodControls.tsx:91-100` | При отсутствии `firstActivity` список лет пуст; даты периода считаются от изменённого года; `new Date()` в рендере | Вынести расчёт дат в чистую функцию (`shared/lib/date`), передавать `firstActivity`/`now` явно, не мутировать `Date`; покрыть unit-тестами |
| H3 | `AppProvider` навсегда блокирует рендер при ошибке `getCfg()` | `app/providers/AppProvider.tsx:70-76,98-100` | Белый экран без сообщения/ретрая при сетевой ошибке/500/не-JSON; `configurableHomeActivity`/`homeItems` — мёртвое состояние | Перевести загрузку конфига/сессии на React Query, рендерить error/loading UI с retry; удалить мёртвые поля или реализовать |
| H4 | `ErrorBoundary` вне `QueryClientProvider` + битая картинка | `app/root.tsx:94-136` (особенно `:111-114,119`), `QueryClientProvider` только в `:75`; `SettingsModal.tsx:57-59`, `ApiKeysModal.tsx:53` | При ошибке маршрута открытие Settings → API Keys падает с «No QueryClient set»; `../yuu.jpg` не грузится | Обернуть ErrorBoundary в тот же `QueryClientProvider` (провайдеры выше уровня ошибок), путь `/yuu.jpg` |
| H5 | Загрузка картинки трека уходит на эндпоинт альбома; id из URL | `app/components/ImageDropHandler.tsx:25-29`; `app/routes/MediaItems/MediaLayout.tsx:83` | PATCH `/album/{trackId}/image` для трека; ломается при вложенных/изменённых URL; эффект без зависимостей (`ImageDropHandler.tsx:52`) | Передавать `itemType` и `id` пропсами из `MediaLayout`, добавить зависимости эффекта, показывать ошибку пользователю |
| H6 | Мутация кэша/loader-данных в рендере | `app/components/TopItemList.tsx:31`; `app/routes/MediaItems/Artist.tsx:23-26`; `app/components/TopArtists.tsx:45-47` | Порча данных React Query/loader, непредсказуемые списки, нарушение чистоты рендера | Не мутировать входные массивы: `slice`/`filter` при рендере или передавать `offset` в API/компонент; удалить мёртвый `TopArtists` |
| H7 | `window.location.reload()` + гонка `setLoading(false)` + отсутствие инвалидации | `MediaLayout.tsx:41`, `ImageReplaceModal.tsx:30`, `LoginForm.tsx:20`, `MergeModal.tsx:49`, `Account.tsx:23`, `AliasManager.tsx:53`; `AliasManager.tsx:50-58` и др. (см. 2.5); `SetVariousArtist.tsx:37-49` | Полная перезагрузка страницы, потеря SPA-состояния, мигание спиннеров, устаревший UI после мутаций | Мутации через `useMutation`, точечная инвалидация/`setQueryData`; `isPending` из мутации; убрать reload |
| H8 | Отсутствие единого слоя API; ошибки и заголовки обрабатываются неоднородно | `api/api.ts:33-52,63-67,193-203,259-266`; 21 сырой `fetch` вне `api.ts`; `handleJson:33-39` | Дублирование логики, не-JSON ошибки роняют обработчики, часть мутаций без `Content-Type`, невозможно типизировать контракт и тестировать | OpenAPI-клиент + `shared/api` (единый `ApiError`, JSON/headers, abort), фичевые `api/queries.ts`/`mutations.ts`; запрет `fetch` вне `shared/api` |
| H9 | Дублирование загрузки/ошибок в UI-обработчиках и прямое знание URL компонентами | `TopAlbumsCard.tsx:18-19`, `TopArtistsCard.tsx:17-18`, `TopTracks.tsx:18-19`, `LastPlayed.tsx:20-29`, `ArtistAlbums.tsx:9-13`, `AllTimeStats.tsx:6`, `InterestGraph.tsx:16-17`, `ActivityGrid.tsx:27-35`, `ArtistManager.tsx:26,53,78,99`, `SetVariousArtist.tsx:37`, `WorldMapPage.tsx:53,87` | Изменение API/контракта требует правок в десятке UI-компонентов; тесты требуют мокать `fetch` по URL | Вынести запросы в `features/*/api` на базе OpenAPI-клиента; компоненты получают готовые хуки/данные |

### 3.2 Medium

| ID | Проблема | Где | Последствие | Направление |
| --- | --- | --- | --- | --- |
| M1 | Игнорируемые пропсы и захардкоженные значения | `ActivityGrid.tsx:10-18` vs `:64-67`; `ArtistAlbums.tsx:9-13,19`; `LastPlayed.tsx:38`; `PeriodSelector.tsx:22-36` | Компоненты ведут себя не так, как заявляет их API; `configurable`/`step`/`range`/`period` не работают | Либо реализовать пропсы, либо удалить их и упростить контракт; период брать из URL/параметра |
| M2 | God-components: страницы и layout смешивают данные, URL-состояние, модалки и разметку | `MediaLayout.tsx` (229), `RedirectsPage.tsx` (322), `WorldMapPage.tsx` (250), `RewindPage.tsx` (205), `ActivityGrid.tsx` (415), `ApiKeysModal.tsx` (178), `ListensTable.tsx` (177), `ArtistManager.tsx` (157) | Тяжело читать, менять и тестировать; множество `useState`/`useEffect` в одном файле | Разбить на feature-компоненты, хуки данных и чистые презентационные компоненты |
| M3 | Дублирование компонентов и логики | `TopAlbumsCard.tsx` vs `TopArtistsCard.tsx`; `AlbumChart.tsx`/`ArtistChart.tsx`/`TrackChart.tsx`; `Modal.tsx:37-81` vs `SearchModal.tsx:45-81`; три механизма confirm-удаления; три блока градиента (`TopAlbumsCard.tsx:80-104`, `TopArtistsCard.tsx:79-103`, `SearchResultItem.tsx:53-77`) | Расхождения при исправлениях, раздутый код | Общие примитивы: `Modal`/`ConfirmButton`/`TopItemsList`/`MediaCard`/`useAverageGradient`; конфигурируемый chart-компонент |
| M4 | Формы и типы `Function`/`any` | `PeriodSelector.tsx:4`, `SearchResults.tsx:11-12`, `ComboBox.tsx:6,13`, `ThemeOption.tsx:6`, `SettingsModal.tsx:14`, `EditModal.tsx:9`, `ImageDropHandler.tsx:6`, `ChartLayout.tsx:37`, `worldMap.ts:18` (`as unknown as Topology`), `Album.tsx:19`, `Artist.tsx:20`, `Track.tsx:25` | Потеря типобезопасности, рефакторинг ломает контракты незаметно | Типизировать колбэки/данные, убрать `any`/`Function`; использовать route-типы и типы OpenAPI; валидация форм (см. 6.5) |
| M5 | Смешение 3 подходов к стилям и битые классы | `app/app.css` (Tailwind + legacy), `app/themes.css` (legacy helper), `app/styles/themes.css.ts` (vanilla-extract), 74 строки inline/градиентов | Непонятно, что победит в каскаде (`.border`), неработающие классы (`fg`, `text-muted`, `hover:color-fg`), дубли шрифтов | Один подход: Tailwind v4 + CSS-переменные тем; удалить legacy helper-классы и неопределённые классы, вынести градиент в утилиту/компонент |
| M6 | Дублирование/несоответствие метаданных | `meta` только в `Home.tsx:10`; JSX `<title>/<meta>` в 5+ местах; `RedirectsPage.tsx:112` (`property="description"`) | Разные title/description, опечатки, сложно менять SEO/заголовки централизованно | Экспортировать `meta` из всех маршрутов (или из layout), убрать ручные `<title>/<meta>` из JSX |
| M7 | Ручное URL-состояние и debounce/поллинг в страницах | `WorldMapPage.tsx:31-43,50-118`; `RewindPage.tsx:27-40,65-82`; `PeriodControls.tsx:20-45`; `ChartLayout.tsx:27-28` | Расхождения между URL и локальным состоянием, лишние эффекты (`set-state-in-effect`), сложно тестировать | Общие парсеры/сериализаторы search params на фичу; запросы по параметрам через React Query (включая `refetchInterval` для `country_backfill_active`) |
| M8 | Асинхронные loading-состояния и ошибки | см. список файлов в 2.5; `LoginForm.tsx:16-24`, `Account.tsx:19-43`, `ApiKeysModal.tsx:98-118`, `ArtistManager.tsx:52-105`, `UpdateMbzID.tsx:24-32` | Спиннер гаснет сразу, кнопки не блокируются на время запроса, ошибки теряются или показываются не там | `useMutation`/`async` с `try/finally`, единый компонент кнопки с `isPending`, единый показ ошибок |
| M9 | `AppProvider`/`ThemeProvider` создают value каждый рендер; `AppProvider` не проверяет `res.ok` и не ловит ошибку конфига | `AppProvider.tsx:56-65,102-115`; `ThemeProvider.tsx:50-61,118-126` | Лишние ререндеры потребителей контекста, потенциальные ложные состояния | `useMemo` для value, вынести данные в React Query/селекторы |
| M10 | Мёртвый код и мёртвые экспорты | компоненты/иконки: `ActivityOptsSelector.tsx`, `MediaItemNote.tsx`, `PinnedItemGrid.tsx`, `PinnedItem.tsx`, `TopThreeAlbums.tsx`, `TopArtists.tsx`, `TopAlbums.tsx`, `primitives/MediaItemSkeleton.tsx`, `icons/{ChartIcon,CheckCircleIcon,GraphIcon,HomeIcon,ImageIcon,MergeIcon,SearchIcon}.tsx`; `types/timeframe.ts`; `utils.ts` (`hexToHSL`, `getRewindYear`, `blendColors`, `hsl`); `themes.css.ts:22`; `api.ts:259,261`; `ThemeHelper`; `public/{chart,home,search}.svg` | Захламление, ложные сигналы линтеров, риск случайного использования мёртвого кода | Удалять отдельными PR после подтверждения `grep`; `ThemeHelper` — в dev-only или удалить |
| M11 | `apps/web/Dockerfile` и `@react-router/serve` не соответствуют реальной сборке | `apps/web/Dockerfile:1-22`, `package.json:9,19`, корневой `Dockerfile` | Ложное ощущение двух способов деплоя, устаревший Dockerfile с npm/package-lock | Удалить `apps/web/Dockerfile`/`.dockerignore` (после проверки CI/доков); решить судьбу `start`/`@react-router/serve` (оставить только для локального превью или убрать) |
| M12 | Хрупкость к `window`/SSR и порядок провайдеров | `root.tsx:14,17,36-49`; `useWindowWidth.ts:4`; `ThemeProvider.tsx:51` | Нельзя включить SSR/тесты без правок; module-level `QueryClient` опасен при SSR; потенциальный flash темы | Инициализация `QueryClient` в функции/провайдере, ленивое чтение `window`/`localStorage` в эффектах/guard, синхронизировать initial script и тему |
| M13 | `Popup.tsx`: динамический класс `top-${space}` и неиспользуемые пропсы | `Popup.tsx:7-8,22,31` | Tailwind не генерирует класс, позиционирование ломается; мёртвый API | Использовать статические классы/`style`/`CSS var`, удалить неиспользуемые пропсы |
| M14 | `ThemeProvider`/`ThemeHelper`/`ThemeSwitcher` дублируют начальную тему и логику | `providers/ThemeProvider.tsx`, `routes/ThemeHelper.tsx`, `components/themeSwitcher/ThemeSwitcher.tsx` | Расхождения в поведении тем, лишний код | Один модуль тем/токенов, `ThemeHelper` — только dev |

### 3.3 Low

- Наименование файлов/маршрутов непоследовательно: `RedirectsPage`, `WorldMapPage`, `RewindPage` против `Charts/Listens`, `MediaItems/Album`; в `api/api.ts` — смесь `getItemsArgs`/`ImageList`/`timeframe`.
- 25 `console.*` в 16 файлах (включая `entry.server.tsx:68`, `root.tsx:44`, `api.ts`); отладочный `console.log(album)` в `MediaItems/Album.tsx:22`.
- `apps/web/public/{chart,home,search}.svg` не используются.
- Захардкоженные строки периода `"all_time"` в `LastPlayed.tsx:38`, `ArtistAlbums.tsx:11`.
- В `Listens.tsx:55-62,70-77` два одинаковых блока Prev/Next (верх/низ) — вынести в компонент пагинации.
- `useLoaderData()` без типов в `Track.tsx:25`; неиспользуемые/лишние типы в `api.ts`.
- В `RedirectsPage.tsx:112` неверный атрибут `property="description"`.
- В `app/root.tsx:119` путь к картинке относительный (`../yuu.jpg`) вместо `/yuu.jpg`.
- `MediaLayout.tsx:68`: `props.musicbrainzId != null` при типе `string` — проверка не отражает реальное отсутствие значения (пустая строка).
- `api.ts:150` `createApiKey` — стрелочная функция, остальные — `function`; смешение стилей.
- `ThemeProvider.tsx:54`: сложное тернарное выражение с приоритетом операторов — читаемость/риск ошибки.

### 3.4 Матрица «нарушение → правила целевой архитектуры»

| Нарушение сейчас | Правило в целевой архитектуре |
| --- | --- |
| UI-компоненты вызывают `fetch`/`apiFetch` и знают URL (`TopAlbumsCard.tsx:18-19`, `ArtistManager.tsx:26` и др.) | Компоненты не импортируют `shared/api/client` напрямую и не содержат строк `/apis/...`; только хуки из `features/*/api` |
| `fetch` вне `shared/api` (21 вызов) | Запрет `fetch` вне `shared/api/client.ts` правилом линтера |
| `window.location.reload()` (6 мест) | Запрет `location.reload()`; мутации обновляют кэш/инвалидируют ключи |
| Ручное `setLoading` + `.then` | Только `useMutation`/`useQuery` состояния (`isPending`, `isError`, `error`) |
| Мутации данных в рендере (`splice`) | Чистые вычисления; ESLint/oxlint-правила на purity и запрет мутаций входных пропсов в ревью |
| `any`/`Function` в публичных пропсах | `no-explicit-any`-политика; типы из OpenAPI и route typegen |
| Legacy helper-классы, неопределённые классы | Только Tailwind-токены/CSS-переменные из одного файла токенов; запрет новых классов в `app/themes.css` (файл удаляется) |
| Прямые `localStorage`/`window` в рендере | Доступ к браузерным API в эффектах/обработчиках или через `shared/lib` с guard |
| `<title>/<meta>` в JSX | `export const meta` в route-модулях |

## 4. Зависимости

### 4.1 Фактическое использование (`package.json`)

| Пакет | Версия в `package.json` | Где используется (проверено) | Вывод |
| --- | --- | --- | --- |
| `@radix-ui/react-tabs` | `^1.1.13` | `app/components/modals/SettingsModal.tsx:1` | Используется |
| `@react-router/node` | `^7.15.0` | `app/entry.server.tsx:16` | Используется server-entry; проверить необходимость в SPA-сборке |
| `@react-router/serve` | `^7.15.0` | Только скрипт `start` (`package.json:9`); импортов нет | Кандидат на удаление вместе со скриптом (прод раздаёт Go) |
| `@recharts/devtools` | `^0.0.13` | Нигде | Удалить |
| `@tanstack/react-query` | `^5.100.9` | 16 файлов (`root.tsx:1` + 15 компонентов) | Ядро; стандартизировать |
| `@vanilla-extract/css` | `^1.20.1` | `app/styles/themes.css.ts:1` | Используется для тем; решить судьбу на P3 (оставить единственным генератором тем или заменить CSS-vars) |
| `color.js` | `^1.2.0` | `ChartLayout.tsx:2`, `MediaLayout.tsx:2` | Используется; обернуть в общий хук/утилиту |
| `d3-geo` | `^3.1.2` | `app/utils/worldMap.ts:3` | Используется |
| `downshift` | `^9.3.2` | `ComboBox.tsx:2`, `MergeComboBox.tsx:2` | Используется |
| `isbot` | `^5.1.40` | `app/entry.server.tsx:17` | Используется server-entry |
| `lucide-react` | `^1.14.0` | 15 файлов | Используется; удалить мёртвые самописные иконки |
| `react` / `react-dom` | `^19.2.6` | Ядро | Используется |
| `react-is` | `^19.2.6` | Нигде | Удалить |
| `react-router` | `^7.15.0` | Маршруты, loader'ы, `Link`, `Outlet` и т. д. | Ядро |
| `recharts` | `^3.8.1` | `InterestGraph.tsx:3` | Используется; кандидат на lazy-load (тяжёлый) |
| `semver` | `^7.8.0` | `AppProvider.tsx:3` | Используется |
| `topojson-client` | `^3.1.0` | `app/utils/worldMap.ts:4` | Используется |
| `world-atlas` | `^2.0.2` | `app/utils/worldMap.ts:5` | Используется; кандидат на lazy-load |

DevDependencies:

| Пакет | Версия | Использование | Вывод |
| --- | --- | --- | --- |
| `@react-router/dev` | `^7.15.0` | `vite.config.ts:1` (`reactRouter`), build/typegen | Используется |
| `@tailwindcss/vite`, `tailwindcss` | `^4.3.0` | `vite.config.ts:2,9`, `app/app.css:2` | Используется |
| `@vanilla-extract/vite-plugin` | `^5.2.2` | `vite.config.ts:3,9` | Используется (пока есть `themes.css.ts`) |
| `@types/d3-geo`, `@types/semver`, `@types/topojson-client`, `@types/topojson-specification`, `@types/node`, `@types/react`, `@types/react-dom` | см. `package.json:40-46` | Типы | Используются |
| `oxfmt` | `^0.62.0` | Скрипты `fmt`/`fmt:check`, конфиг | Используется |
| `oxlint` | `^1.77.0` (в lock установлена `1.98.0`) | Скрипт `lint`, `oxlint.config.ts` | Используется |
| `typescript` | `^6.0.3` | typecheck | Используется |
| `vite` | `^8.0.11` | сборка/dev | Используется |
| `vite-tsconfig-paths` | `^6.1.1` | Нигде (в `vite.config.ts:23` нативный `resolve.tsconfigPaths: true`) | Удалить |

### 4.2 Предлагаемые изменения зависимостей (без установки в рамках аудита)

| Задача | Кандидаты | Комментарий |
| --- | --- | --- |
| Типизированный клиент API | `openapi-typescript` + `openapi-fetch` либо `orval` (версии **проверить актуальные**) | Сгенерировать типы/клиент в `app/shared/api/generated/`; сначала нужна OpenAPI-спецификация от Go-бэкенда (в репозитории её нет) |
| Формы и валидация | `react-hook-form`, `zod`, `@hookform/resolvers` (версии проверить) | Нужны, если после P2 формы останутся нетривиальными; для мелких форм можно обойтись `useMutation` + локальным состоянием |
| Условные классы | `clsx`, `tailwind-merge` (версии проверить) | Упрощают композицию Tailwind-классов; не обязательны |
| Тесты | `vitest`, `@testing-library/react`, `@testing-library/jest-dom`, `jsdom` (или `happy-dom`), `msw` (версии проверить) | Unit/компонентные тесты и моки API; e2e — опционально через существующий `playwright-cli`/Playwright |
| Состояние | **не добавлять** Redux/Zustand/MobX | Достаточно React Query + URL/local state + контекст темы/сессии |
| Удалить | `react-is`, `@recharts/devtools`, `vite-tsconfig-paths`; опционально `@react-router/serve` | Перед удалением `@react-router/serve` проверить, не используется ли `start` в документации/скриптах |

## 5. Выводы oxlint / tsc / oxfmt

### 5.1 Команды и результаты

| Команда | Exit | Результат |
| --- | ---: | --- |
| `pnpm --filter @koito/web lint` | 0 | 0 errors, **54 warnings** в 24 файлах; версия oxlint — 1.98.0 |
| `pnpm --filter @koito/web typecheck` | 0 | `react-router typegen && tsc`; 3 предупреждения `The 'envFile' option is deprecated, please use 'envDir: false' instead.` |
| `tsc --noEmit --noUnusedLocals --noUnusedParameters` | 0 | Чисто (но флаги не включены в `tsconfig.json`) |
| `pnpm --filter @koito/web fmt:check` | 0 | `oxfmt --check`: 112 файлов, формат корректен |

### 5.2 Распределение 54 warning по правилам

Все правила ниже включены как `warn` в секции `// Tech debt` (`oxlint.config.ts:17-25`).

| Правило | Кол-во |
| --- | ---: |
| `react(exhaustive-effect-dependencies)` | 13 |
| `react(set-state-in-effect)` | 12 |
| `react(no-array-index-key)` | 10 |
| `react-hooks(exhaustive-deps)` | 10 |
| `react(purity)` | 5 |
| `react(jsx-no-constructed-context-values)` | 2 |
| `react(refs)` | 1 |
| `react(memo-dependencies)` | 1 |
| **Итого** | **54** |

### 5.3 Файлы с предупреждениями

| Файл | Кол-во |
| --- | ---: |
| `app/components/ActivityGrid.tsx` | 6 |
| `app/components/modals/SearchModal/SearchModal.tsx` | 5 |
| `app/routes/WorldMapPage.tsx` | 4 |
| `app/providers/AppProvider.tsx` | 4 |
| `app/components/modals/EditModal/ArtistManager.tsx` | 4 |
| `app/components/MergeComboBox.tsx` | 4 |
| `app/components/ActivityOptsSelector.tsx` | 3 (мёртвый файл) |
| `app/routes/RewindPage.tsx` | 2 |
| `app/routes/Charts/ChartLayout.tsx` | 2 |
| `app/components/PeriodSelector.tsx` | 2 |
| `app/components/LastPlayed.tsx` | 2 |
| `app/components/ImageDropHandler.tsx` | 2 |
| `app/components/ComboBox.tsx` | 2 |
| `app/components/AllTimeStats.tsx` | 2 |
| `ThemeProvider.tsx`, `TopItemList.tsx`, `TopCardSkeleton.tsx`, `Popup.tsx`, `PeriodControls.tsx`, `Modal.tsx`, `SetVariousArtist.tsx`, `AliasManager.tsx`, `ApiKeysModal.tsx`, `AddListenModal.tsx` | по 1 |

### 5.4 Интерпретация

- `0 errors` возникает потому, что проблемные React-правила понижены до `warn` вручную; все 54 предупреждения — это реальный техдолг (даты в рендере, `setState` в эффектах, `window.location`/`document` в рендере, мутации, контекст без memo, `ref.current` в рендере, индексы как ключи). Чистый `tsc` при этом не гарантирует отсутствие проблем: `strict: true` включён, но `noUnusedLocals`/`noUnusedParameters` не включены в конфиг, а касты `as any`/`as unknown as` проходят проверку.
- Предупреждения `envFile` при `typecheck` приходят из внешнего инструментария (не ошибки кода); при обновлении конфигурации Vite/React Router их стоит убрать, но это не блокер.
- Форматирование полностью соответствует `oxfmt` (112 файлов) — отдельный источник долга отсутствует.
- В `oxlint.config.ts` стоит после исправления предупреждений: (1) перевести правила Tech debt из `warn` в `error` (или хотя бы `react/purity`, `react/set-state-in-effect`, `react/exhaustive-effect-dependencies`), (2) добавить `no-restricted-globals`/`no-restricted-imports` для границ слоёв, (3) добавить правила против `any`/`Function` и `window.location.reload()` (проверить доступные имена правил в установленной версии oxlint; при нехватке — ESLint/кастомные правила).

## 6. Целевая архитектура и правила

### 6.1 Принципы

1. **Один слой серверных данных** — React Query владеет всеми серверными данными; route-модули остаются тонкими. Допустимый `clientLoader` только как prefetch через `queryClient.ensureQueryData` с теми же `queryOptions`, без собственного `fetch` и без дублирующего состояния.
2. **Один API-клиент** — типы и вызовы генерируются из OpenAPI/контракта в `shared/api`; ни UI, ни route-модули не знают URL.
3. **Фичевая вертикаль** — каждая предметная область (`tracks`, `artists`, `albums`, `listens`, `charts`, `search`, `redirects`, `world-map`, `rewind`, `theme`, `auth`) имеет `api/`, `components/`, `model/` и публичный `index.ts`; фичи не лезут во внутренности друг друга.
4. **URL — источник истины для навигационного состояния** (период, страница, фильтры, выбранный артист/страна); парсинг/сериализация — в типизированных функциях фичи.
5. **Ошибки и загрузка** — единый `ApiError`, состояния `isPending`/`isError` из хуков, глобальный ErrorBoundary с провайдерами, локальные error/retry-блоки; никаких «вечных null».
6. **Стили** — Tailwind v4 + CSS-переменные тем из одного источника; legacy helper-классы и произвольные inline-стили исчезают; динамические классы не конкатенируются.
7. **Типобезопасность** — без `any`/`Function` в публичных контрактах, генерация типов маршрутов (`Route.ComponentProps`, типы `+types`), строгие TS-флаги и правила линтера.

### 6.2 Целевая структура каталогов

```text
apps/web/
  app/
    root.tsx
    routes.ts
    routes/
      home/route.tsx
      charts/route.tsx              # layout вкладок/навигации без fetch
      charts/albums.tsx
      charts/artists.tsx
      charts/tracks.tsx
      listens.tsx
      rewind.tsx
      world-map.tsx
      redirects.tsx
      media/album.tsx
      media/artist.tsx
      media/track.tsx
      theme-helper.tsx              # только dev или удалить
    features/
      albums/
        api/queries.ts              # albumQueryOptions, useAlbum
        api/mutations.ts            # useMergeAlbums, useReplaceImage, ...
        api/keys.ts                 # albumKeys
        components/AlbumPage.tsx
        components/AlbumHeader.tsx
        model/selectors.ts
        index.ts
      artists/ ...
      tracks/ ...
      listens/ ...
      charts/ ...
      search/ ...
      redirects/ ...
      world-map/ ...
      rewind/ ...
      theme/ ...
      auth/ ...
    shared/
      api/
        client.ts                   # openapi-fetch / http-обёртка, middleware, baseUrl
        generated/schema.d.ts       # генерация из OpenAPI
        errors.ts                   # ApiError, normalizeError
      ui/
        Button.tsx
        AsyncButton.tsx
        ConfirmButton.tsx
        Card.tsx
        Modal.tsx                   # единый focus-trap/portal/outside-click
        Skeleton.tsx
        Combobox.tsx
        Pagination.tsx
        Toast.tsx
      hooks/
        useDebouncedValue.ts
        useMediaQuery.ts
        useAverageGradient.ts
      lib/
        date.ts
        format.ts
        color.ts
        cn.ts
        tz.ts
      providers/
        QueryProvider.tsx
        SessionProvider.tsx         # или configQuery в root
        ThemeProvider.tsx
      styles/
        tokens.css                  # CSS-переменные/темы (или themes.css.ts)
        index.css                   # @import tailwindcss + tokens
  api/                              # удаляется после миграции
  test/
    setup.ts
    mocks/
```

Пояснения:

- `app/routes/*` — только композиция: поиск/валидация параметров, выбор feature-компонентов, `meta`, при необходимости `clientLoader` с `queryClient.ensureQueryData`. Никаких `useEffect(() => fetch(...))`, `window.location`, `console.log`.
- `features/*/api` — единственное место, где фича знает эндпоинты (через `shared/api/client`), ключи и `queryOptions`. `features/*/index.ts` — публичный API фичи; кросс-фичевые импорты только через него.
- `shared/ui` — презентационные примитивы без знания о домене; `shared/lib` — чистые функции (даты, форматирование, цвета).
- Во время миграции старые файлы можно оставлять как re-export-шимы, но новые импорты идут только по новой структуре; после миграции `apps/web/api/api.ts` удаляется.

### 6.3 Данные: OpenAPI-клиент + React Query

Целевой поток:

```text
component -> useQuery/useMutation (features/*/api)
          -> queryOptions / mutationFn
          -> shared/api/client (openapi-fetch / wrapper)
          -> /apis/web/v1/...
```

Схема (имена условные, точный синтаксис сверить с версиями `openapi-fetch`/`orval`):

```ts
// shared/api/client.ts
import createClient from "openapi-fetch";
import type { paths } from "./generated/schema";

export const api = createClient<paths>({ baseUrl: "" });

export async function unwrap<T>(result: { data?: T; error?: unknown; response: Response }): Promise<T> {
  if (!result.response.ok || result.error !== undefined) {
    throw normalizeApiError(result.error, result.response);
  }
  return result.data as T;
}

// features/albums/api/queries.ts
import { queryOptions } from "@tanstack/react-query";
import { api, unwrap } from "~/shared/api/client";

export const albumKeys = {
  all: ["albums"] as const,
  detail: (id: number) => [...albumKeys.all, "detail", id] as const,
  top: (args: TopAlbumsArgs) => [...albumKeys.all, "top", args] as const,
};

export const albumQueryOptions = (id: number) =>
  queryOptions({
    queryKey: albumKeys.detail(id),
    queryFn: async () => {
      return unwrap(await api.GET("/apis/web/v1/album/{id}", { params: { path: { id } } }));
    },
  });
```

Правила данных:

- Мутации — только `useMutation`; после успеха инвалидировать конкретные ключи (например, `artistKeys.detail(id)`, `albumKeys.detail(id)`, `top*` при слиянии) или обновлять `setQueryData`; **не** `window.location.reload()`.
- Ошибки: `shared/api/errors.ts` нормализует JSON `{ error }`, текст и сетевые ошибки в `ApiError`; UI показывает сообщение из `error.message` (или человекочитаемый маппинг).
- `clientLoader` (если нужен) вызывает `queryClient.ensureQueryData(albumQueryOptions(id))` и возвращает `null`; в `Component` — `useQuery(albumQueryOptions(id))`. Это исключает второй кэш и дублирование запросов.
- Abort: `queryFn: ({ signal }) => ...` прокидывает `signal` в клиент; для `average()`/цветовых вычислений — отмена устаревших обновлений состояния.
- Polling `WorldMapPage` (`country_backfill_active`) выражается через `refetchInterval: (query) => query.state.data?.country_backfill_active ? 15000 : false`.
- URL-параметры (страница, период, `q`, `country`) читаются через типизированный парсер `features/*/model/searchParams.ts` и передаются в ключ запроса.
- Конфиг/сессия: `useQuery(sessionQueryOptions)`, `useQuery(configQueryOptions)` в `root`/провайдере; при ошибке конфига рендерить экран ошибки с кнопкой «Повторить», а не `return null`.

### 6.4 UI-примитивы и декомпозиция

- **`shared/ui/Modal`** — один focus-trap/portal/outside-click/escape/анимация; `SearchModal` и `SettingsModal` используют его, а не дублируют.
- **`AsyncButton`** — принимает `isPending`, блокирует кнопку и показывает спиннер; убирает ручные `setLoading` и гонки.
- **`ConfirmButton`** — единый паттерн подтверждения удаления (вместо трёх реализаций), с настраиваемым таймаутом/текстом.
- **`Pagination`** — Prev/Next/номер страницы для charts/listens.
- **Медиа-страницы**: `MediaLayout` разбивается на `MediaHeader` (обложка, метаданные, кнопки), `MediaModals` (набор модалок по типу), `MediaStats` (график/интерес/активность), `MediaSubContent`; данные — из фичевых хуков. `ImageDropHandler` получает `id`/`type`/`onComplete` явно.
- **Списки/карточки**: общий `TopItemsCard`/`TopItemList` с конфигурацией типа (`album|artist|track`) и без мутаций `data.items`; `TopAlbumsCard`/`TopArtistsCard`/`TopTracks` используют его.
- **Страницы**: `RedirectsPage`, `WorldMapPage`, `RewindPage`, `ActivityGrid` делятся на контейнер (хуки/данные/URL) и презентационные компоненты; тяжёлые части (recharts, world-atlas) подключаются лениво (`React.lazy`/`Suspense`) на уровне маршрута/виджета.
- **`ThemeHelper`** — либо удалить, либо оставить только при `import.meta.env.DEV` (не регистрировать маршрут в прод-сборке), после чего почистить связанные legacy-классы.

### 6.5 Формы

- Для текущих форм (`LoginForm`, `Account`, `ApiKeysModal`, `AliasManager`, `AddListenModal`, `MergeModal`, `SearchModal`) — единый подход:
  - небольшие формы: локальное состояние + `useMutation` (pending/error), без `action="#"`;
  - если после декомпозиции формы станут сложнее — `react-hook-form` + `zod` (схемы в `features/*/model/schema.ts`, версии проверить).
- Ошибки полей и серверные ошибки показывать рядом с полем/формой; `setError` из `api.ts` заменить на нормализованный `ApiError`.
- `onSelect`/`onChange`-колбэки типизировать дженериками (`<T>`), без `Function`/`any`.

### 6.6 Стили и темы

- **Единый источник токенов**: `shared/styles/tokens.css` (или оставить `styles/themes.css.ts` как единственный генератор CSS-переменных, но не смешивать с ручными helper-классами). Токены: `--color-bg`, `--color-bg-secondary`, `--color-fg`, `--color-primary`, статусные цвета, радиусы, шрифты.
- **Только Tailwind v4** для разметки/утилит; удалить `app/themes.css` (legacy helper) после замены использований:
  - `fg` → `text-(--color-fg)`/`text-fg` (по выбранной схеме токенов);
  - `text-muted` → `text-(--color-fg-secondary)`/`text-(--color-fg-tertiary)`;
  - `hover:color-fg` → `hover:text-(--color-fg)`;
  - `.border` больше не переопределять вручную (пограничные цвета — `border-(--color-border)`/`border-(--color-bg-tertiary)`);
  - `.link` — либо удалить, либо определить `--color-link`/`--color-link-hover` в токенах.
- **Шрифты**: оставить один осознанный стек (например, Inter как основной или Jost/League Spartan — решить), убрать лишние `@import` и дублирующие `links`.
- **Градиенты/цвета**: один хук `useAverageGradient(imageSrc, opts)` (или серверный/кэшированный цвет) + CSS-переменная на контейнере; убрать копипасту `linear-gradient` из `TopAlbumsCard`/`TopArtistsCard`/`SearchResultItem`, inline-стили свести к допустимому минимуму.
- **Динамические классы**: запретить конкатенацию вида `` `top-${space}` ``; использовать `style`/CSS-переменные или словарь статических классов.
- **Инициализация темы**: один inline-скрипт (или один ключ `localStorage`) синхронно выставляет и `data-theme`, и `bgcolor`; `ThemeProvider` читает начальное значение через безопасный хелпер, а не в рендере напрямую.

### 6.7 Роутинг, метаданные, обработка ошибок

- Каждый маршрут экспортирует `meta` (title/description), а не рендерит `<title>`/`<meta>` в JSX; динамические title (`RewindPage`, `ChartLayout`, `MediaLayout`) формируются в `meta` по `loaderData`/параметрам (или через `useMatches`/layout-хелпер). Исправить `RedirectsPage.tsx:112`.
- Типы маршрутов: `import type { Route } from "./+types/..."`; `Route.ComponentProps`, `Route.LoaderArgs`, `Route.MetaArgs` вместо ручных `useLoaderData<...>()` и `as`.
- `ErrorBoundary` root оборачивается в те же провайдеры, включая `QueryClientProvider`; для фичевых ошибок — локальные error-компоненты/`errorElement` (по необходимости).
- `QueryClient` создаётся фабрикой (`createQueryClient()`), чтобы можно было пересоздавать в тестах/при SSR; дефолты (`staleTime`, `retry`) задаются централизованно.

### 6.8 Правила для линтера/ревью (границы слоёв)

| Слой | Может импортировать | Запрещено | Правило/проверка |
| --- | --- | --- | --- |
| `app/routes/*` | `features/*` (публичный `index.ts`), `shared/*` | `fetch`, `window.location.reload`, прямые импорты `features/*/components/*` в обход индекса | `no-restricted-imports`/`no-restricted-globals`; ревью |
| `features/*/components` | `features/*/api`, `features/*/model`, `shared/*` | `fetch`, `shared/api/client` напрямую, другие фичи в обход `index.ts` | те же правила + `import/no-restricted-paths` при наличии |
| `features/*/api` | `shared/api/*`, `features/*/model` | React-компоненты, `window` | ревью/линтер |
| `shared/*` | `shared/*`, внешние библиотеки | `features/*`, `routes/*`, строки `/apis/` | `no-restricted-imports` |
| Все | — | `any`, `Function` в публичных пропсах, `console.log` в прод-коде, мутации входных пропсов/кэша | `no-explicit-any`/`no-console` (проверить наличие в oxlint; иначе ESLint/TS), code review |

Дополнительно к `oxlint.config.ts`:

- После P0–P3 поднять правила `// Tech debt` из `warn` в `error`.
- Включить `noUnusedLocals`/`noUnusedParameters` в `tsconfig.json` (после проверки, что ad-hoc запуск остаётся чистым — сейчас он чист; учесть возможные будущие исключения).
- Запретить `window.location.reload()` и `fetch` вне `shared/api` (через `no-restricted-syntax`/`no-restricted-globals`).
- Включить стилевые правила, соответствующие выбранному стилю (если принято), но не смешивать с форматированием `oxfmt`.

## 7. Поэтапный план рефакторинга

Каждый этап — отдельные небольшие PR с зелёным `make check`; миграция фич идёт инкрементально, без «большого взрыва». В рамках текущего аудита ничего из этого не выполнялось.

### P0. Баги и безопасная чистка (без новых зависимостей)

Цель: убрать критические дефекты и мёртвый код, не меняя архитектуру целиком.

1. `ChartLayout`/`AlbumChart`/`ArtistChart`/`TrackChart`/`Listens`: единый контракт данных, убрать `useFetcher`-ключ `fetcher.data?.[endpoint]` и двойной `fetcher.load`; выровнять `page` по умолчанию; убрать `as any`.
2. `PeriodControls`: исправить `yearLowerLimit` (не использовать результат `setFullYear` и не мутировать `Date`), вынести расчёт дат в чистую функцию; убрать impure-вызовы из рендера.
3. `ImageDropHandler` + `MediaLayout`: передавать `itemType`/`id` явно, исправить тип для трека, добавить зависимости эффекта, показывать ошибку загрузки.
4. `AppProvider`: обработать ошибку `getCfg()` (error state + retry, не `return null` навсегда); проверить `res.ok` у `/user`; удалить мёртвые `configurableHomeActivity`/`homeItems` (или реализовать); определиться с версией/обновлениями (см. открытые вопросы).
5. `ErrorBoundary`: обернуть в `QueryClientProvider`; исправить `src` на `/yuu.jpg`; проверить сценарий ошибки + открытие Settings/API Keys.
6. Мутации в рендере: `TopItemList`/`Artist` (и мёртвый `TopArtists` удалить) — заменить `splice` на чистые выборки.
7. Быстрые правки мутаций: `SetVariousArtist` инвалидирует `["get-album", id]`; заменить `window.location.reload()` на `invalidateQueries`/локальное обновление там, где это безопасно; исправить `setLoading`-гонки (минимум `try/finally` или `async/await`).
8. `RedirectsPage.tsx:112`: `property` → `name`.
9. Удалить подтверждённый мёртвый код и неиспользуемые зависимости/ассеты/`apps/web/Dockerfile` (отдельными commit'ами): 15 мёртвых компонентов/иконок, `types/timeframe.ts`, мёртвые утилиты/экспорты, `THEME_KEYS`, `react-is`, `@recharts/devtools`, `vite-tsconfig-paths`, неиспользуемые `public/*.svg`; `ThemeHelper` — dev-only или удалить.
10. Убрать отладочные `console.log` из пользовательских сценариев (или заменить на контролируемый логгер).

Definition of Done: все перечисленные сценарии проверены вручную (страницы charts/listens, загрузка обложки трека, редиректы, настройки при ошибке маршрута, удаление/слияние), `make check` зелёный; новых зависимостей нет.

### P1. Данные и API: OpenAPI-клиент + React Query

1. Зафиксировать контракт: получить/сгенерировать OpenAPI-спецификацию для `/apis/web/v1/*` (на стороне Go или вручную как временный `openapi.yaml`; проверить, нет ли уже генератора). Это отдельная задача с бэкендом.
2. Добавить генератор (`openapi-typescript` + `openapi-fetch` или `orval`, версии проверить) и скрипт генерации в `package.json`/`Makefile`; сгенерировать `app/shared/api/generated/`.
3. Создать `app/shared/api/{client,errors}.ts`: единый клиент, `unwrap`, `ApiError`, обработка не-JSON/сетевых ошибок, `Content-Type` для JSON-мутаций.
4. Завести `features/*/api/{keys,queries,mutations}.ts` по фичам; перенести туда все вызовы из `api/api.ts`, компонентов и loader'ов; удалить дублирующие обёртки.
5. Перевести загрузку/мутации на React Query: `useQuery`/`useMutation`, инвалидация ключей вместо reload; `WorldMapPage` polling через `refetchInterval`; `useInfiniteQuery`/пагинация для charts/listens, если удобно.
6. Перевести `clientLoader` на `queryClient.ensureQueryData` (или убрать loader'ы, оставив `useQuery` + skeleton); удалить ручные `useEffect(() => fetch(...))` и ручной `setLoading`.
7. Включить тестовый фундамент: `vitest` + RTL + MSW (версии проверить), написать тесты на чистые функции (`PeriodControls`/даты, парсеры URL, градиент) и ключевые хуки/компоненты.
8. После миграции удалить `apps/web/api/api.ts` (или оставить только совместимый реэкспорт на один релиз).

Definition of Done: `grep -R "fetch(" app` не находит вызовов вне `shared/api` (кроме допустимых внешних, если решено их оставить); нет `window.location.reload()`; все страницы используют общий кэш React Query; тесты на даты/URL/ключевые хуки зелёные.

### P2. Декомпозиция фич и UI-примитивы

1. Ввести структуру `app/features/*` и `app/shared/{ui,hooks,lib}`; перенести фичи по одной (сначала `redirects`, `rewind`, `world-map`, затем charts/media/listens/search/auth/theme).
2. Вынести примитивы: `Modal` (один focus-trap), `AsyncButton`, `ConfirmButton`, `Pagination`, `Card`, `Skeleton`, `Combobox` (обёртка над downshift с типизацией), `useAverageGradient`.
3. Разбить `MediaLayout`, `RedirectsPage`, `WorldMapPage`, `RewindPage`, `ActivityGrid`, `ApiKeysModal`, `ListensTable`, `ArtistManager`, `MergeModal` на контейнеры/представления; вынести URL-парсеры в `model/`.
4. Устранить дубли: `TopAlbumsCard`/`TopArtistsCard`/`TopTracks` → общий компонент; `AlbumChart`/`ArtistChart`/`TrackChart` → конфигурируемый chart/route-компонент; `SearchModal` → `Modal`; три confirm-механизма → `ConfirmButton`.
5. Формы: типизировать колбэки, убрать `action="#"`, ввести `useMutation`-состояния; при необходимости подключить `react-hook-form` + `zod` (решение по объёму форм).
6. Убрать неиспользуемые пропсы (`ActivityGrid`/`ArtistAlbums`/`PeriodSelector`/`Popup`/`PeriodControls` — либо реализовать, либо удалить), синхронизировать `period` с URL/параметрами.
7. Ленивая загрузка тяжёлых виджетов (`InterestGraph`/recharts, `WorldMap`/world-atlas) через `React.lazy`/`Suspense` (или route-level `lazy`), с fallback-skeleton.

Definition of Done: ни один route-модуль не содержит `fetch`/больших блоков UI-логики; новые примитивы используются минимум в двух местах; дублирующиеся компоненты удалены; `make check` зелёный, визуальная проверка ключевых страниц (desktop/mobile).

### P3. Стили, типы и линтер

1. Стили: выбрать единый источник токенов, удалить `app/themes.css` legacy-классы (после замены всех использований), починить неопределённые классы/переменные, убрать конфликт `.border`, унифицировать шрифты, вынести градиенты в хук/компонент.
2. `ThemeProvider`/`ThemeHelper`/`ThemeSwitcher`: один модуль тем и начальной инициализации; `ThemeHelper` только dev.
3. Типы: заменить `Function`/`any` на конкретные типы/дженерики; использовать route typegen (`Route.ComponentProps`, `+types`) и типы OpenAPI; убрать `as`-касты в route-файлах; включить `noUnusedLocals`/`noUnusedParameters`.
4. Линтер: перевести исправленные правила Tech debt в `error`; добавить правила границ слоёв/`no-restricted-globals`/`no-explicit-any`/`no-console` (по доступности в oxlint, иначе ESLint или TS-правила); исправить оставшиеся 54 предупреждения и не допускать новых.
5. Обновить `AGENTS.md`/документацию фронтенда: структура, правила импортов, где живёт API, как добавлять фичу/запрос/тест.

Definition of Done: `oxlint` без предупреждений (или только явно разрешённые исключения с комментарием), `tsc` с включёнными strict-флагами без ошибок, в `app/` нет неопределённых CSS-классов и legacy helper-классов.

### P4. Метаданные, тесты, производительность и документация

1. Метаданные: `meta` во всех маршрутах, убрать JSX `<title>/<meta>`, починить description в редиректах; проверить поведение в SPA (заголовок вкладки при навигации).
2. Тесты: расширить покрытие — критичные формы/модалки, charts-пагинация, загрузка изображений, ошибки API/ErrorBoundary, темы; опционально e2e-сценарии через Playwright.
3. Производительность: code splitting тяжёлых страниц (`world-map`, `rewind`, `charts` с recharts, `ThemeHelper` вне прода), проверить бандл и загрузку `world-atlas`/`recharts`; при необходимости prefetch данных на hover/навигации через `queryClient.prefetchQuery`.
4. Наблюдаемость/ошибки: единый логгер/тосты, убрать оставшиеся `console.*`; проверить обработку 401/403 (редирект на логин/обновление сессии) и поведение при `user === null`.
5. Ревизия `@react-router/serve`, `entry.server.tsx`, `apps/web/Dockerfile` и документации деплоя; решить окончательно, что удаляется.

Definition of Done: есть автотесты на критичные сценарии и CI-запуск; тяжёлые фичи не попадают в начальный бандл без необходимости; документация соответствует фактической структуре.

## 8. Риски и ограничения

- **OpenAPI-спецификация отсутствует в репозитории** (проверено `grep -rli openapi`). Генерация клиента в P1 требует предварительной работы на бэкенде или временного ручного контракта; нельзя начинать массовую замену API-слоя, пока контракт не зафиксирован.
- **Поведение API**: `handleJson` и сырые `fetch` сейчас местами не проверяют `r.ok`; переход на строгий клиент может «вскрыть» скрытые ошибки (например, эндпоинты, возвращающие не-JSON, или мутации без `Content-Type`, которые Go принимал). Каждую фичу мигрировать и проверять вручную/тестами.
- **Удаление зависимостей/файлов**: перед удалением `@react-router/serve`/скрипта `start` и `apps/web/Dockerfile` проверить CI, Makefile, README/доки и локальные инструкции разработчиков; `@react-router/node`/`isbot`/`entry.server.tsx` не трогать без проверки сборки в SPA-режиме (`react-router build`).
- **Темы/vanilla-extract**: не удалять `themes.css.ts`/плагин до переноса токенов; сохранение паритета тем (включая custom theme в `localStorage`) нужно проверять визуально.
- **CSS-каскад**: удаление legacy helper-классов может изменить внешний вид там, где `.border`, `.bg`, `.error` и др. случайно перекрывали Tailwind; менять постранично со скриншотами/визуальной проверкой.
- **Tailwind v4**: не использовать динамическую конкатенацию классов; при сомнениях проверять попадание классов в итоговый CSS-бандл.
- **SPA-режим**: сейчас нет SSR, но module-level `QueryClient`, `window` в инициализаторах и `localStorage` в рендере делают будущий SSR и тесты хрупкими; исправлять постепенно, не ломая текущий SPA.
- **Не делать «большой взрыв»**: сначала P0-баги и чистка, затем данные, затем компоненты/стили/типы; каждая миграция — отдельный PR с зелёным `make check`.

## 9. Открытые вопросы и что проверить

1. **OpenAPI**: планируется ли отдавать/коммитить спецификацию из Go-бэкенда (или генерировать из кода)? В репозитории её нет — нужно решение до P1.
2. **`entry.server.tsx`, `@react-router/node`, `isbot`, `@react-router/serve`, `start`**: нужны ли они для локального превью/будущего SSR, или удаляем `start`/`@react-router/serve`? Проверить `Makefile`, CI и документацию.
3. **Шрифты**: какой шрифт канонический — Inter (подключён в `root.tsx`) или Jost/League Spartan (в `app.css`)? От этого зависит очистка `links`/`@import`.
4. **`AppProvider`**: поля `configurableHomeActivity`, `homeItems` и сеттеры — наследие или планируемая функциональность? Версия `pkg.version = "dev"` без `VITE_KOITO_VERSION`: как должно работать определение обновлений в dev/проде (можно ли брать версию из `/api`/`/config` или считать только при наличие env)?
5. **`ThemeHelper`**: удалить или оставить dev-only маршрутом (`import.meta.env.DEV`)?
6. **`ArtistAlbums` `period`**: должен ли компонент принимать период извне (сейчас всегда `all_time`), и аналогично `LastPlayed`?
7. **Формат ошибок API**: всегда ли бэкенд возвращает JSON `{ "error": "..." }` для ошибок, включая 404/500/прокси? Нужно ли поддерживать текстовые ответы в `ApiError`?
8. **Формы**: достаточно ли `useMutation` + локального состояния или нужны `react-hook-form` + `zod`? Оценить после P2.
9. **Тесты**: где запускать (`Makefile`/CI)? Какой набор минимально обязателен для PR-гейта (unit + component, e2e)?
10. **Проверка актуальных версий** перед добавлением: `openapi-typescript`/`openapi-fetch` или `orval`, `vitest`, `@testing-library/react`, `jsdom`/`happy-dom`, `msw`, `react-hook-form`, `zod`, `@hookform/resolvers`, `clsx`, `tailwind-merge` — версии в отчёте не зафиксированы намеренно.
11. **Судьба `@vanilla-extract`**: оставляем как единственный генератор тем или переводим темы в статический CSS/CSS-переменные и удаляем плагин?

## 10. Приложение: воспроизводимость проверок

Команды, выполненные в ходе аудита (read-only; `pnpm install` не запускался):

```bash
pnpm --filter @koito/web lint        # exit 0; 54 warning, 0 error
pnpm --filter @koito/web typecheck   # exit 0; 3 предупреждения envFile is deprecated
pnpm --filter @koito/web fmt:check   # exit 0; 112 files
npx tsc -p apps/web/tsconfig.json --noEmit --noUnusedLocals --noUnusedParameters  # без ошибок
# либо: pnpm --filter @koito/web exec tsc --noEmit --noUnusedLocals --noUnusedParameters
```

Полезные проверки для повторения:

```bash
grep -rn --include='*.tsx' --include='*.ts' '\bfetch(' apps/web/app
grep -rn --include='*.tsx' --include='*.ts' 'location\.reload' apps/web/app
grep -rn --include='*.tsx' --include='*.ts' 'console\.\(log\|error\|warn\)' apps/web/app apps/web/api
grep -rn --include='*.tsx' 'useQuery\|useLoaderData' apps/web/app
grep -rn --include='*.tsx' --include='*.ts' 'as any\|as unknown\|: any\|any\[\]\|: Function' apps/web/app apps/web/api
grep -rn --include='*.tsx' -E 'linear-gradient|style=\{\{' apps/web/app | wc -l
```

Примечания к воспроизводимости:

- `oxlint` в lock-файле установлен версии `1.98.0` при диапазоне `^1.77.0` в `package.json`; при обновлении версии набор предупреждений может измениться.
- `tsc` с `--noUnusedLocals --noUnusedParameters` запускался отдельно; в `tsconfig.json` эти флаги не прописаны, поэтому обычный `typecheck` их не проверяет.
- Полный список 54 предупреждений с `file:line` и правилами получается командой `pnpm --filter @koito/web lint`; в отчёте он сгруппирован по правилам и файлам (разделы 5.2–5.3).
