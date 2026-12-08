import type { CRMDeal, CRMDealStatus, CRMStage } from '@/types/crm'

export const STAGE_COLORS = ['blue', 'yellow', 'purple', 'orange', 'green', 'red', 'gray'] as const

const STAGE_DOT: Record<string, string> = {
  blue: 'bg-blue-500', yellow: 'bg-yellow-500', purple: 'bg-purple-500', orange: 'bg-orange-500',
  green: 'bg-green-500', red: 'bg-red-500', gray: 'bg-gray-400',
}

export function stageDotClass(color: string): string {
  return STAGE_DOT[color] ?? STAGE_DOT.blue
}

/** Formats a deal value in the pipeline currency, Indian digit grouping, no decimals when whole. */
export function formatMoney(value: number, currency = 'INR'): string {
  const amount = Number.isFinite(value) ? value : 0
  try {
    return new Intl.NumberFormat('en-IN', {
      style: 'currency', currency, maximumFractionDigits: Number.isInteger(amount) ? 0 : 2,
    }).format(amount)
  } catch {
    return `${currency} ${amount.toLocaleString('en-IN')}`
  }
}

/** Status a deal takes when it lands in this stage (mirrors the backend). */
export function statusForStage(stage: Pick<CRMStage, 'is_won' | 'is_lost'>): CRMDealStatus {
  if (stage.is_won) return 'won'
  if (stage.is_lost) return 'lost'
  return 'open'
}

export type DealsByStage = Record<string, CRMDeal[]>

/**
 * Optimistically moves a deal between columns. Returns the new map, or null
 * when the deal is not found or already in that stage. The input is untouched,
 * so the caller can restore it on failure.
 */
export function moveDealLocally(board: DealsByStage, dealId: string, toStage: CRMStage): DealsByStage | null {
  let found: CRMDeal | undefined
  let fromStage = ''
  for (const [stageId, deals] of Object.entries(board)) {
    found = deals.find(d => d.id === dealId)
    if (found) { fromStage = stageId; break }
  }
  if (!found || fromStage === toStage.id) return null
  const moved: CRMDeal = { ...found, stage_id: toStage.id, stage_name: toStage.name, status: statusForStage(toStage) }
  return {
    ...board,
    [fromStage]: board[fromStage].filter(d => d.id !== dealId),
    [toStage.id]: [moved, ...(board[toStage.id] ?? [])],
  }
}

/** Moves the deal's count and value between stages in the analytics maps. */
export function shiftStageTotals(
  counts: Record<string, number>, values: Record<string, number>, deal: CRMDeal, from: string, to: string,
): void {
  counts[from] = Math.max(0, (counts[from] ?? 0) - 1)
  counts[to] = (counts[to] ?? 0) + 1
  values[from] = Math.max(0, (values[from] ?? 0) - (deal.value || 0))
  values[to] = (values[to] ?? 0) + (deal.value || 0)
}
