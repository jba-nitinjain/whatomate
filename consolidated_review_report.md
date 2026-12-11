# Consolidated Goldfish Review Report

**Target:** `/Users/chetanbothra/Documents/whatsapp/whatomate/docs/designs/pushly-mobile-app.md` (`Lines 1-99`)
**Date:** 2026-12-12
**Lenses Applied:** `design_critic`, `codebase_details`, `zoom_out`, `comprehension`, `implementation_readiness`, `structural`

## Prioritized Findings (Blockers -> Major -> Nits)

**Blockers:** None.

### 1. Missing `internal/handlers/transfers.go` in Detailed Implementation - Severity: Major
* **Reviewer Lens:** `structural`, `implementation_readiness`
* **Affected Scope:** `Lines 51, 66-79`
* **Discrepancy Description:** The Technical Plan (Line 51) specifies that both `contacts.go` (assign/resolve) and `transfers.go` (transfer) endpoints accept optional `expected_updated_at` and return `409 Conflict` on concurrent collisions. However, `Detailed Implementation -> Backend` (Lines 66-79) omits `internal/handlers/transfers.go` from the modified files list.
* **Rationale & Recommendation**: Add `internal/handlers/transfers.go` to the Backend implementation inventory with its `expected_updated_at` / `409 Conflict` scope so backend work and test coverage are not missed.

### 2. Unspecified Initial Cursor Seeding for `GET /api/messages/sync` - Severity: Major
* **Reviewer Lens:** `design_critic`, `implementation_readiness`
* **Affected Scope:** `Line 48`
* **Discrepancy Description:** Cold-start hydration uses `GET /api/contacts` + `GET /api/contacts/{id}/messages`, and subsequent foregrounding/reconnects call `GET /api/messages/sync?updated_since=<rfc3339>&last_message_id=<id>&limit=100`. The spec does not define how the mobile client obtains the initial `updated_since` timestamp after cold-start hydration.
* **Rationale & Recommendation**: Using client wall-clock time (`Date.now()`) risks missing messages if the device clock is ahead of the server. Specify that the initial `updated_since` is seeded from server-returned timestamps (e.g., max `updated_at` from the cold-start payload or a `server_time` field) rather than device clock.

### 3. Unencrypted Local Outbox (`react-native-mmkv`) & WS Token Logging Risk - Severity: Major
* **Reviewer Lens:** `design_critic`, `zoom_out`
* **Affected Scope:** `Lines 44, 50, 75, 88`
* **Discrepancy Description:**
  1. `react-native-mmkv` is used to persist failed sends (message body, contact ID, media metadata) without specifying encryption.
  2. `hub.go` logs `platform` and `v` query params on WS handshake while WS auth also uses query-param JWTs.
* **Rationale & Recommendation:**
  1. Configure MMKV with an `encryptionKey` stored in `expo-secure-store` so customer PII/messages are encrypted at rest.
  2. Explicitly note that `hub.go` must log only `platform` and `v` (never the raw query string or `token` parameter) to prevent JWT leakage in logs.

### 4. Terminal 4xx Handling in Manual Retry Outbox - Severity: Nit
* **Reviewer Lens:** `design_critic`
* **Affected Scope:** `Lines 50, 57`
* **Discrepancy Description:** The outbox spec covers saving `media_id` to skip re-uploading on retry, but does not distinguish retryable network/5xx errors from terminal 4xx errors (e.g., 24-hour window expired while offline).
* **Rationale & Recommendation:** Surface terminal 4xx errors (such as expired 24h window) in the outbox UI with a direct prompt to switch to a Template send rather than offering a blind retry.

### 5. Missing Mobile Typecheck in Verification Section - Severity: Nit
* **Reviewer Lens:** `implementation_readiness`
* **Affected Scope:** `Lines 96-99`
* **Discrepancy Description:** `Verification` lists `go test ./...` for backend and Jest unit tests for mobile, but omits TypeScript typechecking (`tsc --noEmit`).
* **Rationale & Recommendation:** Add `tsc --noEmit` (or `npm run typecheck`) to the Mobile verification checklist.
