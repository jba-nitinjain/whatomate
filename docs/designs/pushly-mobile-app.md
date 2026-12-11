# Pushly Mobile Staff App (React Native)

* **Author:** Pushly Team
* **Date:** 2026-12-11
* **Status:** Draft

## The Problem

Pushly staff currently handle WhatsApp customer conversations through the web application. On mobile browsers, this breaks down in two ways:
1. **Unreliable Media Uploads:** Capturing camera photos/documents and replying on flaky cellular networks in a mobile browser leads to dropped uploads and failed sends.
2. **Foreground Sync Bursts:** Reloading the full inbox when a mobile browser tab wakes from background spikes backend read load.

## Overview

Build a single React Native mobile application (iOS and Android) published to the Apple App Store and Google Play Store for **Pushly** staff (internal codebase and identifiers remain `whatomate`). The app connects directly to `https://whatomate.bu-so.com` and delivers 1:1 WhatsApp Chat and Contact CRM operations, while keeping administrative workflows in the web browser.

## Goals

* **Single Cross-Platform Codebase:** Ship one React Native app for iOS (App Store) and Android (Play Store).
* **Single-Tenant Endpoint:** Hardcoded to `https://whatomate.bu-so.com` with standard Pushly login, multi-org switching, and reviewer test credentials in Play Console / App Store Connect.
* **Core Chat & Media:** Support 1:1 WhatsApp messaging—text, camera/gallery media, document attachments, and template sends (enforcing the 24-hour WhatsApp window inline).
* **Chat Lifecycle & CRM:** Support chat assignment, transfer, and resolution (with 409 conflict reconciliation), plus viewing and editing Contact Info (tags, notes, custom fields).
* **Burst-Free Sync & Manual Retry:** Use cursor-based delta sync (`updated_since` / `last_message_id`) on app foregrounding, and clearly surface failed sends with a manual one-tap retry button.

## Non-Goals

* **Web-Only Admin Features:** Admin panel, user/role management, organization settings, WhatsApp onboarding, bulk campaigns, chatbot flow builder, RSVP management, and Lead Ads configuration stay in the web browser.
* **Client-Side Domain Logic:** Re-implementing RBAC rules, 24-hour window calculations, or template variable builders on mobile; all domain rules remain server-side.
* **Push Notifications (Phase 2):** Native APNs/FCM push notifications are deferred to Phase 2.

## Technical Plan

### Architecture Overview

```mermaid
flowchart LR
    Mobile["Pushly Mobile App (React Native)"] -->|"HTTPS + WS (JWT)"| Backend["https://whatomate.bu-so.com (Go)"]
```

### 1. Auth & Multi-Org

* **Single Endpoint:** Hardcoded to `https://whatomate.bu-so.com`.
* **Store Reviewer Flow:** Provide demo reviewer credentials in Play Console / App Store Connect review notes so reviewers can log in and test chat.
* **Authentication & Multi-Org:** Uses existing Pushly JWT + refresh token rotation stored in `expo-secure-store`, with a single-flight refresh mutex in `client.ts` so concurrent `401`s/WS reconnects share one `/api/auth/refresh` call (and `client.ts` checks JWT `exp` with a 30s buffer before WS connect). All REST requests include `X-Whatomate-Client`, `X-Client-Platform` (`ios`/`android`), and `X-App-Version` headers; WebSocket connections use the existing WS query-param/cookie auth + `?platform=ios|android&v=...` query params. Switching orgs purges local org-scoped cache.

### 2. Burst-Free Real-Time Sync & Manual Retry

* **Cursor-Based Delta Sync:** Cold-start hydration uses `GET /api/contacts` + `GET /api/contacts/{id}/messages` (same as web), seeding the initial `updated_since` cursor from the max server-returned `updated_at` (never device clock). On foregrounding or WS reconnect, mobile calls `GET /api/messages/sync?updated_since=<rfc3339>&last_message_id=<id>&limit=100` (gated by `requireAuth(r, "chat", "read")` + assignment scoping; returns `400 Bad Request` on missing/invalid `updated_since`, clamps `limit` to max 100) → `200 OK` `{"messages": [...], "has_more": false, "next_cursor": {"updated_at": "...", "id": 123}}` using `(updated_at, id) > (?, ?)` keyset pagination (`last_message_id` defaults to `0`, cursor held in session memory, capped at 5 pages per wake before falling back to cold-start hydration). Newly assigned/unassigned contacts follow web behavior: `GET /api/contacts` (existing `page`/`limit` + optional `updated_since`) reflects current access, opening a newly assigned chat fetches recent history via `GET /api/contacts/{id}/messages`, and `403`/`404` responses evict the chat from the local inbox (accepted v1 evict-on-tap behavior).
* **WebSocket Backoff:** Mobile WS client uses exponential backoff with jitter on reconnect to prevent reconnect spikes.
* **Manual Retry:** Failed sends are queued locally in `react-native-mmkv` (encrypted with an `encryptionKey` stored in `expo-secure-store`) keyed by `(user_id, org_id)` (purged on logout). Media is copied to `FileSystem.documentDirectory` before queuing (cleaned up after send/discard) and `media_id` is saved once upload succeeds so retry skips re-uploading. Retryable failures show a one-tap manual retry button; terminal 4xx errors (e.g., expired 24-hour window) prompt to switch to a Template send (no server-side `Idempotency-Key` table in v1).
* **Conflict Reconciliation:** Assign/resolve (`contacts.go`) and transfer (`transfers.go`) endpoints accept optional `expected_updated_at` (backward-compatible with web; `400 Bad Request` if malformed) and return `409 Conflict` only when `assigned_to` or `status` actually changed (ignoring unrelated `UpdatedAt` bumps), returning `{"error": "conflict", "assigned_to": <*uint>, "status": <string>, "updated_at": <rfc3339>}` so mobile auto-reconciles local state and shows a non-blocking toast.

