<script setup lang="ts">
import { useRouter } from 'vue-router'

export interface CRMDeal {
  id: number
  pipeline_id: number
  stage_id: number
  contact_id: string
  title: string
  value: number
  status: string
  reply_state: 'pending_staff_reply' | 'pending_customer_reply' | string
  source: 'campaign' | 'organic' | 'manual' | string
  last_message_at?: string
  contact_name?: string
  contact_phone?: string
}

const props = defineProps<{
  deal: CRMDeal
  currency?: string
}>()

const router = useRouter()

function openChat() {
  router.push({ path: '/chat', query: { c: props.deal.contact_id } })
}
</script>

<template>
  <div
    class="rounded-lg border border-gray-200 bg-white p-3 shadow-sm hover:border-blue-400 cursor-pointer transition-colors"
    draggable="true"
    @click="openChat"
  >
    <div class="flex items-start justify-between gap-2">
      <div class="font-medium text-sm text-gray-900 truncate">
        {{ deal.contact_name || deal.title }}
      </div>
      <span
        class="shrink-0 rounded px-1.5 py-0.5 text-[10px] font-medium uppercase"
        :class="deal.source === 'campaign' ? 'bg-purple-100 text-purple-700' : 'bg-gray-100 text-gray-700'"
      >
        {{ deal.source }}
      </span>
    </div>
    <div v-if="deal.contact_phone" class="mt-0.5 text-xs text-gray-500">
      {{ deal.contact_phone }}
    </div>
    <div class="mt-2 flex items-center justify-between gap-2">
      <span class="text-xs font-semibold text-gray-800">
        {{ currency || 'INR' }} {{ Number(deal.value || 0).toLocaleString() }}
      </span>
      <span
        class="rounded-full px-2 py-0.5 text-[11px] font-medium"
        :class="
          deal.reply_state === 'pending_staff_reply'
            ? 'bg-amber-100 text-amber-800'
            : 'bg-emerald-100 text-emerald-800'
        "
      >
        {{ deal.reply_state === 'pending_staff_reply' ? 'Pending Staff' : 'Pending Customer' }}
      </span>
    </div>
  </div>
</template>
