# Phase 1 Manual CRM Pipelines & Campaign Reply Tracking

* **Author:** chetan
* **Date:** 2026-12-07
* **Status:** Finalized

## The Problem

Operators send 10k+ bulk WhatsApp campaigns in `whatomate`, and inbound customer replies land in the shared Chat inbox. Without a pipeline tracker:
- Staff have no structured view of which campaign leads or organic chats are at which deal stage (`New`, `Qualified`, `Proposal`, `Won`, `Lost`).
- Staff cannot filter conversations by whether a customer is waiting for a staff reply (`pending_staff_reply`) or staff is waiting on the customer (`pending_customer_reply`).
- Modifying core `whatomate` handlers, models, or views creates merge conflicts when rebasing against `upstream/main` (`shridarpatil/whatomate`).

## Overview

Phase 1 adds a manual-only CRM pipeline and reply-state tracker isolated in `internal/ext_crm/` and `frontend/src/views/extensions/crm/` (plus `frontend/src/components/extensions/crm/`), wired through 5 single-line core touchpoints. Inbound customer replies and manual staff replies asynchronously update `reply_state` via a bounded worker pool, campaign attribution uses `ext_campaign_crm_configs` with a 30-day `bulk_message_recipients` lookup, and the Kanban board paginates at 50 deals per stage.

## Goals

* **Manual Pipeline & Stage Tracking:** Provide a Kanban board (`/pipelines`) with drag-and-drop stage movement, 50-deal per-stage pagination, and SQL-aggregated analytics (`total_value`, `count_by_stage`, `won_rate`).
* **Reply-State Machine:** Automatically flip `reply_state` between `pending_staff_reply` (on customer inbound) and `pending_customer_reply` (on manual staff Chat reply) without changing deal stage.
* **Chat Sidebar Integration:** Surface `DealSidebarWidget.vue` in the Chat Contact Sidebar to view/change deal stage, edit value, or add untracked organic chats to CRM.
* **Campaign & Organic Rules:** Allow configuring `auto_create_deal` per campaign (`ext_campaign_crm_configs`) and org-wide organic tracking (`ext_crm_settings`) from a Rules drawer inside `PipelinesView.vue`.
* **Rebase-Safe Isolation:** Confine all new code to `internal/ext_crm/` and `frontend/src/*/extensions/crm/` with only 5 single-line core touchpoints.

## Non-Goals

* **AI Automation (Phase 2):** No AI auto-replies, AI deal extraction, or automated stage movement.
* **Core Business Logic Edits:** No modifications to `internal/handlers/`, `internal/models/`, or `frontend/src/views/` business logic.
* **Unbounded Goroutines / Full-Board Loads:** No loading all 500–1,000+ deals at once on `/pipelines/:id/board` and no unbounded goroutine spawning on 10k reply bursts.

## Technical Plan

### 1. Rebase-Safe Extension Isolation
All new backend code lives in `internal/ext_crm/` and all new frontend code lives in `frontend/src/views/extensions/crm/` and `frontend/src/components/extensions/crm/`, wired via 5 single-line core touchpoints:
1. `cmd/whatomate/main.go`: `ext_crm.AutoMigrate(db)` and `ext_crm.Register(app, api)`.
2. Inbound webhook (`internal/handlers/chatbot_processor.go`) & manual staff Chat send (`internal/handlers/contacts.go`): 1-line non-blocking `ext_crm.OnInboundMessage(...)` / `ext_crm.OnOutboundMessage(...)`.
3. Permission seeding (`internal/database/role_permission_sync.go`): register `crm.pipelines:read|write|delete`.
4. `internal/mcp/excluded.go` (or `catalog_crm.go`): register `/api/ext/crm/*` for `TestCatalogParity`.
5. Frontend: `...crmRoutes` in `frontend/src/router/index.ts` and `<DealSidebarWidget :contact-id="contact.id" />` in the Chat Contact Sidebar.

### 2. Data Model (`internal/ext_crm/models.go`)
- `ext_pipelines` (`id`, `org_id`, `name`, `currency`, `is_default`, timestamps)
- `ext_pipeline_stages` (`id`, `pipeline_id`, `name`, `color`, `position`, `is_won`, `is_lost`)
- `ext_deals` (`id`, `org_id`, `pipeline_id`, `stage_id`, `contact_id`, `campaign_id`, `assigned_to`, `title`, `value`, `status`, `reply_state`, `source`, `position`, `last_message_at`, timestamps) with partial unique index `idx_ext_deals_one_open_per_contact` on `(org_id, pipeline_id, contact_id) WHERE status = 'open'`.
- `ext_crm_settings` (`org_id` PK, `organic_tracking_enabled`, timestamps)
- `ext_campaign_crm_configs` (`campaign_id` PK, `org_id`, `auto_create_deal`, `pipeline_id`, `stage_id`, timestamps)
- No DB-level foreign keys to `contacts`, `organizations`, or `bulk_message_campaigns` (matching `Lead`).

