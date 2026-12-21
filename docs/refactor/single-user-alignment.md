# Single-user alignment (D01)

Decision D01 in [PLAN.md](PLAN.md): the Koito backend is **explicitly
single-user**. Multi-user isolation and schema migrations for it are out of
scope. This note records how the existing `user_id` schema and queries map to
that decision.

## Model

- `models.SingleUserID` (`1`) is the fixed owner of the installation. The
  default account is created on first start with this ID; background imports
  write listens with `models.SingleUserID`.
- `users`, `api_keys`, `sessions` and `listens` keep `user_id` columns and the
  existing migrations. No schema changes were made.
- `listens` uniqueness stays `(track_id, listened_at)` (global history), not
  `(user_id, track_id, listened_at)`.
- Installation-wide reads (stats, top charts, listens feed, listen activity,
  first activity, interest, search, now-playing) intentionally do not filter by
  `user_id`.
- Now-playing uses one global cache slot derived from `models.SingleUserID`
  for both writes and reads.

## Ownership that is preserved

Even in single-user mode, credential and row-ownership guards remain in place
so a stray second user row cannot read or mutate another user's data through
these operations:

- API keys: list/create/update/delete are scoped by the authenticated
  `user.ID` (`GetApiKeysByUserID`, `UpdateApiKeyLabel`, `DeleteApiKey` return
  `ErrNotFound` for a foreign key).
- Sessions: each session resolves to its `user_id`; deleting a session removes
  only that session.
- Listen deletion: `DeleteListen` / `DeleteListenByID` require matching
  `user_id`.
- Export: `GetExportPage` filters `WHERE l.user_id = ?` and `ExportData` passes
  the authenticated user's ID.
- Koito import: imported listens are assigned to `models.SingleUserID`.

## Tests fixing this contract

- `internal/application/catalog_now_playing_test.go` — global now-playing cache
  slot.
- `internal/db/sqlite/listen_test.go` — installation-wide listen reads and
  owner-scoped listen deletion.
- `internal/db/sqlite/user_test.go` — API key and session ownership.
- `internal/db/sqlite/exports_test.go` — export filters by owner.
- `internal/application/importexport_test.go` — export only includes the
  authenticated user's listens; import writes `models.SingleUserID`.
- `engine/handlers/apikeys_test.go`, `engine/handlers/delete_test.go`,
  `engine/handlers/export_test.go` — HTTP ownership boundaries.
