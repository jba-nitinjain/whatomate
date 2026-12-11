# Pushly Mobile Staff App (React Native)

* **Author:** Pushly Team
* **Date:** 2026-12-11

## Overview

A single React Native mobile application (iOS and Android) published to the Apple App Store and Google Play Store for **Pushly** staff (internal codebase/identifiers remain `whatomate`). The app connects directly to `https://whatomate.bu-so.com` and focuses strictly on day-to-day WhatsApp Chat and CRM operations—sending text, media, and templates; managing chat assignment, transfer, and resolution; viewing and editing contact details (tags, notes, custom fields); and switching organizations. Administrative workflows (campaigns, chatbot flows, org settings, onboarding) remain in the web browser.

## Analysis

Seven independent review lenses surfaced five core architectural and product tensions that must be resolved before implementation:

1. **Single Public Store Binary vs. Multi-Instance / Push Credential Isolation & App Store Policy (Design, Implementation Readiness, Inventive Catalyst)**
   * A single App Store / Play Store binary embeds one APNs bundle ID + key and one FCM project. Self-hosted or multi-tenant Pushly backends cannot hold those private keys, and hardcoding one backend URL breaks self-hosted users. Additionally, Apple rejects internal-only apps (Guideline 3.2) and thin web wrappers (Guideline 4.2).
   * **Resolution (Intermediary + Inversion):** Pair server-URL discovery on login (manual URL, QR scan from Web Settings, or `whatomate://` deep link) with a thin, stateless **Push Relay** owned by Pushly. The backend sends only an opaque wake payload (`org_id`, `conversation_id`, `message_id`) to the relay; the mobile app wakes, authenticates against the user's target backend, and fetches message content directly. Native push, media/voice capture, and offline outbox satisfy Guideline 4.2, while public multi-tenant login + a reviewer-accessible demo/test account satisfy Guideline 3.2.

2. **Mobile OS Backgrounding vs. Real-Time Sync & Server Bursts (Design, Observability)**
   * iOS and Android aggressively suspend background WebSockets. Reconnecting on foreground by reloading the full inbox spikes database reads and risks server bursts.
   * **Resolution:** Add a cursor-based delta sync endpoint (`updated_since` / `last_message_id`) for foreground catch-up—fetching only missed messages like WhatsApp does—paired with exponential backoff + jitter on WebSocket reconnect, and suppress push notifications when the agent already has an active foreground WebSocket session.

3. **Multi-Org Context vs. Push Notification Routing (Design, Comprehension, Implementation Readiness)**
   * Binding push tokens loosely to a user risks leaking notifications across organizations or after org removal/role changes.
   * **Resolution:** Add an additive `device_tokens` table keyed by `(user_id, org_id, device_id)` with explicit upsert/revoke endpoints (`POST /api/devices/push-token`, `DELETE /api/devices/push-token`), automatic pruning on APNs/FCM `Unregistered` errors, and auto-org-switching when a user taps a notification from another org.

4. **Flaky Cellular Networks vs. WhatsApp Cost & Multi-Agent Consistency (Design, Inventive Catalyst)**
   * Retrying failed sends without idempotency causes duplicate WhatsApp messages and double Meta conversation charges. Concurrent agents resolving or transferring the same chat cause silent state overwrites.
   * **Resolution (Beforehand Cushioning + Blessing in Disguise):** Use a local outbox queue with client-generated `Idempotency-Key` / `client_msg_id` deduplicated server-side before calling Meta Graph API. Treat HTTP 409 conflicts on assign/transfer/resolve as immediate inline state reconciliation showing who claimed or resolved the chat.

5. **Dual-Client API Drift & Business Logic Duplication (Structural, Zoom-Out, Comprehension)**
   * Web deploys atomically with the Go backend; mobile binaries stay in the wild for months. Re-implementing 24-hour WhatsApp window checks, template builders, or RBAC rules in React Native creates two diverging state machines.
   * **Resolution:** Keep all domain rules server-side. Enforce additive-only `/api/*` changes, send `X-Client-Platform` and `X-App-Version` headers on all requests, and surface 24-hour window state inline in the mobile composer (locking free-form input when expired and routing directly to the Template picker).

6. **Media & Voice Codec Compatibility (Implementation Readiness, Design)**
   * Mobile OSes record different audio formats (iOS `.m4a`/AAC, Android `.3gp`/`.ogg`) than web browsers (`webm`/`opus`), and Meta Cloud API rejects unsupported codecs.
   * **Resolution:** Normalize audio/image formats client-side (e.g., AAC/MP4 for voice, max-dimension resize for images) before upload, and instrument upload/download latency and failures by `media_type` and `client_platform`.

**Ideal Final Result:** A thin, reliable native shell for Chat and Media that inherits Whatomate's existing backend rules, survives flaky cellular networks without duplicate sends, and routes any Whatomate user to their instance without per-tenant store builds.

## Goals vs. Non-Goals

* **In-Scope Goals:**
  * Single React Native codebase for iOS (App Store) and Android (Play Store).
  * Single-tenant endpoint (`https://whatomate.bu-so.com`) + existing Whatomate auth (JWT + refresh token rotation) and multi-org switching.
  * Full 1:1 WhatsApp Chat: text, camera/gallery media, document attachments, and template sends (with inline 24h window enforcement).
  * Chat lifecycle actions: assign, transfer, and resolve with conflict handling.
  * Contact Info panel: view/edit tags, notes, and custom fields.
  * Cursor-based delta sync on foregrounding + local `react-native-mmkv` queue for manual retry on failed sends.
* **Out-of-Scope Non-Goals:**
  * Admin panel, user/role management, organization settings, and WhatsApp onboarding wizards (stay in browser).
  * Bulk campaigns, chatbot flow builder, RSVP management, and Lead Ads configuration (stay in browser).
  * Re-implementing server-side RBAC, 24h window logic, or template validation on mobile.

## Alternatives Weighed

* **Responsive Vue 3 PWA + Web Push (VAPID):** Rejected by author because push notifications are mandatory for a staff chat app, and iOS PWA push requires Add-to-Home-Screen friction and has lower reliability than native APNs.
* **Capacitor Wrapper around Existing Vue App:** Noted as a lower-code alternative that reuses `frontend/src`, but author selected React Native for native chat/media/voice UX and App Store / Play Store presence.
* **Single-Tenant / Hardcoded Backend Build:** Rejected because any Whatomate user must be able to log in from the public App Store / Play Store app.

## Key Decisions & Staging for Next Steps

1. **API Contract:** Keep `/api/*` backward-compatible (additive-only) and add `X-Client-Platform` / `X-App-Version` headers (query params on WS).
2. **Sync & Retry:** Add cursor-based delta sync for foreground catch-up; surface failed sends clearly with manual one-tap retry.
3. **Media:** Resize images client-side before upload.
