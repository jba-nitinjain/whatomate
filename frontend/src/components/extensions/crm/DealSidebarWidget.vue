<script setup lang="ts">
import { ref, watch } from 'vue'
import api from '@/services/api'

interface DealItem {
  id: number
  pipeline_id: number
  stage_id: number
  title: string
  value: number
  status: string
  reply_state: string
}

interface PipelineOption {
  id: number
  name: string
}

const props = defineProps<{
  contactId: string
}>()

const deals = ref<DealItem[]>([])
const pipelines = ref<PipelineOption[]>([])
const loading = ref(false)
const creating = ref(false)

async function load() {
  if (!props.contactId) return
  loading.value = true
  try {
    const [dRes, pRes] = await Promise.all([
      api.get(`/ext/crm/contacts/${props.contactId}/deals`),
      api.get('/ext/crm/pipelines'),
    ])
    deals.value = dRes.data?.data ?? dRes.data ?? []
    pipelines.value = pRes.data?.data ?? pRes.data ?? []
  } catch {
    deals.value = []
  } finally {
    loading.value = false
  }
}

async function addToCRM() {
  if (!pipelines.value.length || !props.contactId) return
  creating.value = true
  try {
    const p = pipelines.value[0]
    const bRes = await api.get(`/ext/crm/pipelines/${p.id}/board`)
    const stages = bRes.data?.data?.stages ?? bRes.data?.stages ?? []
    if (!stages.length) return
    await api.post('/ext/crm/deals', {
      pipeline_id: p.id,
      stage_id: stages[0].id,
      contact_id: props.contactId,
      source: 'manual',
    })
    await load()
  } finally {
    creating.value = false
  }
}

watch(() => props.contactId, load, { immediate: true })
</script>

<template>
  <div class="border-t border-gray-200 pt-3 mt-3">
    <div class="flex items-center justify-between mb-2">
      <span class="text-xs font-semibold uppercase tracking-wide text-gray-500">CRM Deals</span>
      <button
        v-if="!loading && deals.length === 0 && pipelines.length > 0"
        type="button"
        class="text-xs font-medium text-blue-600 hover:underline disabled:opacity-50"
        :disabled="creating"
        @click="addToCRM"
      >
        {{ creating ? 'Adding...' : '+ Add to CRM' }}
      </button>
    </div>
    <div v-if="loading" class="text-xs text-gray-400">Loading deals...</div>
    <div v-else-if="deals.length === 0" class="text-xs text-gray-400">No deals yet</div>
    <div v-else class="space-y-2">
      <div
        v-for="d in deals"
        :key="d.id"
        class="rounded border border-gray-200 bg-gray-50 p-2 text-xs"
      >
        <div class="flex items-center justify-between font-medium text-gray-800">
          <span class="truncate">{{ d.title }}</span>
          <span class="uppercase text-[10px] text-gray-500">{{ d.status }}</span>
        </div>
        <div class="mt-1 flex items-center justify-between text-gray-600">
          <span>Value: {{ Number(d.value || 0).toLocaleString() }}</span>
          <span>{{ d.reply_state === 'pending_staff_reply' ? 'Pending Staff' : 'Pending Customer' }}</span>
        </div>
      </div>
    </div>
  </div>
</template>
