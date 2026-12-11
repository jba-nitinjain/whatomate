# Pushly Mobile Staff App (React Native)

* **Author:** Pushly Team
* **Date:** 2026-12-11
* **Status:** Draft

## The Problem

Pushly staff currently handle WhatsApp customer conversations through the web application. On mobile browsers, this breaks down in three ways:
1. **Unreliable Push Notifications:** iOS Safari requires Add-to-Home-Screen PWA installation for Web Push, causing missed customer messages and delayed responses when staff are away from their desks.
2. **Poor Mobile Media & Voice Ergonomics:** Recording voice notes, capturing camera photos/documents, and replying on flaky cellular networks in a mobile browser leads to dropped uploads and duplicate sends.
3. **Foreground Sync Bursts:** Reloading the full inbox when a mobile browser tab wakes from background spikes backend read load.

## Overview

Build a single React Native mobile application (iOS and Android) published to the Apple App Store and Google Play Store for **Pushly** staff (internal codebase and identifiers remain `whatomate`). The app connects to any Pushly backend via server-URL discovery on login and delivers native APNs/FCM push notifications, 1:1 WhatsApp Chat, and Contact CRM operations, while keeping administrative workflows in the web browser.

## Goals

* **Single Cross-Platform Codebase:** Ship one React Native app for iOS (App Store) and Android (Play Store).
* **Public Multi-Tenant Distribution:** Allow any Pushly user to log in by entering/scanning their instance URL, with multi-org switching and a reviewer-accessible test flow to satisfy Apple App Store Guidelines 3.2 and 4.2.
* **Core Chat & Media:** Support 1:1 WhatsApp messaging—text, camera/gallery media, voice notes (normalized to AAC/MP4), document attachments, and template sends (enforcing the 24-hour WhatsApp window inline).
* **Chat Lifecycle & CRM:** Support chat assignment, transfer, and resolution (with 409 conflict reconciliation), plus viewing and editing Contact Info (tags, notes, custom fields).
* **Native Push Notifications:** Deliver APNs (iOS) and FCM (Android) notifications via a central stateless Push Relay and org-scoped `device_tokens` on the backend.
* **Burst-Free Sync & Idempotency:** Use cursor-based delta sync (`updated_since` / `last_message_id`) on app foregrounding and client-generated `Idempotency-Key` headers on sends to prevent server bursts and duplicate Meta charges.

## Non-Goals

* **Web-Only Admin Features:** Admin panel, user/role management, organization settings, WhatsApp onboarding, bulk campaigns, chatbot flow builder, RSVP management, and Lead Ads configuration stay in the web browser.
* **Client-Side Domain Logic:** Re-implementing RBAC rules, 24-hour window calculations, or template variable builders on mobile; all domain rules remain server-side.

## Technical Plan

### Architecture Overview

```mermaid
flowchart LR
    Mobile["Pushly Mobile App (React Native)"] -->|"HTTPS + WS (JWT, Idempotency-Key)"| Backend["Target Pushly Backend (Go)"]
    Backend -->|"Opaque wake payload (org_id, contact_id, msg_id)"| Relay["Stateless Push Relay"]
    Relay -->|"APNs (.p8)"| APNs["Apple Push"]
    Relay -->|"FCM"| FCM["Google Push"]
    APNs -->|"Wake + Notification"| Mobile
    FCM -->|"Wake + Notification"| Mobile
```

### 1. Server Discovery, Auth & Capability Handshake
* **Instance Discovery:** Before login, staff enter their Pushly server URL, scan a QR code from Web Settings, or open a `whatomate://` deep link. The app calls `GET /api/mobile/capabilities` to verify server reachability, minimum supported app version, and Push Relay support.
* **Authentication & Multi-Org:** Uses existing Pushly JWT + refresh token rotation. All mobile requests include `X-Client-Platform` (`ios`/`android`) and `X-App-Version` headers. Switching orgs purges local org-scoped cache and re-binds active push context.

### 2. Push Notification Pipeline (APNs & FCM)
* **Device Token Registry:** Add an additive `device_tokens` table keyed by `(user_id, org_id, device_id)` with `platform`, `token`, `app_version`, and `last_seen_at`.
* **Lifecycle Endpoints:** `POST /api/devices/push-token` (idempotent upsert on login/org-switch) and `DELETE /api/devices/push-token` (on logout or org removal). Invalid tokens (`Unregistered` / `BadDeviceToken`) returned by APNs/FCM are pruned automatically.
* **Stateless Push Relay:** Because a single public store binary embeds one APNs `.p8` key and one FCM project, self-hosted/multi-tenant backends post only an opaque wake payload (`org_id`, `contact_id`, `message_id`, `type`) to the central Push Relay. The mobile app wakes, authenticates against its target backend, and fetches message content directly.
* **Noise & Burst Control:** Pushes are scoped to the assigned agent (or explicit queue subscribers) and suppressed when the agent has an active foreground WebSocket session. Tapping a notification from another org auto-switches org context.

### 3. Burst-Free Real-Time Sync & Idempotency
* **Cursor-Based Delta Sync:** On app foregrounding or WS reconnect, mobile calls `GET /api/messages/sync?updated_since=<ts>&last_message_id=<id>` (and delta contact list) instead of reloading the full inbox.
* **WebSocket Backoff:** Mobile WS client uses exponential backoff with jitter on reconnect to prevent thundering-herd spikes.
* **Outbox & Idempotency:** Outbound messages, voice notes, and template sends are queued locally with a client-generated `Idempotency-Key` (`client_msg_id`), deduplicated in Redis/DB before calling Meta Graph API.
* **Conflict Reconciliation:** HTTP `409 Conflict` on assign/transfer/resolve triggers immediate inline state refresh showing which agent claimed or resolved the chat.

