# PoC `chi-server` / `strict-server` для Go-хендлеров (T77)

| | |
| --- | --- |
| Дата | 2026-12-21 |
| Задача | T77 (M3, API), зависит от T75/T76 |
| Ветка / HEAD | `refactor/m3-api`, `9d720f9` |
| Инструмент | `./bin/oapi-codegen` v2.8.2 |
| Решение | **Не внедрять `chi-server`/`strict-server`**; оставить текущую схему: spec-first `api/openapi.yaml` + модели/embedded-spec (`internal/api/openapi/openapi.gen.go`) + DTO/httperr + kin-openapi контрактные тесты |

## 1. Что проверялось

Реальный PoC на ограниченной группе `api-keys` (4 операции: `listApiKeys`,
`createApiKey`, `updateApiKey`, `deleteApiKey`), а также пробная генерация на
полную спецификацию и на чтения `getArtist`/`getAlbum`/`getTrack`.

Временные файлы PoC создавались в `internal/api/openapipoc*` и после проверки
удалены; production-код и генерация T74 не менялись.

### Команды воспроизведения

Генерация группы `api-keys` без моделей (ссылается на типы из
`internal/api/openapi/openapi.gen.go`):

```yaml
# oapi-poc-apikeys.yaml
package: openapipoc
output: /tmp/opencode/t77/apikeys-nomodels.gen.go
generate:
  models: false
  chi-server: true
  strict-server: true
```

```sh
./bin/oapi-codegen -config oapi-poc-apikeys.yaml -include-tags api-keys api/openapi.yaml
```

Для полной спецификации — тот же конфиг без `-include-tags` (или
`-include-operation-ids getArtist,getAlbum,getTrack` для трёх чтений).

### Результаты генерации (факт)

| Вариант | Строк | Операций | Примечание |
| --- | ---: | ---: | --- |
| Полная spec, только `models` | 1 779 | 68 | без `embedded-spec` |
| Полная spec, `models` + `chi-server` + `strict-server` | 11 873 | 68 | 68 `RequestObject`, 68 `ResponseObject`, 266 методов `Visit...` |
| Полная spec, `models: false` + `chi-server` + `strict-server` | 10 105 | 68 | +10,1 тыс. строк к текущему `openapi.gen.go` |
| `api-keys`, только `models` | 49 | 4 | 5 моделей/алиасов |
| `api-keys`, `models` + `chi-server` + `strict-server` | 746 | 4 | 17 методов `Visit...` |
| `api-keys`, `models: false` + `chi-server` + `strict-server` | 704 | 4 | компилируется рядом с `openapi.gen.go` в одном пакете |
| `getArtist,getAlbum,getTrack`, `models: false` + strict | 627 | 3 | — |

Сгенерированный код компилируется и проходит `go vet` на Go 1.25
(полная и сокращённые генерации). Это подтверждает, что инструмент совместим
с проектом, но не снимает ограничения ниже.

### PoC-адаптер для `api-keys`

Во временном пакете был написан адаптер `StrictServerInterface` (~98 строк)
поверх существующих `application.AuthService`, `middleware.GetUserFromContext`,
`logger`, `dto` и `httperr`:

- `NewStrictHandlerWithOptions` с переопределёнными
  `RequestErrorHandlerFunc`/`ResponseErrorHandlerFunc`;
- `HandlerWithOptions` на `chi.Mux` с `middleware.Authenticate(...)` в
  `ChiServerOptions.Middlewares` и переопределённым `ErrorHandlerFunc`;
- конвертация `dto.ApiKey`/`dto.CreatedApiKey` → сгенерированные `ApiKey`/
  `CreatedApiKey`.

Временные тесты (~166 строк) прошли для успешных list/create/update/delete,
401/400/404/500 в JSON, malformed JSON, пустого `label` и ошибки store.
Таким образом, миграция одной группы технически возможна, но требует
дополнительного слоя адаптации и меняет поведение (см. ниже).

## 2. Совместимость с текущим кодом

### Ошибки

У сгенерированного сервера три точки обработки ошибок, и все по умолчанию
пишут `http.Error` (`text/plain`):

1. `StrictHTTPServerOptions.RequestErrorHandlerFunc` — ошибка декодирования
   тела (`runtime.BindJSONBody`/`MultipartReader`);
2. `StrictHTTPServerOptions.ResponseErrorHandlerFunc` — ошибка, возвращённая
   хендлером, или ошибка записи ответа;
3. `ChiServerOptions.ErrorHandlerFunc` — ошибка привязки path/query-параметров.

