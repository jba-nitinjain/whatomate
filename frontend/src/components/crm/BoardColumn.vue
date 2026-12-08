<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@/components/ui/button'
import type { CRMDeal, CRMStage } from '@/types/crm'
import DealCard from './DealCard.vue'
import { formatMoney, stageDotClass } from './crmUtils'
import { Loader2 } from 'lucide-vue-next'

defineProps<{
  stage: CRMStage
  deals: CRMDeal[]
  count: number
  value: number
  currency: string
  hasMore: boolean
  loadingMore: boolean
  canMove: boolean
}>()
const emit = defineEmits<{ drop: [dealId: string]; open: [deal: CRMDeal]; loadMore: [] }>()

const isOver = ref(false)

function onDragOver(e: DragEvent) {
  if (!e.dataTransfer?.types.includes('text/crm-deal')) return
  e.preventDefault()
  e.dataTransfer.dropEffect = 'move'
  isOver.value = true
}

function onDrop(e: DragEvent) {
  isOver.value = false
  const id = e.dataTransfer?.getData('text/crm-deal')
  if (id) emit('drop', id)
}
</script>

<template>
  <div
    class="flex flex-col w-72 shrink-0 rounded-xl border transition-colors bg-white/[0.02] border-white/[0.06] light:bg-gray-100/70 light:border-gray-200"
    :class="{ 'ring-2 ring-primary/50': isOver }"
    @dragover="onDragOver"
    @dragleave="isOver = false"
    @drop="onDrop"
  >
    <div class="px-3 py-2.5 border-b border-white/[0.06] light:border-gray-200">
      <div class="flex items-center gap-2">
        <span class="h-2.5 w-2.5 rounded-full" :class="stageDotClass(stage.color)" />
        <span class="text-sm font-semibold truncate">{{ stage.name }}</span>
        <span class="ml-auto text-xs text-muted-foreground">{{ count }}</span>
      </div>
      <div class="text-xs text-muted-foreground mt-0.5">{{ formatMoney(value, currency) }}</div>
    </div>
    <div class="flex-1 overflow-y-auto p-2 space-y-2 min-h-[120px]">
      <DealCard v-for="deal in deals" :key="deal.id" :deal="deal" :currency="currency" :draggable="canMove" @open="emit('open', $event)" />
      <p v-if="deals.length === 0" class="text-xs text-center text-muted-foreground py-6">{{ $t('crm.emptyColumn') }}</p>
      <Button v-if="hasMore" variant="ghost" size="sm" class="w-full" :disabled="loadingMore" @click="emit('loadMore')">
        <Loader2 v-if="loadingMore" class="h-4 w-4 mr-2 animate-spin" />
        {{ $t('crm.loadMore') }}
      </Button>
    </div>
  </div>
</template>