### 3. Event Hooks & Bounded Worker Pool
```mermaid
flowchart LR
    A["10k Campaign Sent"] --> B["Customer Replies (Webhook)"]
    B --> C["Existing Chat Persists Message"]
    C --> D["ext_crm.OnInboundMessage (enqueue)"]
    D --> W["Bounded Worker Pool (cap 1000, 4 workers)"]
    W -->|"Open Deal exists"| E["Update last_message_at + reply_state = pending_staff_reply"]
    W -->|"No Open Deal + Campaign/Organic ON"| F["Create Deal in Stage 1 (pending_staff_reply)"]
    G["Staff Replies in Chat"] --> H["ext_crm.OnOutboundMessage (enqueue)"]
    H --> W2["Bounded Worker Pool"]
    W2 --> I["Flip reply_state = pending_customer_reply"]
```
- `OnInboundMessage` queries `bulk_message_recipients` for the latest `sent`/`delivered`/`read` row for `contact_id` within 30 days (`ORDER BY sent_at DESC LIMIT 1`).
- Deal creation uses `ON CONFLICT DO NOTHING` on `idx_ext_deals_one_open_per_contact` and falls back to updating `reply_state` and `last_message_at`.
- `OnOutboundMessage` fires only on manual staff Chat replies (never bot/flow/campaign sends).

### 4. REST API (`/api/ext/crm/*`) & Frontend
- `GET/POST /api/ext/crm/pipelines`, `GET /api/ext/crm/pipelines/:id/board` (max 50 deals/stage + SQL `GROUP BY stage_id` analytics), `GET /api/ext/crm/pipelines/:id/stages/:stageId/deals` (paginated), `POST /api/ext/crm/deals`, `PATCH /api/ext/crm/deals/:id/move` (auto-syncs `Deal.Status` from `PipelineStage.IsWon`/`IsLost`), `PATCH /api/ext/crm/deals/:id`, `GET /api/ext/crm/contacts/:contactId/deals`, `GET/PUT /api/ext/crm/settings`, `GET/PUT /api/ext/crm/campaign-configs`.
- `PipelinesView.vue` (`/pipelines`) hosts the Kanban board, `reply_state` filter, and "Rules" drawer for `ext_crm_settings` and `ext_campaign_crm_configs`. `DealSidebarWidget.vue` mounts in Chat Contact Sidebar.

## Alternatives Considered

1. **Adding `auto_create_deal` directly to `BulkMessageCampaign` (`internal/models/`) and Campaigns UI:**
   - *Rejected by author:* Modifies core models, handlers, and campaign views, creating merge conflicts on `git rebase upstream/main`. Replaced with `ext_campaign_crm_configs` and a "Rules" drawer inside `PipelinesView.vue`.
2. **Loading all open deals on `GET /api/ext/crm/pipelines/:id/board`:**
   - *Rejected by author:* A 10k bulk campaign with a 5–10% reply rate dumps 500–1,000+ open deals into Stage 1, degrading board load time and browser rendering. Replaced with 50-deal per-stage pagination and SQL `GROUP BY stage_id` analytics.
3. **Spawning unbounded `go ext_crm.OnInboundMessage(...)` goroutines per webhook:**
   - *Rejected during Goldfish review:* A 10k campaign reply burst would spawn thousands of concurrent DB queries and exhaust the Postgres connection pool. Replaced with a bounded in-process channel (capacity 1,000, 4 worker goroutines) initialized in `ext_crm.Register`.

## Detailed Implementation

