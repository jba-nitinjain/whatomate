package mcp

// Area "crm": sales pipelines, deals and the rules that open deals from replies.

func init() {
	registerArea(Area{
		Key:   "crm",
		Title: "CRM pipelines",
		Description: "Kanban sales pipelines with stages and deals (one open deal per contact and pipeline). " +
			"Customer messages mark a contact's open deals as waiting on staff; staff replies mark them waiting on the customer. " +
			"Campaign rules and organic tracking open deals automatically when a contact writes in. Values are in major units (e.g. 1500.50).",
	})
	pipelineBody := mxObj(nil, map[string]any{
		"name":       mxStr("Pipeline name (required on create)."),
		"currency":   mxStr("ISO currency code, default INR."),
		"is_default": mxBool("Make this the default pipeline."),
	})
	filters := []Param{
		mxQEnum("reply_state", "Only deals in this reply state.", "pending_staff_reply", "pending_customer_reply"),
		mxQ("search", "string", "Match deal title, contact name or phone."),
		mxQ("assigned_to", "string", "User UUID, or 'me'."),
	}
	register(
		Entry{Area: "crm", Method: "GET", Path: "/api/crm/pipelines", Summary: "List pipelines with their ordered stages (default first).",
			Permission: "crm:read"},
		Entry{Area: "crm", Method: "POST", Path: "/api/crm/pipelines", Summary: "Create a pipeline with stages New, Qualified, Proposal, Won, Lost.",
			Permission: "crm:write", Body: pipelineBody},
		Entry{Area: "crm", Method: "PUT", Path: "/api/crm/pipelines/{id}", Summary: "Rename a pipeline, change its currency or make it the default.",
			Permission: "crm:write", Body: pipelineBody},
		Entry{Area: "crm", Method: "DELETE", Path: "/api/crm/pipelines/{id}", Summary: "Delete a pipeline with all its stages, deals and campaign rules.",
			Permission: "crm:delete", SideEffects: "deletes data"},
		Entry{Area: "crm", Method: "PUT", Path: "/api/crm/pipelines/{id}/stages",
			Summary: "Replace the pipeline's stages with this ordered list. Stages left out are deleted (409 if they still hold deals or rules). " +
				"At most one won and one lost stage; at least one open stage.",
			Permission: "crm:write",
			Body: mxObj([]string{"stages"}, map[string]any{
				"stages": mxArr("Ordered stages", mxObj([]string{"name"}, map[string]any{
					"id":      mxStr("Existing stage UUID; omit for a new stage."),
					"name":    mxStr("Stage name."),
					"color":   mxStr("Colour name, e.g. blue, green, red."),
					"is_won":  mxBool("Deals moved here are won."),
					"is_lost": mxBool("Deals moved here are lost."),
				})),
			})},
		Entry{Area: "crm", Method: "GET", Path: "/api/crm/pipelines/{id}/board",
			Summary:    "Kanban board: up to 50 deals per stage (deals_by_stage, has_more) and pipeline analytics.",
			Permission: "crm:read", Query: filters},
		Entry{Area: "crm", Method: "GET", Path: "/api/crm/pipelines/{id}/stages/{stageId}/deals", Summary: "Next page of one stage's deals.",
			Permission: "crm:read", Query: append([]Param{mxQ("offset", "integer", "Deals to skip."), mxQ("limit", "integer", "Page size, max 100.")}, filters...)},
		Entry{Area: "crm", Method: "POST", Path: "/api/crm/deals", Summary: "Open a deal for a contact (409 if it already has an open deal in the pipeline).",
			Permission: "crm:write",
			Body: mxObj([]string{"pipeline_id", "contact_id"}, map[string]any{
				"pipeline_id": mxStr("Pipeline UUID."),
				"stage_id":    mxStr("Stage UUID; default the first stage."),
				"contact_id":  mxStr("Contact UUID."),
				"title":       mxStr("Deal title; default the contact name."),
				"value":       mxInt("Deal value in major units."),
				"assigned_to": mxStr("User UUID."),
			})},
		Entry{Area: "crm", Method: "GET", Path: "/api/crm/deals/{id}", Summary: "Get one deal.", Permission: "crm:read"},
		Entry{Area: "crm", Method: "PUT", Path: "/api/crm/deals/{id}",
			Summary:    "Edit a deal. Setting status won/lost/open also moves it to the matching stage.",
			Permission: "crm:write",
			Body: mxObj(nil, map[string]any{
				"title":       mxStr("Deal title."),
				"value":       mxInt("Deal value in major units."),
				"assigned_to": mxStr("User UUID; empty string clears."),
				"status":      mxEnum("Deal status.", "open", "won", "lost"),
			})},
		Entry{Area: "crm", Method: "PUT", Path: "/api/crm/deals/{id}/move", Summary: "Move a deal to another stage of its pipeline; status follows the stage.",
			Permission: "crm:write",
			Body: mxObj([]string{"stage_id"}, map[string]any{
				"stage_id": mxStr("Target stage UUID."),
				"position": mxInt("Position within the stage."),
			})},
		Entry{Area: "crm", Method: "DELETE", Path: "/api/crm/deals/{id}", Summary: "Delete a deal.", Permission: "crm:delete", SideEffects: "deletes data"},
		Entry{Area: "crm", Method: "GET", Path: "/api/crm/contacts/{id}/deals", Summary: "A contact's deals, newest first.", Permission: "crm:read"},
		Entry{Area: "crm", Method: "GET", Path: "/api/crm/settings", Summary: "Organic tracking settings.", Permission: "crm:read"},
		Entry{Area: "crm", Method: "PUT", Path: "/api/crm/settings",
			Summary:    "Turn organic tracking on or off: open a deal when a contact with no deal writes in, outside any campaign rule.",
			Permission: "crm:write",
			Body: mxObj([]string{"organic_tracking_enabled"}, map[string]any{
				"organic_tracking_enabled": mxBool("Open deals for organic chats."),
				"organic_pipeline_id":      mxStr("Pipeline for organic deals; default the default pipeline."),
			})},
		Entry{Area: "crm", Method: "GET", Path: "/api/crm/campaign-rules", Summary: "Campaigns whose replies open deals.", Permission: "crm:read"},
		Entry{Area: "crm", Method: "PUT", Path: "/api/crm/campaign-rules",
			Summary:    "Create or update a campaign rule: a reply within 30 days of the campaign opens a deal in this pipeline stage.",
			Permission: "crm:write",
			Body: mxObj([]string{"campaign_id", "pipeline_id", "stage_id"}, map[string]any{
				"campaign_id":      mxStr("Campaign UUID."),
				"auto_create_deal": mxBool("Rule enabled."),
				"pipeline_id":      mxStr("Pipeline UUID."),
				"stage_id":         mxStr("Open stage UUID."),
			})},
		Entry{Area: "crm", Method: "DELETE", Path: "/api/crm/campaign-rules/{campaignId}", Summary: "Remove a campaign rule.",
			Permission: "crm:delete", SideEffects: "deletes data"},
	)
}
