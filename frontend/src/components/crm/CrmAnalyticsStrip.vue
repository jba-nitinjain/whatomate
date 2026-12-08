<script setup lang="ts">
import { computed } from 'vue'
import type { CRMAnalytics, CRMPipeline } from '@/types/crm'
import { formatMoney } from './crmUtils'

const props = defineProps<{ analytics: CRMAnalytics; pipeline: CRMPipeline }>()

const openDeals = computed(() => props.pipeline.stages
  .filter(s => !s.is_won && !s.is_lost)
  .reduce((sum, s) => sum + (props.analytics.count_by_stage[s.id] ?? 0), 0))

const tiles = computed(() => [
  { key: 'openValue', value: formatMoney(props.analytics.open_value, props.pipeline.currency) },
  { key: 'openDeals', value: String(openDeals.value) },
  { key: 'waitingOnUs', value: String(props.analytics.pending_staff_reply), warn: props.analytics.pending_staff_reply > 0 },
  { key: 'wonRate', value: `${Math.round(props.analytics.won_rate || 0)}%` },
])
</script>

<template>
  <div class="grid grid-cols-2 md:grid-cols-4 gap-3">
    <div
      v-for="tile in tiles"
      :key="tile.key"
      class="rounded-xl border px-4 py-3 bg-white/[0.03] border-white/[0.08] light:bg-white light:border-gray-200"
    >
      <div class="text-xs text-muted-foreground">{{ $t(`crm.${tile.key}`) }}</div>
      <div class="text-xl font-semibold mt-1" :class="{ 'text-amber-500': tile.warn }">{{ tile.value }}</div>
    </div>
  </div>
</template>