### Backend Extension (`internal/ext_crm/`)
1. `internal/ext_crm/models.go` *(new)*: Define `Pipeline`, `PipelineStage`, `Deal`, `CRMSettings`, and `CampaignCRMConfig` GORM structs (`ext_*` tables, no core FKs) plus `AutoMigrate(db)` running GORM `AutoMigrate` and explicit `db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_ext_deals_one_open_per_contact ON ext_deals (org_id, pipeline_id, contact_id) WHERE status = 'open'")`.
2. `internal/ext_crm/worker.go` *(new)*: Bounded in-process event queue (buffered channel capacity 1,000, 4 worker goroutines, non-blocking `select` drop-and-log on full channel so webhooks never block, `ctx.Done()` drain on shutdown, panic recovery, 3s context timeout per job) initialized in `Register(...)`. Exposes `OnInboundMessage(orgID, contactID)` and `OnOutboundMessage(orgID, contactID)`.
   - Inbound job: checks open Deal; if none, checks `bulk_message_recipients` (30-day window, `ORDER BY sent_at DESC LIMIT 1`) + `ext_campaign_crm_configs` or `ext_crm_settings.organic_tracking_enabled`; inserts Deal with `ON CONFLICT DO NOTHING` and falls back to updating `reply_state = 'pending_staff_reply'` and `last_message_at`.
   - Outbound job: updates open Deal `reply_state = 'pending_customer_reply'` without altering `stage_id`.
3. `internal/ext_crm/handlers.go` *(new)*: Implement `Register(app, api, authCheck)` accepting an exported auth/permission-check adapter from `handlers.App` (avoiding unexported `requireAuth`), gating endpoints with `crm.pipelines:read|write|delete`:
   - `GET/POST /api/ext/crm/pipelines` (POST seeds 5 default stages)
   - `GET /api/ext/crm/pipelines/:id/board` (50 deals/stage + batch-loaded/`LEFT JOIN` `contacts` for `profile_name`/`phone_number` + SQL `GROUP BY stage_id` analytics)
   - `GET /api/ext/crm/pipelines/:id/stages/:stageId/deals` (offset/limit pagination + batch-loaded `contacts`)
   - `POST /api/ext/crm/deals`, `PATCH /api/ext/crm/deals/:id/move` (syncs `Deal.Status` from `PipelineStage.IsWon`/`IsLost`; returns `409 Conflict` if re-opening hits `idx_ext_deals_one_open_per_contact`), `PATCH /api/ext/crm/deals/:id`
   - `GET /api/ext/crm/contacts/:contactId/deals` (accepts `crm.pipelines:read` OR `chat:read` so Chat agents can view)
   - `GET/PUT /api/ext/crm/settings`, `GET/PUT /api/ext/crm/campaign-configs`
4. `internal/ext_crm/crm_test.go` *(new)*: Integration tests using `testutil.SetupIsolatedTestDB` covering partial unique index concurrency, 30-day campaign attribution, `OnOutboundMessage` reply-state flip, `IsWon`/`IsLost` status sync, and 50-deal stage pagination.

### Core Touchpoints (5 Single-Line Edits)
5. `cmd/whatomate/main.go` *(edit)*: Call `ext_crm.AutoMigrate(db)` at boot and `ext_crm.Register(app, api)` during route setup.
6. `internal/handlers/chatbot_processor.go` *(edit)*: Add 1-line `ext_crm.OnInboundMessage(orgID, contact.ID)` after inbound message persist.
7. `internal/handlers/contacts.go` *(edit)*: Add 1-line `ext_crm.OnOutboundMessage(orgID, contact.ID)` in `SendMessage` (manual staff Chat reply only).
8. `internal/database/role_permission_sync.go` *(edit)*: Register `crm.pipelines:read`, `crm.pipelines:write`, `crm.pipelines:delete` in permission seed.
9. `internal/mcp/excluded.go` *(edit)*: Add `/api/ext/crm/*` to `ExcludedRoutes` so `TestCatalogParity` passes.

### Frontend Extension (`frontend/src/views/extensions/crm/` & `frontend/src/components/extensions/crm/`)
10. `frontend/src/views/extensions/crm/routes.ts` *(new)*: Export `crmRoutes` (`/pipelines` → `PipelinesView.vue`).
11. `frontend/src/views/extensions/crm/PipelinesView.vue` *(new)*: Top bar (pipeline selector, search, `reply_state` filter), analytics strip, drag-and-drop Kanban columns (50/stage + "Load more"), and "Rules" drawer for `ext_crm_settings` / `ext_campaign_crm_configs`.
12. `frontend/src/components/extensions/crm/DealCard.vue` *(new)*: Contact name, phone, value, source badge, and `reply_state` pill; click navigates to `/chat?c=<contact_id>`.
13. `frontend/src/components/extensions/crm/DealSidebarWidget.vue` *(new)*: Chat Contact Sidebar widget showing active Deal stage dropdown, value, `reply_state`, and "Add to CRM" action.
14. `frontend/src/router/index.ts` & Chat Contact Sidebar view *(edit)*: Spread `...crmRoutes` and mount `<DealSidebarWidget :contact-id="contact.id" />`.
