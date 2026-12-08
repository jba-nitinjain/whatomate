import { ref } from 'vue'
import { usersService } from '@/services/api'
import { useAuthStore } from '@/stores/auth'
import { useOrganizationsStore } from '@/stores/organizations'

export interface CRMAssignee { id: string; name: string }

// Shared across dialogs so the user list is fetched once per organisation.
const cache = ref<CRMAssignee[] | null>(null)
let cacheOrg: string | null = null
let pending: Promise<void> | null = null

/**
 * Team members a deal can be assigned to. Users without `users:read`
 * still get themselves, so "assign to me" always works.
 */
export function useCrmAssignees() {
  const authStore = useAuthStore()
  const orgStore = useOrganizationsStore()
  const assignees = ref<CRMAssignee[]>(cache.value ?? [])

  function withSelf(list: CRMAssignee[]): CRMAssignee[] {
    const me = authStore.user
    if (me && !list.some(u => u.id === me.id)) return [{ id: me.id, name: me.full_name || me.email }, ...list]
    return list
  }

  async function loadAssignees() {
    const org = orgStore.selectedOrgId ?? ''
    if (cacheOrg !== org) { cache.value = null; cacheOrg = org }
    if (cache.value) { assignees.value = cache.value; return }
    if (!pending) {
      pending = (async () => {
        let list: CRMAssignee[] = []
        if (authStore.hasPermission('users', 'read')) {
          try {
            const res = await usersService.list({ limit: 200 })
            const data = (res.data as any).data ?? res.data
            list = (data.users ?? []).map((u: any) => ({ id: u.id, name: u.full_name || u.email }))
          } catch { /* fall back to self only */ }
        }
        cache.value = withSelf(list)
      })().finally(() => { pending = null })
    }
    await pending
    assignees.value = cache.value ?? withSelf([])
  }

  return { assignees, loadAssignees }
}
