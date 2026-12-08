export type CRMReplyState = 'pending_staff_reply' | 'pending_customer_reply'
export type CRMDealStatus = 'open' | 'won' | 'lost'
export type CRMDealSource = 'manual' | 'campaign' | 'organic'

export interface CRMStage {
  id: string
  pipeline_id: string
  name: string
  color: string
  position: number
  is_won: boolean
  is_lost: boolean
}

export interface CRMPipeline {
  id: string
  name: string
  currency: string
  is_default: boolean
  created_at: string
  stages: CRMStage[]
}

export interface CRMDeal {
  id: string
  pipeline_id: string
  stage_id: string
  contact_id: string
  campaign_id?: string | null
  campaign_name?: string
  assigned_to?: string | null
  assigned_name?: string
  title: string
  value: number
  status: CRMDealStatus
  reply_state: CRMReplyState
  source: CRMDealSource
  position: number
  last_message_at?: string | null
  created_at: string
  updated_at: string
  contact_name: string
  contact_phone: string
  stage_name: string
}

export interface CRMAnalytics {
  open_value: number
  count_by_stage: Record<string, number>
  value_by_stage: Record<string, number>
  won_count: number
  lost_count: number
  won_rate: number
  pending_staff_reply: number
}

export interface CRMBoard {
  pipeline: CRMPipeline
  deals_by_stage: Record<string, CRMDeal[]>
  has_more: Record<string, boolean>
  analytics: CRMAnalytics
}

export interface CRMBoardFilters {
  reply_state?: CRMReplyState
  search?: string
  assigned_to?: string
}

export interface CRMSettings {
  organic_tracking_enabled: boolean
  organic_pipeline_id: string | null
}

export interface CRMCampaignRule {
  campaign_id: string
  campaign_name: string
  campaign_status: string
  auto_create_deal: boolean
  pipeline_id: string
  stage_id: string
}

export interface CRMStageInput {
  id?: string
  name: string
  color: string
  is_won: boolean
  is_lost: boolean
}
