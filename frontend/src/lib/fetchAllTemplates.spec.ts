import { describe, it, expect, vi, beforeEach } from 'vitest'

const list = vi.fn()
vi.mock('@/services/api', () => ({ templatesService: { list: (...a: unknown[]) => list(...a) } }))

import { fetchAllTemplates } from './fetchAllTemplates'

describe('fetchAllTemplates', () => {
  beforeEach(() => list.mockReset())

  it('fetches every page until a short page', async () => {
    const page = (n: number, from: number) => ({ data: { data: { templates: Array.from({ length: n }, (_, i) => ({ id: from + i })), total: 150 } } })
    list.mockResolvedValueOnce(page(100, 0)).mockResolvedValueOnce(page(50, 100))
    const all = await fetchAllTemplates('acc')
    expect(all).toHaveLength(150)
    expect(list).toHaveBeenNthCalledWith(1, { account: 'acc', page: 1, limit: 100 })
    expect(list).toHaveBeenNthCalledWith(2, { account: 'acc', page: 2, limit: 100 })
  })

  it('stops after one call when the first page is short', async () => {
    list.mockResolvedValueOnce({ data: { data: { templates: [{ id: 1 }], total: 1 } } })
    expect(await fetchAllTemplates()).toHaveLength(1)
    expect(list).toHaveBeenCalledTimes(1)
  })
})
