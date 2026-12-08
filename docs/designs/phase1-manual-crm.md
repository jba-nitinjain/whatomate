# Phase 1 CRM Pipelines & Campaign Reply Tracking

- **Author:** chetan (original proposal), revised during implementation
- **Date:** 07/12/2026, revised 08/12/2026
- **Status:** Implemented

## The problem

Operators send large WhatsApp campaigns, and customer replies land in the shared Chat inbox. Without a pipeline:

- Staff cannot see which campaign leads or organic chats sit at which deal stage.
- Staff cannot filter by who owes the next reply: the team (`pending_staff_reply`) or the customer (`pending_customer_reply`).

## What ships

- **Pipelines page** (`/crm`, Messaging menu, `crm` permission). A Kanban board per pipeline with drag-and-drop between stages, 50 deals per stage with "Load more", search (title, contact name, phone), a reply-state filter and an "Assigned to me" toggle. An analytics strip shows open value, open deals, deals waiting on the team and the win rate.
- **Pipelines and stages.** A new pipeline is seeded with New, Qualified, Proposal, Won, Lost. Stages can be renamed, recoloured, reordered, added and removed (1 to 30 stages, at most one Won and one Lost stage, at least one open stage). A stage that still holds deals or campaign rules cannot be removed. The first pipeline becomes the default.
- **Deals.** One open deal per contact per pipeline (partial unique index). Each deal has a title, value (pipeline currency, INR by default), assignee, status (open / won / lost), source (manual / campaign / organic) and reply state. Moving a deal into a Won or Lost stage closes it; "Mark won/lost/Reopen" moves it to the matching stage.
- **Chat integration.** The contact info panel lists the contact's deals and can add the contact to a pipeline. Agents with only `chat:read` can see deals but not change them.
- **Reply tracking.** A customer message marks the contact's open deals `pending_staff_reply`. A staff reply sent from the app (text, media, template) marks them `pending_customer_reply`. Bot and campaign sends do not count as staff replies.
- **Automatic deals (Rules sheet).**
  - Campaign rules: per campaign, choose a pipeline and an open stage. A reply within 30 days of a delivered campaign message opens a deal there, once per campaign and contact.
  - Organic tracking (off by default): a contact with no open deal and no matching campaign rule gets a deal in the chosen pipeline (or the default), unless they had a deal in that pipeline updated in the last 30 days.

## Design

- **Backend:** models in `internal/models/crm.go` (`crm_pipelines`, `crm_pipeline_stages`, `crm_deals`, `crm_settings`, `crm_campaign_rules`); handlers in `internal/handlers/crm_*.go`; 18 routes under `/api/crm/*` registered in `cmd/whatomate/main.go` and catalogued for the MCP connector in `internal/mcp/catalog_crm.go`.
- **Permissions:** new `crm` resource with read / write / delete. Every handler checks its own permission. Listing pipelines and a contact's deals also accepts `chat:read` so the chat panel works for agents.
- **Reply events:** `saveIncomingMessage` and `SendOutgoingMessage` (staff sends only) enqueue a small event on a bounded queue (1000 events, 4 workers, started lazily). A full queue drops the event and logs it; chat delivery never waits on CRM work. Auto-creation uses `ON CONFLICT DO NOTHING` against the one-open-deal index, so concurrent replies cannot create duplicates.
- **Data scoping:** every query is scoped to the caller's organisation, and cross-organisation references (pipeline, stage, contact, assignee, campaign) are rejected. CRM rows are hard-deleted; contacts and messages are never touched.
- **Frontend:** page `frontend/src/views/crm/PipelinesView.vue`, components in `frontend/src/components/crm/`, API client `frontend/src/services/crm.ts`, types `frontend/src/types/crm.ts`. Moves update the board at once and roll back if the server refuses.

## Not in this phase

- AI replies, AI deal extraction or automatic stage moves.
- Deal notes, activity history and custom deal fields.
- Exports and reports beyond the board analytics.
