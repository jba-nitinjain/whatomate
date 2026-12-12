import { templatesService } from '@/services/api'

const PAGE_SIZE = 100

// fetchAllTemplates loads every template for an account. The API pages its
// results (max 100 per page), so a single call shows an incomplete list for
// accounts with many templates.
export async function fetchAllTemplates<T = any>(account?: string): Promise<T[]> {
  const all: T[] = []
  for (let page = 1; ; page++) {
    const response = await templatesService.list({ ...(account ? { account } : {}), page, limit: PAGE_SIZE })
    const data = (response.data as any).data || response.data || {}
    const batch: T[] = data.templates || []
    all.push(...batch)
    if (batch.length < PAGE_SIZE || all.length >= (data.total ?? 0)) break
  }
  return all
}
