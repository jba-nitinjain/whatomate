<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { refDebounced } from '@vueuse/core'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { PageHeader, SearchInput, ErrorState, RefreshButton, DeleteConfirmDialog } from '@/components/shared'
import BoardColumn from '@/components/crm/BoardColumn.vue'
import CrmAnalyticsStrip from '@/components/crm/CrmAnalyticsStrip.vue'
import DealDialog from '@/components/crm/DealDialog.vue'
import NewDealDialog from '@/components/crm/NewDealDialog.vue'
import PipelineFormDialog from '@/components/crm/PipelineFormDialog.vue'
import StageEditorDialog from '@/components/crm/StageEditorDialog.vue'
import RulesSheet from '@/components/crm/RulesSheet.vue'
import { useCrmBoard } from '@/components/crm/useCrmBoard'
import { crmService } from '@/services/crm'
import { useAuthStore } from '@/stores/auth'
import { useOrganizationsStore } from '@/stores/organizations'
import { useViewRefresh } from '@/composables/useViewRefresh'
import { getErrorMessage } from '@/lib/api-utils'
import type { CRMBoardFilters, CRMDeal, CRMPipeline, CRMReplyState } from '@/types/crm'
import { SquareKanban, Plus, Settings2, MoreHorizontal, Workflow, UserCheck } from 'lucide-vue-next'

const PIPELINE_KEY = 'crm_selected_pipeline'
const ALL = '__all__'
const { t } = useI18n()
const authStore = useAuthStore()
const organizationsStore = useOrganizationsStore()
const canWrite = computed(() => authStore.hasPermission('crm', 'write'))
const canDelete = computed(() => authStore.hasPermission('crm', 'delete'))

const pipelines = ref<CRMPipeline[]>([])
const selectedId = ref(readStored())
const search = ref('')
const debouncedSearch = refDebounced(search, 350)
const replyFilter = ref<string>(ALL)
const mineOnly = ref(false)
const error = ref(false)
const isLoadingPipelines = ref(true)
const board = useCrmBoard(() => t('crm.moveFailed'))

const activeDeal = ref<CRMDeal | null>(null)
const dialogs = ref({ deal: false, newDeal: false, pipeline: false, stages: false, rules: false, deletePipeline: false })
const editingPipeline = ref<CRMPipeline | null>(null)
const isDeletingPipeline = ref(false)

const current = computed(() => pipelines.value.find(p => p.id === selectedId.value) ?? null)
const filters = computed<CRMBoardFilters>(() => ({
  search: debouncedSearch.value,
  reply_state: replyFilter.value === ALL ? undefined : (replyFilter.value as CRMReplyState),
  assigned_to: mineOnly.value ? 'me' : undefined,
}))

function readStored(): string {
  try { return localStorage.getItem(PIPELINE_KEY) || '' } catch { return '' }
}

async function fetchPipelines() {
  try {
    pipelines.value = await crmService.listPipelines()
    error.value = false
    if (!pipelines.value.some(p => p.id === selectedId.value)) {
      selectedId.value = (pipelines.value.find(p => p.is_default) ?? pipelines.value[0])?.id ?? ''
    }
  } catch (e) {
    error.value = true
    toast.error(getErrorMessage(e, t('common.loadErrorTitle')))
  } finally {
    isLoadingPipelines.value = false
  }
}

async function fetchBoard() {
  if (!selectedId.value) { board.reset(); return }
  try {
    await board.load(selectedId.value, filters.value)
  } catch (e) {
    toast.error(getErrorMessage(e, t('common.loadErrorTitle')))
  }
}

async function refreshAll() { await fetchPipelines(); await fetchBoard() }
const { isRefreshing, refreshNow } = useViewRefresh(refreshAll)

function openDeal(deal: CRMDeal) { activeDeal.value = deal; dialogs.value.deal = true }
function onDrop(stageId: string, dealId: string) {
  const stage = board.pipeline.value?.stages.find(s => s.id === stageId)
  if (stage && canWrite.value) board.moveDeal(dealId, stage)
}
function onPipelineSaved(p: CRMPipeline) {
  selectedId.value = p.id
  refreshAll()
}
function editPipeline() { editingPipeline.value = current.value; dialogs.value.pipeline = true }
function newPipeline() { editingPipeline.value = null; dialogs.value.pipeline = true }

async function deletePipeline() {
  if (!current.value) return
  isDeletingPipeline.value = true
  try {
    await crmService.deletePipeline(current.value.id)
    toast.success(t('crm.pipelineDeleted'))
    dialogs.value.deletePipeline = false
    selectedId.value = ''
    await refreshAll()
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.deletePipeline')))
  } finally {
    isDeletingPipeline.value = false
  }
}

watch(selectedId, id => {
  try { localStorage.setItem(PIPELINE_KEY, id) } catch { /* storage unavailable */ }
  fetchBoard()
})
watch(filters, fetchBoard)
watch(() => organizationsStore.selectedOrgId, () => { selectedId.value = ''; board.reset(); refreshAll() })
onMounted(refreshAll)
</script>

