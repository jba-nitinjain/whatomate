<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Badge } from '@/components/ui/badge'
import { formatDate } from '@/lib/utils'
import type { CRMDeal } from '@/types/crm'
import { formatMoney } from './crmUtils'
import { MessageCircle, Clock, Megaphone, User } from 'lucide-vue-next'

const props = defineProps<{ deal: CRMDeal; currency: string; draggable: boolean }>()
const emit = defineEmits<{ open: [deal: CRMDeal] }>()
const { t } = useI18n()

const waitingOnUs = computed(() => props.deal.status === 'open' && props.deal.reply_state === 'pending_staff_reply')
const lastActivity = computed(() => props.deal.last_message_at || props.deal.updated_at)

function onDragStart(e: DragEvent) {
  if (!e.dataTransfer) return
  e.dataTransfer.effectAllowed = 'move'
  e.dataTransfer.setData('text/crm-deal', props.deal.id)
}
</script>

<template>
  <button
    type="button"
    :draggable="draggable"
    class="w-full text-left rounded-lg border p-3 space-y-2 transition-colors bg-white/[0.04] border-white/[0.08] hover:border-white/20 light:bg-white light:border-gray-200 light:hover:border-gray-300"
    :class="{ 'cursor-grab active:cursor-grabbing': draggable, 'border-l-2 border-l-amber-500': waitingOnUs }"
    @dragstart="onDragStart"
    @click="emit('open', deal)"
  >
    <div class="flex items-start justify-between gap-2">
      <span class="text-sm font-medium leading-snug line-clamp-2">{{ deal.title }}</span>
      <span class="text-sm font-semibold whitespace-nowrap">{{ formatMoney(deal.value, currency) }}</span>
    </div>
    <div class="text-xs text-muted-foreground truncate">{{ deal.contact_name || deal.contact_phone }}</div>
    <div class="flex flex-wrap items-center gap-1.5">
      <Badge v-if="deal.status === 'open'" variant="outline" class="text-[10px] gap-1" :class="waitingOnUs ? 'text-amber-500 border-amber-500/40' : 'text-sky-500 border-sky-500/40'">
        <MessageCircle class="h-3 w-3" />
        {{ waitingOnUs ? t('crm.waitingOnUs') : t('crm.waitingOnCustomer') }}
      </Badge>
      <Badge v-if="deal.source === 'campaign' && deal.campaign_name" variant="outline" class="text-[10px] gap-1 max-w-[140px]">
        <Megaphone class="h-3 w-3 shrink-0" /><span class="truncate">{{ deal.campaign_name }}</span>
      </Badge>
    </div>
    <div class="flex items-center justify-between text-[11px] text-muted-foreground">
      <span class="flex items-center gap-1"><Clock class="h-3 w-3" />{{ formatDate(lastActivity) }}</span>
      <span v-if="deal.assigned_name" class="flex items-center gap-1 truncate max-w-[50%]"><User class="h-3 w-3 shrink-0" /><span class="truncate">{{ deal.assigned_name }}</span></span>
    </div>
  </button>
</template>