### 3. Media, Template Sends & 24-Hour Window

* **Client-Side Normalization & Upload:** Mobile resizes images (max 1600px, JPEG/WebP < 5MB), validates document size/MIME against Meta limits, and uploads via the existing media upload endpoint (`POST /api/media/upload`) before sending the message, matching web behavior.
* **Template Sends:** Mobile submits raw `body_params`, `header_params`, `button_params`, `button_payloads`, and `header_media_id` to the existing `SendOutgoingMessage` endpoint; the backend invokes `BuildTemplateComponentsWithHeaderText`.
* **Server-Driven Rules:** The mobile composer reads the server-provided `window_expires_at` / `is_window_open` state on the conversation/contact payload, locking free-form input when expired and routing staff directly to the Template picker.

## Alternatives Considered

* **Multi-Tenant Server Discovery:**
  * *Deferred:* The app targets a single instance (`https://whatomate.bu-so.com`). Multi-tenant URL discovery can be added later if needed; demo reviewer credentials will be provided in Play Console / App Store Connect review notes.

## Detailed Implementation

### Backend (Go — `whatomate`)

1. **`internal/database/postgres.go`** (Modified)
   * *Rationale:* Add composite index on `(organization_id, updated_at, id)` on messages for fast `GET /api/messages/sync` keyset pagination.
2. **`internal/handlers/messages.go`** (Modified)
   * *Rationale:* Add cursor-based delta sync endpoint `GET /api/messages/sync` (`updated_since`, `last_message_id`) gated by `requireAuth(r, "chat", "read")` + assignment scoping.
3. **`internal/handlers/contacts.go` & `internal/handlers/transfers.go`** (Modified)
   * *Rationale:* Support `updated_since` delta filtering on `GET /api/contacts` and return `409 Conflict` with current assignee/status on concurrent assign/transfer/resolve collisions.
4. **`internal/websocket/hub.go`** (Modified)
   * *Rationale:* Track active foreground connections per `(user_id, org_id)` and log only `platform` and `v` query params on WS handshake (never raw query string or `token`).
5. **`internal/mcp/catalog.go`** (Modified)
   * *Rationale:* Add `/api/messages/sync` to `ExcludedRoutes` (mobile-only endpoint, not an MCP AI tool) so `TestCatalogParity` passes.
6. **`cmd/whatomate/main.go`** (Modified)
   * *Rationale:* Wire `GET /api/messages/sync` into the fasthttp router.

### Mobile App (`mobile/` — React Native, iOS & Android)

7. **`mobile/package.json` & `mobile/app.json`** (New)
   * *Rationale:* Initialize React Native (Expo prebuild / bare workflow) project with `Pushly` display name, bundle IDs, `expo-secure-store`, and `react-native-mmkv` for local failed-message queue.
8. **`mobile/src/api/client.ts`** (New)
   * *Rationale:* Shared HTTP + WebSocket client targeting `https://whatomate.bu-so.com`, `X-Whatomate-Client` / `X-Client-Platform` / `X-App-Version` headers, existing WS auth + query params (`?platform=...&v=...`), single-flight JWT refresh mutex, and exponential backoff + jitter on WS reconnect.
9. **`mobile/src/services/outbox.ts`** (New)
   * *Rationale:* Local `react-native-mmkv` queue keyed by `(user_id, org_id)` tracking failed sends (including local file URI + metadata) so the UI clearly shows failed state with a one-tap manual retry button and `409 Conflict` state reconciliation.
10. **`mobile/src/screens/LoginScreen.tsx`** (New)
    * *Rationale:* Standard Pushly login against `https://whatomate.bu-so.com`.
11. **`mobile/src/screens/InboxScreen.tsx` & `ChatScreen.tsx`** (New)
    * *Rationale:* Delta-synced conversation list, org switcher, 1:1 chat thread, inline 24-hour window indicator, Template picker, camera/gallery/document uploader, failed-message manual retry, and assign/transfer/resolve actions.
12. **`mobile/src/screens/ContactInfoScreen.tsx`** (New)
    * *Rationale:* View and edit contact tags, notes, and custom fields (reverts optimistic edits and shows error toast on `403 Forbidden`, matching web).

## Verification

* **Backend:** `go test ./...` (covering `GET /api/messages/sync` assignment scoping, `409 Conflict` optimistic locking, `TestCatalogParity` in `./internal/mcp`, and `./internal/websocket`).
* **Mobile:** `tsc --noEmit` and Jest unit tests for `outbox.ts` and single-flight JWT refresh in `client.ts`.