Чтобы сохранить единый JSON `{"error": ...}` и централизованный `httperr`,
нужно переопределить все три. При этом клиентские ошибки можно возвращать
либо типизированным response-объектом (`DeleteApiKey404JSONResponse`), либо
через `error` → `ResponseErrorHandlerFunc`; единого обязательного пути нет,
и `httperr.WriteError` работает только через адаптер callback'а. В PoC
успешные ответы шли через типизированные `...Response`, а ошибки — через
`httperr` и `ResponseErrorHandlerFunc`.

### Валидация запросов не генерируется

`strict-server` не валидирует входящие запросы по схеме: `BindJSONBody` только
декодирует JSON (или берёт результат `openapi3filter`, если он был запущен
отдельным middleware). В PoC:

- пустой `label` (`{}`) по-прежнему требует ручной проверки в хендлере;
- path `id` парсится как `int32`, но `minimum: 1` и прочие ограничения не
  проверяются;
- query-параметры/enum/диапазоны требуют существующей валидации T69/T73 или
  отдельного validation middleware на `kin-openapi`.

То есть strict-server не заменяет ни `decodeBody`, ни `parseIDParam`, ни
`internal/transport/http/query`, ни `httperr`.

### Аутентификация и порядок middleware

Сгенерированный `ServerInterfaceWrapper` привязывает path-параметры **до**
вызова `HandlerMiddlewares`. В PoC подтверждено:

- неаутентифицированный `DELETE /apis/web/v1/user/apikeys/abc` возвращает
  `400 {"error":"invalid id"}`, тогда как текущий роутер с
  `middleware.Authenticate` до хендлера возвращает `401`;
- неаутентифицированный `POST` с malformed JSON при подключении auth через
  `ChiServerOptions.Middlewares` возвращает `401` (auth оборачивает strict
  handler снаружи), но если использовать `StrictMiddlewareFunc`, декодирование
  тела произойдёт до auth.

Генерация не учитывает `security`/`x-koito-auth-mode`: условный `LoginGate`
и разные режимы (`LoginGate` vs `SessionOrAPIKey` vs `APIKey`) всё равно надо
подключать вручную. Теги спецификации не совпадают с auth-группами: например,
теги `artists`/`albums`/`tracks` содержат и LoginGate-чтения, и
SessionOrAPIKey-мутации, поэтому фильтр по тегам не даёт готовую группу
маршрутов с одним auth-middleware.

### Роутер, CORS, rate limit, RequestSize

`HandlerWithOptions` регистрирует каждый путь отдельным `r.Group` с полным
путём `/apis/web/v1/...` и умеет навешивать middleware только на уровне
хендлера (`ChiServerOptions.Middlewares`/`StrictMiddlewareFunc`). Текущий
`bindRoutes` навешивает групповые middleware на `/apis/web/v1` (CORS), на
`/apis/web/v1/artist|album|track` (auth-группы), rate limit на `/login` и
`RequestSize(5<<20)` на `/image/...`.

При частичной миграции:

- нужно удалить старые маршруты из `bindRoutes`, иначе chi паникует на
  дубликате;
- групповой CORS и preflight (`OPTIONS`, который проверяет
  `route_cors_test.go`) нельзя просто перенести в `HandlerMiddlewares`:
  middleware хендлера не участвует в маршрутизации `OPTIONS`, а `r.Use` на
  корне затронет static и LBZ;
- rate limit `/login` и `RequestSize` на `/image` требуют отдельного
  подключения/проверки;
- для разных auth-режимов нужен либо отдельный сгенерированный пакет на
  группу, либо диспетчеризация по `operationID` в `StrictMiddlewareFunc`.

### Multipart, изображения, экспорт, LBZ

- **Multipart** `PATCH .../image`: сгенерированный `RequestObject.Body` —
  `*multipart.Reader`; текущие хендлеры уже сами читают и валидируют
  `image_url`/`image`, MIME и лимиты. Strict-server не добавляет валидацию,
  а только меняет форму входа; при этом `MultipartReader()` вызывается до
  strict-middleware.
- **Изображения** `GET /image/...`: сгенерированы отдельные ответы
  `GetImage200ImagesvgXmlResponse` и `GetImage200ImagewebpResponse` с
  `io.Reader` (потоково, это плюс), но текущая динамическая выдача
  `Content-Type`/дефолтной SVG требует маппинга.
- **Экспорт** `GET /export`: сгенерированный `ExportData200JSONResponse`
  содержит `Body KoitoExport` и в `VisitExportDataResponse` кодирует его в
  `bytes.Buffer` целиком. Это ломает текущий потоковый экспорт постранично
  (`json.Encoder` в `http.ResponseWriter`) и требует либо материализации
  всего экспорта в памяти, либо собственной реализации
  `ExportDataResponseObject` в обход сгенерированного типа (и тогда
  типизированная гарантия ответа теряется).
