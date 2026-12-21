# T70 — решение по SQLite: пул соединений, WAL и `_txlock=immediate`

Дата: 2026-12-21 · ветка `refactor/m3-be` · задача T70 (`M3`, зависит от T64).

## Исходное состояние

- Production `sqlite.New` открывал файл `koito.db` с DSN
  `?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)`,
  но не настраивал пул: `MaxOpenConns=0` (неограниченно), `MaxIdleConns` по умолчанию (2).
  Комментарии в коде/аудите о `MaxOpenConns(1)` относились к `NewInMemory` и к обходным
  приёмам в запросах.
- `NewInMemory` использует `MaxOpenConns(1)` — это нужно для именованной in-memory БД с
  `cache=shared` и изоляции тестов.
- Транзакции открывались через `BeginTx(ctx, nil)`, то есть SQLite `BEGIN` (deferred).
  При нескольких соединениях транзакция, которая сначала читает, а потом пишет
  (типичный `SubmitListen`/импорт), при конкуренции получает `SQLITE_BUSY` (5) или
  `SQLITE_BUSY_SNAPSHOT` (517), несмотря на `busy_timeout=5000`: `busy_timeout` не
  спасает от неудачного upgrade read-снапшота в write-транзакции.

## Методика замера

Нагрузочный код — `internal/db/sqlite/sqlite_load_test.go`:

- смешанный workload на файловой БД в `t.TempDir()`: чтения
  (`GetListensPaginated`, `GetTopAlbumsPaginated`, `GetTopTracksPaginated`, `SearchAlbums`,
  `GetTrack`), прямая запись `SaveListen`, пишущая транзакция и транзакция
  «прочитать трек → записать listen» (аналог `SubmitListen`);
- уникальные `listened_at` на операцию, чтобы записи не отбрасывались `INSERT OR IGNORE`;
- разовые замеры: 16 воркеров, 3 секунды, Go 1.27.5, AMD Ryzen 5 8400F, без `-race`.

| Конфигурация | Ops/s | Ошибок |
| --- | ---: | ---: |
| WAL, deferred, пул по умолчанию (исходный prod) | 5132 | 2757 (`SQLITE_BUSY`/`517`) |
| WAL, deferred, `MaxOpenConns(4)` | 4334 | 1131 |
| WAL, deferred, `MaxOpenConns(1)` | 2510 | 0 |
| WAL, `_txlock=immediate`, `MaxOpenConns(1)` | 2522 | 0 |
| WAL, `_txlock=immediate`, `MaxOpenConns(4)` | 3758 | 0 |
| WAL, `_txlock=immediate`, `MaxOpenConns(8)` | 4078 | 0 |
| WAL, `_txlock=immediate`, `MaxOpenConns(16)` | 4254 | 0 |
| WAL, `_txlock=immediate`, `MaxOpenConns(32)` | 4195 | 0 |
| WAL, `_txlock=immediate`, пул по умолчанию | 4326 | 0 |

Числа — единичный локальный прогон (машина шумная); важен порядок величин и отсутствие
ошибок.

Итоговый бенчмарк в репозитории (запуск:
`go test -run '^$' -bench BenchmarkMixedWorkload -benchmem ./internal/db/sqlite -benchtime=2s`):

```text
BenchmarkMixedWorkload/MaxOpenConns1-12     10000   469482 ns/op
BenchmarkMixedWorkload/ProductionPool8-12   10000   258508 ns/op
```

## Решение

В production `sqlite.New` (`internal/db/sqlite/sqlite.go`):

- в DSN добавлен `&_txlock=immediate` — пишущие транзакции берут write-lock на `BEGIN`
  и ждут освобождения через `busy_timeout`, а не падают на deferred read→write upgrade;
- пул ограничен: `SetMaxOpenConns(8)` и `SetMaxIdleConns(8)`;
- `journal_mode(WAL)`, `foreign_keys(ON)`, `busy_timeout(5000)` сохранены.

Почему так:

- `MaxOpenConns(1)` убирает ошибки блокировок, но сериализует и чтения, и записи:
  ~2.1–2.5k ops/s против ~3.9–4.1k ops/s у пула 8, плюс оставляет риск вечного
  ожидания при любом вложенном запросе к пулу во время открытых `rows`/транзакции.
- WAL даёт конкурентные читатели при одном писателе; `_txlock=immediate` делает
  конкуренцию писателей предсказуемой (ожидание по `busy_timeout` вместо мгновенной
  ошибки upgrade). Пул 8 покрывает полезную конкурентность (8→16 дают +4%, 32 — без
  прироста) и ограничивает ресурсы.
- `NewInMemory` не менялся: `MaxOpenConns(1)` остаётся требованием in-memory
  shared-cache БД и изоляции тестов.

## Тесты и проверки

- `TestNewUsesWALAndBoundedPool`: проверяет `PRAGMA journal_mode = wal` и лимит пула.
- `TestConcurrentReadWriteTransactions`: 16 воркеров × 30 смешанных операций (чтения,
  записи, транзакции) на production `New`; без тайминговых assertions, фиксированное
  число строк в `listens`, safety-timeout 60s.
- `BenchmarkMixedWorkload`: сравнение `MaxOpenConns(1)` и production-пула 8.
- Проверено: `make check`; `CGO_CFLAGS="-I$PWD/build/cgo" CGO_ENABLED=1 go test -race ./internal/db/sqlite ./internal/application ./engine`.

## Ограничения

- SQLite всё равно сериализует записи; при ожидании write-lock дольше `busy_timeout`
  возможна `SQLITE_BUSY` (retry-логика в T70 не добавлялась).
- Замер локальный, без HTTP/слоя приложения и без `-race`; это оценка конфигурации
  SQLite, а не нагрузочный тест всего сервера.
- Вопрос возврата к PostgreSQL или нескольких экземпляров приложения вне T70.
