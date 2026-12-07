<script setup lang="ts">
import { onMounted, ref } from 'vue'
import api from '@/services/api'
import DealCard, { type CRMDeal } from '@/components/extensions/crm/DealCard.vue'

interface Pipeline {
  id: number
  name: string
  currency: string
  is_default: boolean
}

interface Stage {
  id: number
  name: string
  color: string
  position: number
  is_won: boolean
  is_lost: boolean
}

const pipelines = ref<Pipeline[]>([])
const selectedPipelineId = ref<number | null>(null)
const stages = ref<Stage[]>([])
const dealsByStage = ref<Record<number, CRMDeal[]>>({})
const analytics = ref<{ total_value: number; count_by_stage: Record<number, number>; won_rate: number }>({
  total_value: 0,
  count_by_stage: {},
  won_rate: 0,
})
const replyFilter = ref('')
const searchQuery = ref('')
const loading = ref(false)
const showRules = ref(false)
const organicTracking = ref(false)
const draggedDeal = ref<CRMDeal | null>(null)

async function loadPipelines() {
  const res = await api.get('/ext/crm/pipelines')
  pipelines.value = res.data?.data ?? res.data ?? []
  if (pipelines.value.length > 0 && !selectedPipelineId.value) {
    selectedPipelineId.value = pipelines.value[0].id
    await loadBoard()
  }
}

async function createDefaultPipeline() {
  const res = await api.post('/ext/crm/pipelines', { name: 'Sales Pipeline', currency: 'INR', is_default: true })
  const created = res.data?.data ?? res.data
  await loadPipelines()
  if (created?.id) {
    selectedPipelineId.value = created.id
    await loadBoard()
  }
}

async function loadBoard() {
  if (!selectedPipelineId.value) return
  loading.value = true
  try {
    const res = await api.get(`/ext/crm/pipelines/${selectedPipelineId.value}/board`, {
      params: { reply_state: replyFilter.value || undefined, search: searchQuery.value || undefined },
    })
    const payload = res.data?.data ?? res.data
    stages.value = payload.stages ?? []
    dealsByStage.value = payload.deals_by_stage ?? {}
    analytics.value = payload.analytics ?? { total_value: 0, count_by_stage: {}, won_rate: 0 }
  } finally {
    loading.value = false
  }
}

async function loadMoreStage(stageId: number) {
  if (!selectedPipelineId.value) return
  const current = dealsByStage.value[stageId] ?? []
  const res = await api.get(`/ext/crm/pipelines/${selectedPipelineId.value}/stages/${stageId}/deals`, {
    params: { offset: current.length, limit: 50 },
  })
  const more: CRMDeal[] = res.data?.data ?? res.data ?? []
  dealsByStage.value[stageId] = [...current, ...more]
}

async function onDropStage(targetStageId: number) {
  const deal = draggedDeal.value
  draggedDeal.value = null
  if (!deal || deal.stage_id === targetStageId) return
  const prevStageId = deal.stage_id
  dealsByStage.value[prevStageId] = (dealsByStage.value[prevStageId] ?? []).filter((d) => d.id !== deal.id)
  dealsByStage.value[targetStageId] = [{ ...deal, stage_id: targetStageId }, ...(dealsByStage.value[targetStageId] ?? [])]
  try {
    await api.patch(`/ext/crm/deals/${deal.id}/move`, { stage_id: targetStageId, position: 0 })
    await loadBoard()
  } catch {
    await loadBoard()
  }
}

async function openRules() {
  showRules.value = true
  const res = await api.get('/ext/crm/settings')
  const s = res.data?.data ?? res.data
  organicTracking.value = Boolean(s?.organic_tracking_enabled)
}

async function saveRules() {
  await api.put('/ext/crm/settings', { organic_tracking_enabled: organicTracking.value })
  showRules.value = false
}

onMounted(loadPipelines)
</script>