<template>
  <div class="flex flex-col h-full bg-[#0a0a0b] light:bg-gray-50">
    <PageHeader :title="t('crm.title')" :subtitle="t('crm.subtitle')" :icon="SquareKanban" icon-gradient="bg-gradient-to-br from-emerald-500 to-teal-600 shadow-emerald-500/20">
      <template #actions>
        <RefreshButton :refreshing="isRefreshing" :label="t('common.refresh')" @refresh="refreshNow(true)" />
        <Button v-if="canWrite" variant="outline" size="sm" @click="dialogs.rules = true"><Workflow class="h-4 w-4 mr-2" />{{ t('crm.rules') }}</Button>
        <Button v-if="canWrite && current" size="sm" @click="dialogs.newDeal = true"><Plus class="h-4 w-4 mr-2" />{{ t('crm.newDeal') }}</Button>
      </template>
    </PageHeader>

    <ErrorState v-if="error" :title="t('common.loadErrorTitle')" :retry-label="t('common.retry')" class="flex-1" @retry="refreshAll" />

    <div v-else-if="!isLoadingPipelines && pipelines.length === 0" class="flex-1 flex flex-col items-center justify-center gap-3 text-center p-6">
      <SquareKanban class="h-10 w-10 text-muted-foreground" />
      <h2 class="text-lg font-semibold">{{ t('crm.noPipelines') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('crm.noPipelinesDesc') }}</p>
      <Button v-if="canWrite" @click="newPipeline"><Plus class="h-4 w-4 mr-2" />{{ t('crm.createPipeline') }}</Button>
    </div>

    <div v-else class="flex-1 flex flex-col min-h-0 p-6 gap-4">
      <div class="flex flex-wrap items-center gap-2">
        <Select v-model="selectedId">
          <SelectTrigger class="w-56"><SelectValue /></SelectTrigger>
          <SelectContent><SelectItem v-for="p in pipelines" :key="p.id" :value="p.id">{{ p.name }}</SelectItem></SelectContent>
        </Select>
        <DropdownMenu v-if="canWrite || canDelete">
          <DropdownMenuTrigger as-child><Button variant="outline" size="icon" class="h-9 w-9"><MoreHorizontal class="h-4 w-4" /></Button></DropdownMenuTrigger>
          <DropdownMenuContent align="start">
            <DropdownMenuItem v-if="canWrite" @click="newPipeline"><Plus class="h-4 w-4 mr-2" />{{ t('crm.newPipeline') }}</DropdownMenuItem>
            <DropdownMenuItem v-if="canWrite && current" @click="editPipeline"><Settings2 class="h-4 w-4 mr-2" />{{ t('crm.editPipeline') }}</DropdownMenuItem>
            <DropdownMenuItem v-if="canWrite && current" @click="dialogs.stages = true"><SquareKanban class="h-4 w-4 mr-2" />{{ t('crm.editStages') }}</DropdownMenuItem>
            <DropdownMenuItem v-if="canDelete && current" class="text-destructive" @click="dialogs.deletePipeline = true">{{ t('crm.deletePipeline') }}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <SearchInput v-model="search" :placeholder="t('crm.search')" class="w-64" />
        <Select v-model="replyFilter">
          <SelectTrigger class="w-48"><SelectValue /></SelectTrigger>
          <SelectContent>
            <SelectItem :value="ALL">{{ t('crm.allReplyStates') }}</SelectItem>
            <SelectItem value="pending_staff_reply">{{ t('crm.waitingOnUs') }}</SelectItem>
            <SelectItem value="pending_customer_reply">{{ t('crm.waitingOnCustomer') }}</SelectItem>
          </SelectContent>
        </Select>
        <Button :variant="mineOnly ? 'default' : 'outline'" size="sm" @click="mineOnly = !mineOnly"><UserCheck class="h-4 w-4 mr-2" />{{ t('crm.assignedToMe') }}</Button>
      </div>

      <CrmAnalyticsStrip v-if="board.analytics.value && board.pipeline.value" :analytics="board.analytics.value" :pipeline="board.pipeline.value" />

      <div v-if="board.pipeline.value" class="flex-1 min-h-0 flex gap-3 overflow-x-auto pb-2" :class="{ 'opacity-60': board.isLoading.value }">
        <BoardColumn
          v-for="stage in board.pipeline.value.stages"
          :key="stage.id"
          :stage="stage"
          :deals="board.columns.value[stage.id] ?? []"
          :count="board.analytics.value?.count_by_stage[stage.id] ?? 0"
          :value="board.analytics.value?.value_by_stage[stage.id] ?? 0"
          :currency="board.pipeline.value.currency"
          :has-more="!!board.hasMore.value[stage.id]"
          :loading-more="!!board.loadingMore.value[stage.id]"
          :can-move="canWrite"
          @drop="onDrop(stage.id, $event)"
          @open="openDeal"
          @load-more="board.loadMore(stage.id, filters)"
        />
      </div>
    </div>

    <DealDialog v-model:open="dialogs.deal" :deal="activeDeal" :currency="current?.currency ?? 'INR'" :can-write="canWrite" :can-delete="canDelete" @updated="board.replaceDeal($event); fetchBoard()" @deleted="board.removeDeal($event); fetchBoard()" />
    <NewDealDialog v-model:open="dialogs.newDeal" :pipelines="pipelines" :pipeline-id="selectedId" @created="fetchBoard" />
    <PipelineFormDialog v-model:open="dialogs.pipeline" :pipeline="editingPipeline" @saved="onPipelineSaved" />
    <StageEditorDialog v-model:open="dialogs.stages" :pipeline="current" @saved="onPipelineSaved" />
    <RulesSheet v-model:open="dialogs.rules" :pipelines="pipelines" />
    <DeleteConfirmDialog v-model:open="dialogs.deletePipeline" :title="t('crm.deletePipeline')" :item-name="current?.name" :description="t('crm.deletePipelineWarning')" :is-submitting="isDeletingPipeline" @confirm="deletePipeline" />
  </div>
</template>
