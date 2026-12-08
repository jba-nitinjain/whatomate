<script setup lang="ts">
import { ref, watch, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Badge } from '@/components/ui/badge'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { DeleteConfirmDialog } from '@/components/shared'
import { crmService } from '@/services/crm'
import { getErrorMessage } from '@/lib/api-utils'
import { formatDate } from '@/lib/utils'
import type { CRMDeal, CRMDealStatus } from '@/types/crm'
import { useCrmAssignees } from './useCrmAssignees'
import { Trophy, XCircle, RotateCcw, MessageSquare, Trash2, Loader2 } from 'lucide-vue-next'

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ deal: CRMDeal | null; currency: string; canWrite: boolean; canDelete: boolean }>()
const emit = defineEmits<{ updated: [deal: CRMDeal]; deleted: [id: string] }>()
const { t } = useI18n()
const router = useRouter()
const { assignees, loadAssignees } = useCrmAssignees()

const UNASSIGNED = '__none__'
const title = ref('')
const value = ref<number | string>(0)
const assignee = ref(UNASSIGNED)
const isSaving = ref(false)
const isDeleteOpen = ref(false)
const isDeleting = ref(false)

const assigneeOptions = computed(() => {
  const list = [...assignees.value]
  const d = props.deal
  if (d?.assigned_to && !list.some(u => u.id === d.assigned_to)) list.push({ id: d.assigned_to, name: d.assigned_name || d.assigned_to })
  return list
})

watch(() => [open.value, props.deal] as const, ([isOpen, deal]) => {
  if (!isOpen || !deal) return
  title.value = deal.title
  value.value = deal.value
  assignee.value = deal.assigned_to || UNASSIGNED
  if (props.canWrite) loadAssignees()
}, { immediate: true })

async function save(extra: { status?: CRMDealStatus } = {}) {
  if (!props.deal) return
  if (!title.value.trim()) { toast.error(t('crm.nameRequired')); return }
  isSaving.value = true
  try {
    const updated = await crmService.updateDeal(props.deal.id, {
      title: title.value.trim(),
      value: Number(value.value) || 0,
      assigned_to: assignee.value === UNASSIGNED ? '' : assignee.value,
      ...extra,
    })
    emit('updated', updated)
    toast.success(t('crm.saved'))
    open.value = false
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.moveFailed')))
  } finally {
    isSaving.value = false
  }
}

async function confirmDelete() {
  if (!props.deal) return
  isDeleting.value = true
  try {
    await crmService.deleteDeal(props.deal.id)
    emit('deleted', props.deal.id)
    toast.success(t('crm.dealDeleted'))
    isDeleteOpen.value = false
    open.value = false
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.deleteDeal')))
  } finally {
    isDeleting.value = false
  }
}

function openChat() {
  if (!props.deal) return
  open.value = false
  router.push(`/chat/${props.deal.contact_id}`)
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent v-if="deal" class="sm:max-w-lg">
      <DialogHeader>
        <DialogTitle class="flex items-center gap-2">
          {{ deal.contact_name || deal.contact_phone }}
          <Badge variant="outline">{{ t(`crm.status.${deal.status}`) }}</Badge>
        </DialogTitle>
        <DialogDescription>
          {{ deal.contact_phone }} · {{ deal.stage_name }} · {{ t(`crm.source.${deal.source}`) }}
          <template v-if="deal.campaign_name"> · {{ t('crm.fromCampaign', { name: deal.campaign_name }) }}</template>
        </DialogDescription>
      </DialogHeader>

      <div class="grid gap-4 py-2">
        <div class="grid gap-2">
          <Label for="deal-title">{{ t('crm.dealTitle') }}</Label>
          <Input id="deal-title" v-model="title" :disabled="!canWrite" maxlength="255" />
        </div>
        <div class="grid grid-cols-2 gap-4">
          <div class="grid gap-2">
            <Label for="deal-value">{{ t('crm.value') }} ({{ currency }})</Label>
            <Input id="deal-value" v-model="value" type="number" min="0" step="0.01" :disabled="!canWrite" />
          </div>
          <div class="grid gap-2">
            <Label>{{ t('crm.assignedTo') }}</Label>
            <Select v-model="assignee" :disabled="!canWrite">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem :value="UNASSIGNED">{{ t('crm.unassigned') }}</SelectItem>
                <SelectItem v-for="u in assigneeOptions" :key="u.id" :value="u.id">{{ u.name }}</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>
        <div class="flex gap-6 text-xs text-muted-foreground">
          <span>{{ t('crm.created') }}: {{ formatDate(deal.created_at) }}</span>
          <span v-if="deal.last_message_at">{{ t('crm.lastMessage') }}: {{ formatDate(deal.last_message_at) }}</span>
        </div>
      </div>

      <DialogFooter class="flex-col sm:flex-row gap-2 sm:justify-between">
        <div class="flex flex-wrap gap-2">
          <Button variant="outline" size="sm" @click="openChat"><MessageSquare class="h-4 w-4 mr-1" />{{ t('crm.openChat') }}</Button>
          <template v-if="canWrite">
            <Button v-if="deal.status !== 'won'" variant="outline" size="sm" class="text-green-600" :disabled="isSaving" @click="save({ status: 'won' })"><Trophy class="h-4 w-4 mr-1" />{{ t('crm.markWon') }}</Button>
            <Button v-if="deal.status !== 'lost'" variant="outline" size="sm" class="text-red-500" :disabled="isSaving" @click="save({ status: 'lost' })"><XCircle class="h-4 w-4 mr-1" />{{ t('crm.markLost') }}</Button>
            <Button v-if="deal.status !== 'open'" variant="outline" size="sm" :disabled="isSaving" @click="save({ status: 'open' })"><RotateCcw class="h-4 w-4 mr-1" />{{ t('crm.reopen') }}</Button>
          </template>
        </div>
        <div class="flex gap-2">
          <Button v-if="canDelete" variant="ghost" size="sm" class="text-destructive" @click="isDeleteOpen = true"><Trash2 class="h-4 w-4" /></Button>
          <Button v-if="canWrite" size="sm" :disabled="isSaving" @click="save()">
            <Loader2 v-if="isSaving" class="h-4 w-4 mr-1 animate-spin" />{{ t('common.save') }}
          </Button>
        </div>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <DeleteConfirmDialog
    v-model:open="isDeleteOpen"
    :title="t('crm.deleteDeal')"
    :item-name="deal?.title"
    :description="t('crm.deleteDealWarning')"
    :is-submitting="isDeleting"
    @confirm="confirmDelete"
  />
</template>