<template>
  <div class="p-6 space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-3">
        <h1 class="text-xl font-semibold text-gray-900">CRM Pipelines</h1>
        <select
          v-if="pipelines.length"
          v-model="selectedPipelineId"
          class="rounded border border-gray-300 px-2.5 py-1.5 text-sm"
          @change="loadBoard"
        >
          <option v-for="p in pipelines" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <button
          v-else
          type="button"
          class="rounded bg-blue-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-blue-700"
          @click="createDefaultPipeline"
        >
          + Create Sales Pipeline
        </button>
      </div>
      <div class="flex items-center gap-2">
        <input
          v-model="searchQuery"
          type="text"
          placeholder="Search deals..."
          class="rounded border border-gray-300 px-2.5 py-1.5 text-sm"
          @keyup.enter="loadBoard"
        />
        <select v-model="replyFilter" class="rounded border border-gray-300 px-2.5 py-1.5 text-sm" @change="loadBoard">
          <option value="">All Reply States</option>
          <option value="pending_staff_reply">Pending Staff Reply</option>
          <option value="pending_customer_reply">Pending Customer Reply</option>
        </select>
        <button
          type="button"
          class="rounded border border-gray-300 px-3 py-1.5 text-sm text-gray-700 hover:bg-gray-50"
          @click="openRules"
        >
          Rules
        </button>
      </div>
    </div>

    <div class="grid grid-cols-3 gap-4 rounded-lg border border-gray-200 bg-white p-4 text-sm">
      <div>
        <div class="text-xs text-gray-500">Open Pipeline Value</div>
        <div class="text-lg font-semibold text-gray-900">{{ Number(analytics.total_value || 0).toLocaleString() }}</div>
      </div>
      <div>
        <div class="text-xs text-gray-500">Won Rate</div>
        <div class="text-lg font-semibold text-gray-900">{{ Number(analytics.won_rate || 0).toFixed(1) }}%</div>
      </div>
      <div>
        <div class="text-xs text-gray-500">Stages</div>
        <div class="text-lg font-semibold text-gray-900">{{ stages.length }}</div>
      </div>
    </div>

    <div v-if="loading" class="text-sm text-gray-500">Loading board...</div>
    <div v-else class="flex gap-4 overflow-x-auto pb-4">
      <div
        v-for="st in stages"
        :key="st.id"
        class="w-72 shrink-0 rounded-lg border border-gray-200 bg-gray-50 p-3"
        @dragover.prevent
        @drop="onDropStage(st.id)"
      >
        <div class="mb-3 flex items-center justify-between">
          <span class="font-medium text-sm text-gray-800">{{ st.name }}</span>
          <span class="rounded-full bg-gray-200 px-2 py-0.5 text-xs text-gray-700">
            {{ analytics.count_by_stage[st.id] ?? (dealsByStage[st.id]?.length || 0) }}
          </span>
        </div>
        <div class="space-y-2">
          <DealCard
            v-for="d in dealsByStage[st.id] || []"
            :key="d.id"
            :deal="d"
            @dragstart="draggedDeal = d"
          />
        </div>
        <button
          v-if="(dealsByStage[st.id]?.length || 0) >= 50"
          type="button"
          class="mt-3 w-full rounded border border-gray-300 bg-white py-1 text-xs text-gray-600 hover:bg-gray-100"
          @click="loadMoreStage(st.id)"
        >
          Load more
        </button>
      </div>
    </div>

    <div v-if="showRules" class="fixed inset-0 z-50 flex justify-end bg-black/30">
      <div class="w-96 bg-white p-6 shadow-xl space-y-4">
        <div class="flex items-center justify-between">
          <h2 class="text-base font-semibold">CRM &amp; Campaign Rules</h2>
          <button type="button" class="text-sm text-gray-500" @click="showRules = false">Close</button>
        </div>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="organicTracking" type="checkbox" />
          <span>Auto-create deal for organic inbound chats</span>
        </label>
        <button
          type="button"
          class="rounded bg-blue-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-blue-700"
          @click="saveRules"
        >
          Save Rules
        </button>
      </div>
    </div>
  </div>
</template>
