import { api } from '@/services/api'
import type {
  CRMBoard, CRMBoardFilters, CRMCampaignRule, CRMDeal, CRMDealStatus, CRMPipeline, CRMSettings, CRMStageInput,
} from '@/types/crm'

// Unwraps the standard { status, data } envelope.
function data<T>(res: { data: any }): T {
  return (res.data?.data ?? res.data) as T
}

export const crmService = {
  async listPipelines(): Promise<CRMPipeline[]> {
    return data<{ pipelines: CRMPipeline[] }>(await api.get('/crm/pipelines')).pipelines ?? []
  },
  async createPipeline(body: { name: string; currency?: string; is_default?: boolean }): Promise<CRMPipeline> {
    return data(await api.post('/crm/pipelines', body))
  },
  async updatePipeline(id: string, body: { name?: string; currency?: string; is_default?: boolean }): Promise<CRMPipeline> {
    return data(await api.put(`/crm/pipelines/${id}`, body))
  },
  async deletePipeline(id: string): Promise<void> {
    await api.delete(`/crm/pipelines/${id}`)
  },
  async saveStages(id: string, stages: CRMStageInput[]): Promise<CRMPipeline> {
    return data(await api.put(`/crm/pipelines/${id}/stages`, { stages }))
  },
  async board(id: string, filters: CRMBoardFilters): Promise<CRMBoard> {
    return data(await api.get(`/crm/pipelines/${id}/board`, { params: cleanFilters(filters) }))
  },
  async stageDeals(id: string, stageId: string, offset: number, filters: CRMBoardFilters): Promise<{ deals: CRMDeal[]; has_more: boolean }> {
    return data(await api.get(`/crm/pipelines/${id}/stages/${stageId}/deals`, { params: { offset, limit: 50, ...cleanFilters(filters) } }))
  },
  async createDeal(body: { pipeline_id: string; contact_id: string; stage_id?: string; title?: string; value?: number }): Promise<CRMDeal> {
    return data(await api.post('/crm/deals', body))
  },
  async updateDeal(id: string, body: { title?: string; value?: number; assigned_to?: string; status?: CRMDealStatus }): Promise<CRMDeal> {
    return data(await api.put(`/crm/deals/${id}`, body))
  },
  async moveDeal(id: string, stageId: string): Promise<CRMDeal> {
    return data(await api.put(`/crm/deals/${id}/move`, { stage_id: stageId, position: 0 }))
  },
  async deleteDeal(id: string): Promise<void> {
    await api.delete(`/crm/deals/${id}`)
  },
  async contactDeals(contactId: string): Promise<CRMDeal[]> {
    return data<{ deals: CRMDeal[] }>(await api.get(`/crm/contacts/${contactId}/deals`)).deals ?? []
  },
  async getSettings(): Promise<CRMSettings> {
    return data(await api.get('/crm/settings'))
  },
  async saveSettings(body: CRMSettings): Promise<CRMSettings> {
    return data(await api.put('/crm/settings', body))
  },
  async listRules(): Promise<CRMCampaignRule[]> {
    return data<{ rules: CRMCampaignRule[] }>(await api.get('/crm/campaign-rules')).rules ?? []
  },
  async saveRule(body: Omit<CRMCampaignRule, 'campaign_name' | 'campaign_status'>): Promise<CRMCampaignRule> {
    return data(await api.put('/crm/campaign-rules', body))
  },
  async deleteRule(campaignId: string): Promise<void> {
    await api.delete(`/crm/campaign-rules/${campaignId}`)
  },
}

function cleanFilters(f: CRMBoardFilters): Record<string, string> {
  const out: Record<string, string> = {}
  if (f.reply_state) out.reply_state = f.reply_state
  if (f.search?.trim()) out.search = f.search.trim()
  if (f.assigned_to) out.assigned_to = f.assigned_to
  return out
}
