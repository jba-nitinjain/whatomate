<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { refDebounced } from '@vueuse/core'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { contactsService } from '@/services/api'
import { crmService } from '@/services/crm'
import { getErrorMessage } from '@/lib/api-utils'
import type { CRMDeal, CRMPipeline } from '@/types/crm'
import { Loader2 } from 'lucide-vue-next'

interface ContactOption { id: string; name: string; phone: string }

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ pipelines: CRMPipeline[]; pipelineId?: string; presetContact?: ContactOption | null }>()
const emit = defineEmits<{ created: [deal: CRMDeal] }>()
const { t } = useI18n()

const selectedPipeline = ref('')
const stageId = ref('')
const title = ref('')
const value = ref<number | string>('')
const contact = ref<ContactOption | null>(null)
const query = ref('')
const debouncedQuery = refDebounced(query, 300)
const results = ref<ContactOption[]>([])
const isSearching = ref(false)
const isSaving = ref(false)

const pipeline = computed(() => props.pipelines.find(p => p.id === selectedPipeline.value))
const openStages = computed(() => (pipeline.value?.stages ?? []).filter(s => !s.is_won && !s.is_lost))

watch(open, isOpen => {
  if (!isOpen) return
  selectedPipeline.value = props.pipelineId || props.pipelines.find(p => p.is_default)?.id || props.pipelines[0]?.id || ''
  contact.value = props.presetContact ?? null
  title.value = ''
  value.value = ''
  query.value = ''
  results.value = []
}, { immediate: true })

watch(openStages, stages => {
  if (!stages.some(s => s.id === stageId.value)) stageId.value = stages[0]?.id ?? ''
}, { immediate: true })

watch(debouncedQuery, async q => {
  if (props.presetContact || q.trim().length < 2) { results.value = []; return }
  isSearching.value = true
  try {
    const res = await contactsService.list({ search: q.trim(), limit: 8 })
    const data = (res.data as any).data ?? res.data
    results.value = (data.contacts ?? []).map((c: any) => ({ id: c.id, name: c.profile_name || c.name || c.phone_number, phone: c.phone_number }))
  } catch {
    results.value = []
  } finally {
    isSearching.value = false
  }
})

function pick(c: ContactOption) {
  contact.value = c
  if (!title.value) title.value = c.name
}

async function submit() {
  if (!contact.value) { toast.error(t('crm.chooseContact')); return }
  if (!selectedPipeline.value) return
  isSaving.value = true
  try {
    const deal = await crmService.createDeal({
      pipeline_id: selectedPipeline.value,
      contact_id: contact.value.id,
      stage_id: stageId.value || undefined,
      title: title.value.trim() || undefined,
      value: Number(value.value) || 0,
    })
    emit('created', deal)
    toast.success(t('crm.dealCreated'))
    open.value = false
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.newDeal')))
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-md">
      <DialogHeader><DialogTitle>{{ t('crm.newDeal') }}</DialogTitle></DialogHeader>
      <div class="grid gap-4 py-2">
        <div class="grid gap-2">
          <Label>{{ t('crm.contact') }}</Label>
          <div v-if="contact" class="flex items-center justify-between rounded-md border px-3 py-2 text-sm">
            <span class="truncate">{{ contact.name }} <span class="text-muted-foreground">· {{ contact.phone }}</span></span>
            <Button v-if="!presetContact" variant="ghost" size="sm" @click="contact = null">✕</Button>
          </div>
          <template v-else>
            <Input v-model="query" :placeholder="t('crm.searchContacts')" />
            <div v-if="query.trim().length >= 2" class="rounded-md border max-h-48 overflow-y-auto">
              <div v-if="isSearching" class="p-3 flex justify-center"><Loader2 class="h-4 w-4 animate-spin" /></div>
              <p v-else-if="results.length === 0" class="p-3 text-xs text-muted-foreground">{{ t('crm.noContacts') }}</p>
              <button v-for="c in results" :key="c.id" type="button" class="w-full text-left px-3 py-2 text-sm hover:bg-muted flex items-center justify-between" @click="pick(c)">
                <span class="truncate">{{ c.name }} <span class="text-muted-foreground">· {{ c.phone }}</span></span>
              </button>
            </div>
          </template>
        </div>
        <div class="grid grid-cols-2 gap-4">
          <div v-if="pipelines.length > 1" class="grid gap-2">
            <Label>{{ t('crm.pipeline') }}</Label>
            <Select v-model="selectedPipeline">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem v-for="p in pipelines" :key="p.id" :value="p.id">{{ p.name }}</SelectItem></SelectContent>
            </Select>
          </div>
          <div class="grid gap-2">
            <Label>{{ t('crm.stage') }}</Label>
            <Select v-model="stageId">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent><SelectItem v-for="s in openStages" :key="s.id" :value="s.id">{{ s.name }}</SelectItem></SelectContent>
            </Select>
          </div>
        </div>
        <div class="grid grid-cols-2 gap-4">
          <div class="grid gap-2">
            <Label for="new-deal-title">{{ t('crm.dealTitle') }}</Label>
            <Input id="new-deal-title" v-model="title" maxlength="255" />
          </div>
          <div class="grid gap-2">
            <Label for="new-deal-value">{{ t('crm.value') }} ({{ pipeline?.currency || 'INR' }})</Label>
            <Input id="new-deal-value" v-model="value" type="number" min="0" step="0.01" />
          </div>
        </div>
      </div>
      <DialogFooter>
        <Button variant="outline" @click="open = false">{{ t('common.cancel') }}</Button>
        <Button :disabled="isSaving || !contact" @click="submit"><Loader2 v-if="isSaving" class="h-4 w-4 mr-1 animate-spin" />{{ t('crm.newDeal') }}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
