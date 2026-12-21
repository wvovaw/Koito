# Логирование

Фактическая схема логирования в Koito: backend (`zerolog`) и frontend (`shared/lib/logger.ts`).

## Backend

- **Создание и вывод.** `engine.initLogger` (`engine/engine.go`) после `cfg.Load`
  создаёт логгер через `logger.New(cfg.LogLevel())` (`internal/logger/logger.go`) и
  перенаправляет вывод в `io.Writer`, переданный из `cmd/api/main.go` — это `os.Stdout`.
  Логи пишутся только в **stdout** (в Docker их забирает runtime контейнера); файлового
  sink, ротации и отправки во внешний коллектор нет. Ошибки загрузки конфигурации/
  `_FILE` до создания логгера печатаются стандартным `log`/`fmt.Fprintf(os.Stderr, ...)`.
- **Формат.** `KOITO_ENABLE_STRUCTURED_LOGGING=true` — обычный JSON `zerolog`; иначе
  (по умолчанию) — `zerolog.ConsoleWriter` с временем RFC3339 и цветным префиксом
  `> сообщение |`. `logger.New` задаёт `zerolog.TimeFieldFormat = TimeFormatUnixMs`
  (остаточное глобальное состояние, см. `docs/decisions.md`).
- **Уровень.** `KOITO_LOG_LEVEL`: `debug` (0), `info`/default (1), `warn` (2), `error` (3),
  `fatal` (4) — значения `zerolog.Level`.
- **Контекст запроса.** `engine/middleware.WithRequestID` генерирует 8-символьный base62 ID,
  кладёт его в `X-Request-ID` и контекст. `engine/middleware.Logger` создаёт
  request-scoped логгер с `request_id`, добавляет query-параметры (кроме ключей, содержащих
  `password`), инжектит логгер в контекст (`logger.Inject`), пишет access-лог
  (`/apis/*` — `info`, остальные пути — `debug`) и при панике логирует stack и отвечает
  JSON `500`. `RequestIDHook` добавляет `request_id` событиям с контекстом.
- **Кто логирует.** Composition root (`engine/engine.go`), HTTP-слой
  (`engine/middleware`, `engine/handlers`), валидация query
  (`internal/transport/http/query`), адаптеры `internal/images` и `internal/mbz`.
  Хендлеры и адаптеры берут логгер из контекста (`logger.FromContext`); фоновые задачи
  старта получают `logger.NewContext(l)`. Если в контексте логгера нет, `FromContext`
  возвращает запасной `zerolog.New(os.Stdout)`.
- **Application-слой.** `internal/application` намеренно не импортирует `internal/logger`
  (arch-тест `internal/application/arch_test.go`): сервисы возвращают ошибки, а логируют их
  transport/engine. Внутри сервисов собственной наблюдаемости нет — это зафиксированное
  ограничение (`docs/decisions.md`).

## Frontend

- **API.** `apps/web/app/shared/lib/logger.ts`: уровни `debug | info | warn | error`,
  запись `{ level, message, error? }`, sink-функции в `Set` (`addLogSink` возвращает
  функцию отписки). `write` вызывает все sinks и глотает ошибки sink, чтобы логирование не
  ломало вызывающий код.
- **Default sink.** Всегда зарегистрирован `defaultSink` и пишет в браузерную консоль
  (`console.debug/info/warn/error`) с префиксом `[koito] ` и вторым аргументом `error`:
  - `import.meta.env.MODE === "test"` — молчит (тесты проверяют sinks, консоль не шумит);
  - dev (`import.meta.env.DEV`) — все уровни;
  - production — только `warn` и `error` (`debug`/`info` подавляются).
  Удалённого/серверного sink по умолчанию нет; `addLogSink` позволяет подключить свой.
- **Использование.** В production `logger` используется в
  `shared/providers/AppProvider.tsx` (warn при ошибках сессии/API). Тесты используют
  `addLogSink`; `logger.test.ts` фиксирует уровни, ошибки sink и поведение `defaultSink`
  в test/dev/production.

## Запрет `console.*`

`apps/web/oxlint.config.ts` включает `no-console: "error"` для всего кода: прямой
`console.log/debug/info/warn/error` (и `console[...]`) — ошибка линтера. Единственное
исключение — `app/shared/lib/logger.ts`, где `no-console` отключён. Дополнительно
`no-restricted-properties` запрещает `globalThis.console`, `window.console` и
`self.console` (обход через объект). В `apps/web/app` нет других прямых обращений к
`console.*` и нет `print`; `window.print` не используется. Новый код должен использовать
`logger` из `shared/lib/logger.ts`.
