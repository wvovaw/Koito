# Реестр принятых решений рефакторинга

Решения, принятые ведущим при приёмке задач. Источник задач и критериев приёмки —
[TASKS.md](TASKS.md).

## M0. Guardrails и страховка

### T01 — тесты sqlite: пользователи, сессии, API-ключи

- Каждый тест/подтест создаёт собственную in-memory БД `sqlite.NewInMemory()` и закрывает её
  через `t.Cleanup`; общие глобальные фикстуры и `t.Parallel()` не используются из-за
  глобального состояния goose в `NewInMemory`.
- Unexported-валидаторы `validateUsername`/`validateAndNormalizePassword` тестируются из
  `package sqlite`; проверки времени устойчивые (окна), без сравнения с `time.Now()` на точное
  равенство.
- Регрессия IDOR для чужого API-ключа в T01 не добавляется — она относится к T14.
- Наблюдение по production-коду (не исправлялось в T01, задача только тестовая):
  `bcrypt.GenerateFromPassword` отклоняет пароли длиннее 72 байт, хотя
  `validateAndNormalizePassword` допускает до 128 рун. Зафиксировано для последующей обработки.

### T02 — тесты API-ключей (handlers)

- Тесты идут через `httptest` + chi-роутер + изолированную in-memory SQLite; ошибки store
  моделируются обёрткой над `db.UserStore` с переопределением нужных методов.
- Проверяется изоляция чтения ключей текущего пользователя, но регрессия IDOR на удаление
  чужого ключа не добавляется — она относится к T14.
- В тестах ошибок проверяются код и текст сообщения через `Contains`, без привязки к
  `Content-Type`/формату `WriteError`, чтобы не конфликтовать с T10.

### T03 — тесты authentication middleware

- Тесты используют fake `db.UserStore` со счётчиками вызовов; `cfg.Load` инициализируется
  один раз в `TestMain` пакета `engine/middleware`, глобальный `LoginGate` меняется только
  последовательно и восстанавливается через `t.Cleanup`.
- Покрытие пакета `engine/middleware` — 63,2%, функции `authenticate.go` покрыты полностью.
- Зафиксировано текущее поведение (кандидаты на пересмотр в T15/T65): пустой API-токен
  передаётся в `GetUserByApiKey`, ошибка `RefreshSession` логируется и не отклоняет запрос.

### T04 — тесты auth handlers, reset password и маршрутов

- `route_auth_test.go` размещён как `engine/route_auth_test.go` (внутренний `package engine`),
  чтобы тестировать реальную таблицу маршрутов и middleware через unexported `bindRoutes` без
  изменений production-кода; используется существующий `TestMain` пакета `engine_test`.
- `ResetPassword` покрыт отдельным `engine/handlers/reset_password_test.go` с изолированным
  temp `KOITO_CONFIG_DIR` через `TestMain` пакета `handlers_test`.
- Тесты не закрепляют `Secure=false` cookie (изменится в T15) и текущий 500 для невалидных
  username/пароля в `UpdateUser` (маппинг меняется в T19); статусы login/logout/me/update,
  rate limit `/login`, health 503/200 и LoginGate off/on зафиксированы.

### T05 — тесты экспорта и round-trip импорта

- Пагинация/ошибки `ExportData` проверяются через fake `db.ExportStore`; round-trip
  `ExportData → ImportKoitoFile` использует файловую SQLite во временном `KOITO_CONFIG_DIR`,
  так как `GetExportPage` с вложенными запросами дедлочится на `NewInMemory()` с
  `MaxOpenConns(1)` (зафиксировано для T20).
- `ExportHandler` тестируется с fake store и writer'ом, откладывающим неявный 200; заголовки
  на 401/500 и формат `WriteError` не закрепляются (меняются в T19/T10).
- Наблюдение по production-коду: ошибки `out.Write` при записи `",\n"` и `raw` в
  `internal/export/export.go` сейчас игнорируются; тесты на эти ветки не добавлены.
