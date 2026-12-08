<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { crmService } from '@/services/crm'
import { useAuthStore } from '@/stores/auth'
import type { CRMDeal, CRMPipeline } from '@/types/crm'
import DealDialog from './DealDialog.vue'
import NewDealDialog from './NewDealDialog.vue'
import { formatMoney } from './crmUtils'
import { Plus, Loader2, SquareKanban } from 'lucide-vue-next'

const props = defineProps<{ contactId: string; contactName: string; contactPhone: string }>()
const authStore = useAuthStore()

const canRead = computed(() => authStore.hasPermission('crm', 'read') || authStore.hasPermission('chat', 'read'))
const canWrite = computed(() => authStore.hasPermission('crm', 'write'))
const canDelete = computed(() => authStore.hasPermission('crm', 'delete'))

const deals = ref<CRMDeal[]>([])
const pipelines = ref<CRMPipeline[]>([])
const isLoading = ref(false)
const hidden = ref(false)
const activeDeal = ref<CRMDeal | null>(null)
const isDealOpen = ref(false)
const isNewOpen = ref(false)
let seq = 0

const currencyFor = (deal: CRMDeal) => pipelines.value.find(p => p.id === deal.pipeline_id)?.currency ?? 'INR'
const pipelineName = (deal: CRMDeal) => pipelines.value.find(p => p.id === deal.pipeline_id)?.name ?? ''
const preset = computed(() => ({ id: props.contactId, name: props.contactName || props.contactPhone, phone: props.contactPhone }))

async function load() {
  if (!canRead.value || !props.contactId) { hidden.value = true; return }
  const mine = ++seq
  isLoading.value = true
  try {
    const [d, p] = await Promise.all([crmService.contactDeals(props.contactId), crmService.listPipelines()])
    if (mine !== seq) return
    deals.value = d
    pipelines.value = p
    hidden.value = false
  } catch {
    // No CRM access (or CRM unavailable): keep the panel out of the way.
    if (mine === seq) hidden.value = true
  } finally {
    if (mine === seq) isLoading.value = false
  }
}

function open(deal: CRMDeal) { activeDeal.value = deal; isDealOpen.value = true }

watch(() => props.contactId, load, { immediate: true })
</script>

<template>
  <div v-if="!hidden && (deals.length > 0 || pipelines.length > 0 || isLoading)" class="space-y-2">
    <div class="flex items-center justify-between">
      <h4 class="text-sm font-medium flex items-center gap-1.5"><SquareKanban class="h-4 w-4" />{{ $t('crm.dealsPanel') }}</h4>
      <Button v-if="canWrite && pipelines.length > 0" variant="ghost" size="sm" class="h-7 px-2 text-xs" @click="isNewOpen = true">
        <Plus class="h-3.5 w-3.5 mr-1" />{{ $t('crm.addToPipeline') }}
      </Button>
    </div>
    <div v-if="isLoading" class="flex justify-center py-2"><Loader2 class="h-4 w-4 animate-spin text-muted-foreground" /></div>
    <p v-else-if="deals.length === 0" class="text-sm text-muted-foreground">{{ $t('crm.noDeals') }}</p>
    <template v-else>
    <button
      v-for="deal in deals"
      :key="deal.id"
      type="button"
      class="w-full text-left rounded-md border px-3 py-2 text-sm hover:bg-muted/50 transition-colors"
      @click="open(deal)"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="font-medium truncate">{{ deal.title }}</span>
        <span class="whitespace-nowrap">{{ formatMoney(deal.value, currencyFor(deal)) }}</span>
      </div>
      <div class="flex items-center gap-1.5 mt-1 text-xs text-muted-foreground">
        <span class="truncate">{{ pipelineName(deal) }} · {{ deal.stage_name }}</span>
        <Badge v-if="deal.status !== 'open'" variant="outline" class="text-[10px] ml-auto">{{ $t(`crm.status.${deal.status}`) }}</Badge>
      </div>
    </button>
    </template>

    <DealDialog v-model:open="isDealOpen" :deal="activeDeal" :currency="activeDeal ? currencyFor(activeDeal) : 'INR'" :can-write="canWrite" :can-delete="canDelete" @updated="load" @deleted="load" />
    <NewDealDialog v-if="canWrite" v-model:open="isNewOpen" :pipelines="pipelines" :preset-contact="preset" @created="load" />
  </div>
</template>
