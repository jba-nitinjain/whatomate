import { describe, it, expect } from 'vitest'
import { formatMoney, moveDealLocally, statusForStage, shiftStageTotals } from './crmUtils'
import type { CRMDeal, CRMStage } from '@/types/crm'

function deal(id: string, stage: string, value = 100): CRMDeal {
  return {
    id, pipeline_id: 'p', stage_id: stage, contact_id: 'c' + id, title: 'T' + id, value, status: 'open',
    reply_state: 'pending_staff_reply', source: 'manual', position: 0, created_at: '', updated_at: '',
    contact_name: 'N', contact_phone: '91', stage_name: stage,
  }
}
const stage = (id: string, extra: Partial<CRMStage> = {}): CRMStage =>
  ({ id, pipeline_id: 'p', name: id.toUpperCase(), color: 'blue', position: 0, is_won: false, is_lost: false, ...extra })

describe('formatMoney', () => {
  it('uses Indian grouping and drops decimals for whole values', () => {
    expect(formatMoney(150000, 'INR')).toBe('₹1,50,000')
    expect(formatMoney(10.5, 'INR')).toBe('₹10.50')
  })
  it('falls back when the currency code is invalid', () => {
    expect(formatMoney(5, 'NOPE!')).toBe('NOPE! 5')
  })
})

describe('statusForStage', () => {
  it('maps won/lost stages', () => {
    expect(statusForStage({ is_won: true, is_lost: false })).toBe('won')
    expect(statusForStage({ is_won: false, is_lost: true })).toBe('lost')
    expect(statusForStage({ is_won: false, is_lost: false })).toBe('open')
  })
})

describe('moveDealLocally', () => {
  const board = { a: [deal('1', 'a'), deal('2', 'a')], b: [deal('3', 'b')] }

  it('moves the deal to the top of the target column without mutating the input', () => {
    const next = moveDealLocally(board, '2', stage('b', { is_won: true }))!
    expect(next.a.map(d => d.id)).toEqual(['1'])
    expect(next.b.map(d => d.id)).toEqual(['2', '3'])
    expect(next.b[0].status).toBe('won')
    expect(board.a).toHaveLength(2)
  })
  it('returns null for unknown deals or same-stage drops', () => {
    expect(moveDealLocally(board, 'x', stage('b'))).toBeNull()
    expect(moveDealLocally(board, '1', stage('a'))).toBeNull()
  })
})

describe('shiftStageTotals', () => {
  it('moves count and value and never goes negative', () => {
    const counts = { a: 1 }, values = { a: 50 }
    shiftStageTotals(counts, values, deal('1', 'a', 100), 'a', 'b')
    expect(counts).toEqual({ a: 0, b: 1 })
    expect(values).toEqual({ a: 0, b: 100 })
  })
})