### 4. Media, Voice & 24-Hour Window
* **Client-Side Normalization:** Mobile records voice notes in AAC/MP4 (`.m4a`) and resizes camera/gallery images before upload to stay within Meta Cloud API limits and reduce cellular bandwidth.
* **Server-Driven Rules:** The mobile composer reads the server-provided 24-hour window state inline, locking free-form text/media/voice when expired and routing staff directly to the Template picker.

## Alternatives Considered

* **Single-Tenant / Hardcoded Backend Binary:**
  * *Deferred / Rejected for public v1 by author:* Hardcoding a single backend URL limits the app to one instance and risks Apple App Store Guideline 3.2 rejection for internal-only tools. Public multi-tenant server discovery is used for v1, while dedicated single-tenant builds can be planned later if needed.

## Detailed Implementation

### Backend (Go — `whatomate`)

1. **`internal/models/device_token.go`** (New)
   * *Rationale:* Define `DeviceToken` GORM model keyed by `(user_id, org_id, device_id)` with `platform` (`ios`/`android`), `token`, `app_version`, and `last_seen_at` for multi-org push scoping.
2. **`internal/database/database.go`** (Modified)
   * *Rationale:* Register `DeviceToken` in `AutoMigrate` and add unique index on `(user_id, org_id, device_id)` plus lookup index on `(org_id, user_id)`.
3. **`internal/handlers/mobile_capabilities.go`** (New)
   * *Rationale:* Implement `GET /api/mobile/capabilities` returning server version, minimum supported mobile app version, and Push Relay availability for pre-login server discovery.
4. **`internal/handlers/device_tokens.go`** (New) & **`internal/handlers/device_tokens_test.go`** (New)
   * *Rationale:* Implement `POST /api/devices/push-token` (idempotent upsert) and `DELETE /api/devices/push-token` (logout/org-removal cleanup), gated by authenticated user + org membership.
5. **`internal/push/relay_client.go`** (New) & **`internal/push/relay_client_test.go`** (New)
   * *Rationale:* Implement stateless Push Relay HTTP client sending opaque wake payloads (`org_id`, `contact_id`, `message_id`, `type`), suppressing pushes when the agent has an active foreground WebSocket session, and pruning `Unregistered`/`BadDeviceToken` tokens.
6. **`internal/handlers/messages.go`** (Modified)
   * *Rationale:* Add cursor-based delta sync endpoint `GET /api/messages/sync` (`updated_since`, `last_message_id`) for burst-free foreground catch-up, and enforce `Idempotency-Key` deduplication (Redis/DB) on outbound text/media/template sends.
7. **`internal/handlers/contacts.go`** (Modified)
   * *Rationale:* Support `updated_since` delta filtering on `GET /api/contacts` and return `409 Conflict` with current assignee/status on concurrent assign/transfer/resolve collisions.
8. **`internal/websocket/hub.go`** (Modified)
   * *Rationale:* Track active foreground connections per `(user_id, org_id)` and log `X-Client-Platform` / `X-App-Version` headers on WS handshake for SRE observability and push suppression.
9. **`internal/mcp/catalog_excluded.go`** (or `internal/mcp/catalog_*.go`) (Modified)
   * *Rationale:* Register new `/api/mobile/capabilities`, `/api/devices/push-token`, and `/api/messages/sync` routes in the MCP catalog or `ExcludedRoutes` so `TestCatalogParity` passes.
10. **`cmd/whatomate/main.go`** (Modified)
    * *Rationale:* Wire new mobile capabilities, device token, and delta sync routes into the fasthttp router.

### Mobile App (`mobile/` — React Native, iOS & Android)

11. **`mobile/package.json` & `mobile/app.json`** (New)
    * *Rationale:* Initialize React Native project (iOS + Android) with `Pushly` display name, bundle IDs, APNs/FCM entitlements, camera/microphone/photo-library permissions, and `whatomate://` deep-link scheme.
12. **`mobile/src/api/client.ts`** (New)
    * *Rationale:* Shared HTTP + WebSocket client with dynamic server base URL, `X-Client-Platform` / `X-App-Version` headers, JWT refresh token rotation, and exponential backoff + jitter on WS reconnect.
13. **`mobile/src/services/outbox.ts`** (New)
    * *Rationale:* Persistent local outbox queue (MMKV/SQLite) attaching `Idempotency-Key` to outbound messages/voice notes/templates, with one-tap retry on failure and `409 Conflict` state reconciliation.
14. **`mobile/src/services/push.ts`** (New)
    * *Rationale:* APNs/FCM registration, `POST /api/devices/push-token` sync on login/org-switch, `DELETE` on logout, and notification-tap handler that auto-switches org context and opens the target chat.
15. **`mobile/src/screens/ServerDiscoveryScreen.tsx` & `LoginScreen.tsx`** (New)
    * *Rationale:* Pre-login server URL entry, QR code scanner, `/api/mobile/capabilities` version check, standard Pushly login, and App Store reviewer demo/test flow.
16. **`mobile/src/screens/InboxScreen.tsx` & `ChatScreen.tsx`** (New)
    * *Rationale:* Delta-synced conversation list, org switcher, 1:1 chat thread, inline 24-hour window indicator, Template picker, AAC/MP4 voice recorder, camera/gallery/document uploader, and assign/transfer/resolve actions.
17. **`mobile/src/screens/ContactInfoScreen.tsx`** (New)
    * *Rationale:* View and edit contact tags, notes, and custom fields.
