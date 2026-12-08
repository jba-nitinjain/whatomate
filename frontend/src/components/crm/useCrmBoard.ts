import { ref, shallowRef } from 'vue'
import { toast } from 'vue-sonner'
import { crmService } from '@/services/crm'
import { getErrorMessage } from '@/lib/api-utils'
import type { CRMAnalytics, CRMBoardFilters, CRMDeal, CRMPipeline, CRMStage } from '@/types/crm'
import { moveDealLocally, shiftStageTotals, type DealsByStage } from './crmUtils'

/** Board state for one pipeline: columns, paging, analytics and optimistic moves. */
export function useCrmBoard(moveFailedMessage: () => string) {
  const pipeline = ref<CRMPipeline | null>(null)
  const columns = shallowRef<DealsByStage>({})
  const hasMore = ref<Record<string, boolean>>({})
  const analytics = ref<CRMAnalytics | null>(null)
  const isLoading = ref(false)
  const loadingMore = ref<Record<string, boolean>>({})
  let loadSeq = 0

  async function load(pipelineId: string, filters: CRMBoardFilters) {
    const seq = ++loadSeq
    isLoading.value = true
    try {
      const board = await crmService.board(pipelineId, filters)
      if (seq !== loadSeq) return
      pipeline.value = board.pipeline
      columns.value = board.deals_by_stage ?? {}
      hasMore.value = board.has_more ?? {}
      analytics.value = board.analytics
    } finally {
      if (seq === loadSeq) isLoading.value = false
    }
  }

  async function loadMore(stageId: string, filters: CRMBoardFilters) {
    if (!pipeline.value || loadingMore.value[stageId]) return
    loadingMore.value = { ...loadingMore.value, [stageId]: true }
    try {
      const current = columns.value[stageId] ?? []
      const page = await crmService.stageDeals(pipeline.value.id, stageId, current.length, filters)
      const seen = new Set(current.map(d => d.id))
      columns.value = { ...columns.value, [stageId]: [...current, ...page.deals.filter(d => !seen.has(d.id))] }
      hasMore.value = { ...hasMore.value, [stageId]: page.has_more }
    } catch (e) {
      toast.error(getErrorMessage(e, moveFailedMessage()))
    } finally {
      loadingMore.value = { ...loadingMore.value, [stageId]: false }
    }
  }

  /** Moves a deal to another stage at once, and puts it back if the server refuses. */
  async function moveDeal(dealId: string, toStage: CRMStage) {
    const before = columns.value
    const next = moveDealLocally(before, dealId, toStage)
    if (!next) return
    const deal = Object.values(before).flat().find(d => d.id === dealId) as CRMDeal
    const prevAnalytics = analytics.value ? structuredClone(analytics.value) : null
    columns.value = next
    if (analytics.value) {
      shiftStageTotals(analytics.value.count_by_stage, analytics.value.value_by_stage, deal, deal.stage_id, toStage.id)
    }
    try {
      const saved = await crmService.moveDeal(dealId, toStage.id)
      replaceDeal(saved)
    } catch (e) {
      columns.value = before
      analytics.value = prevAnalytics
      toast.error(getErrorMessage(e, moveFailedMessage()))
    }
  }

  /** Replaces a deal in place (or moves it to its new column) after an edit. */
  function replaceDeal(deal: CRMDeal) {
    const out: DealsByStage = {}
    for (const [stageId, deals] of Object.entries(columns.value)) {
      out[stageId] = deals.filter(d => d.id !== deal.id)
    }
    const target = out[deal.stage_id] ?? []
    const oldIndex = (columns.value[deal.stage_id] ?? []).findIndex(d => d.id === deal.id)
    if (oldIndex >= 0) target.splice(oldIndex, 0, deal)
    else target.unshift(deal)
    out[deal.stage_id] = target
    columns.value = out
  }

  function removeDeal(dealId: string) {
    const out: DealsByStage = {}
    for (const [stageId, deals] of Object.entries(columns.value)) {
      out[stageId] = deals.filter(d => d.id !== dealId)
    }
    columns.value = out
  }

  function reset() {
    loadSeq++
    pipeline.value = null
    columns.value = {}
    hasMore.value = {}
    analytics.value = null
  }

  return { pipeline, columns, hasMore, analytics, isLoading, loadingMore, load, loadMore, moveDeal, replaceDeal, removeDeal, reset }
}