- **LBZ**: сгенерированные типы тела/`listen_type` полезны, но legacy-тела
  `{"status":"ok"}`/`{"status":"internal server error"}`, отдельная CORS-группа
  и `AuthModeAPIKey` требуют ручной проверки и адаптации response-объектов.

### DTO и модели

`internal/api/openapi/openapi.gen.go` уже содержит модели spec (в полной
генерации — 208 объявлений struct/slice-типов). `strict-server` с
`models: true` дублирует DTO из `internal/transport/http/dto` и request-модели
(`ApiKey`, `CreatedApiKey`, `Error`, `GenerateApiKeyRequest`,
`UpdateApiKeyRequest`). С `models: false` дублирования нет, но хендлерам всё
равно нужна конвертация из `internal/models`/`dto` в сгенерированные типы
(в PoC — маппинг `dto.ApiKey` → `ApiKey`), а имена полей отличаются:
`Id`/`UserId`/`MusicbrainzId`/`Xs`/`Xl` против `ID`/`UserID`/`MbzID`/`XS`/`XL`.
Порядок полей в JSON тоже меняется (для контракта не важно, но диффы и
снапшоты надо проверять).

### Тесты

- Handler-тесты (`engine/handlers/*_test.go`) собирают `http.HandlerFunc` из
  конструкторов хендлеров; при переходе на strict-server меняются сигнатуры и
  обвязка тестов (wrapper, error callbacks, auth middleware).
- Существующие контрактные тесты T75/T76 уже проверяют реальные ответы
  `bindRoutes`/`httptest` через `kin-openapi` (`ValidateResponse`), включая
  статусы, тела, multipart, export, LBZ и LoginGate. Strict-server добавил бы
  compile-time проверку типов успешных response-объектов, но не проверяет
  runtime-значения и не валидирует запросы; для drift-контроля текущих
  контрактных тестов достаточно.

## 3. Оценка объёма и рисков

| Работа | Оценка |
| --- | --- |
| Одна группа `api-keys` (4 операции) с тестами и обвязкой | ~0,5–1 человеко-день: 704 строки генерации (`models:false`) + ~100 строк адаптера/маппинга + 3 error-callback + переработка тестового роутера; текущий `apikeys.go` — 136 строк |
| Полная миграция 68 операций | ориентир 4–8 человеко-дней (как в `05-openapi-plan.md`) + отдельная работа по export/multipart/CORS/LBZ/маршрутизации; генерация +~10,1 тыс. строк |
| Поддержка | при каждом изменении spec перегенерируется ~10 тыс. строк; нужно поддерживать конфиг/фильтры групп и не забыть ручные error/auth callback'и |

Риски:

1. **Поведенческие регрессии**: порядок auth/path-binding (400 вместо 401),
   формат ошибок по умолчанию `text/plain`, необходимость переопределять три
   callback'а.
2. **Потеря потоковости `/export`** при использовании сгенерированного
   response-объекта (буферизация в `bytes.Buffer`).
3. **Middleware/CORS/rate limit**: групповая регистрация в `bindRoutes` не
   переносится один-в-один; preflight `OPTIONS` и `RequestSize`/rate limit
   требуют отдельного решения и тестов.
4. **Дублирование/расхождение моделей**: `dto`, `internal/models`,
   `openapi.gen.go` и (при `models:true`) сгенерированные strict-модели.
5. **Ложное чувство валидации**: strict-server не валидирует body/query/path
   по схеме; без отдельного `openapi3filter` middleware поведение остаётся
   ручным.
6. **Стоимость без явного выигрыша**: контракт уже защищён spec + T75/T76;
   strict-server не уменьшает объём хендлеров (PoC-адаптер требует маппинга и
   ручной валидации).

## 4. Решение

**Не внедрять `chi-server`/`strict-server` в Koito.**

Оставляем:

- рукописные chi-маршруты и middleware в `engine/routes.go`;
- DTO `internal/transport/http/dto` и единый `httperr`;
- `api/openapi.yaml` как source of truth;
- `oapi-codegen v2.8.2` только для моделей/embedded-spec
  (`make api.gen.go`, `internal/api/openapi/openapi.gen.go`);
- контрактные тесты `kin-openapi` T75/T76 как защиту от drift.

Пересмотреть решение имеет смысл только при появлении нового крупного API или
требования compile-time контракта запросов/ответов вместе с обязательным
validation middleware; для текущих 68 операций цена и риски выше выигрыша.
T78 (`make api.check` для Go+TS drift) от этого решения не зависит.

## 5. Проверки

- PoC: генерация полной spec и подмножеств, `go build`/`go vet`
  сгенерированного кода, временные тесты адаптера `api-keys` — зелёные;
  временный код удалён.
- `make check` — зелёный (после удаления временных файлов и добавления этого
  документа).
