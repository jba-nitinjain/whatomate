<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { crmService } from '@/services/crm'
import { getErrorMessage } from '@/lib/api-utils'
import type { CRMCampaignRule, CRMPipeline } from '@/types/crm'
import { Trash2, Loader2, Save } from 'lucide-vue-next'

const props = defineProps<{
  rule: CRMCampaignRule
  pipelines: CRMPipeline[]
  isNew: boolean
  campaignOptions: { id: string; name: string }[]
}>()
const emit = defineEmits<{ saved: [rule: CRMCampaignRule]; removed: [] }>()
const { t } = useI18n()

const campaignId = ref('')
const pipelineId = ref('')
const stageId = ref('')
const enabled = ref(true)
const isBusy = ref(false)

watch(() => props.rule, r => {
  campaignId.value = r.campaign_id
  pipelineId.value = r.pipeline_id
  stageId.value = r.stage_id
  enabled.value = r.auto_create_deal
}, { immediate: true })

const openStages = computed(() => (props.pipelines.find(p => p.id === pipelineId.value)?.stages ?? []).filter(s => !s.is_won && !s.is_lost))
watch(openStages, stages => {
  if (!stages.some(s => s.id === stageId.value)) stageId.value = stages[0]?.id ?? ''
})
const dirty = computed(() => props.isNew || campaignId.value !== props.rule.campaign_id || pipelineId.value !== props.rule.pipeline_id
  || stageId.value !== props.rule.stage_id || enabled.value !== props.rule.auto_create_deal)

async function save() {
  if (!stageId.value) return
  isBusy.value = true
  try {
    const saved = await crmService.saveRule({
      campaign_id: campaignId.value, auto_create_deal: enabled.value, pipeline_id: pipelineId.value, stage_id: stageId.value,
    })
    emit('saved', saved)
    toast.success(t('crm.rulesSaved'))
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.campaignRules')))
  } finally {
    isBusy.value = false
  }
}

async function remove() {
  if (props.isNew) { emit('removed'); return }
  isBusy.value = true
  try {
    await crmService.deleteRule(props.rule.campaign_id)
    emit('removed')
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.campaignRules')))
  } finally {
    isBusy.value = false
  }
}
</script>

<template>
  <div class="rounded-lg border p-3 space-y-3 border-white/[0.08] light:border-gray-200">
    <div class="flex items-center gap-2">
      <Select v-if="isNew" v-model="campaignId">
        <SelectTrigger class="flex-1" :aria-label="t('crm.campaign')"><SelectValue /></SelectTrigger>
        <SelectContent><SelectItem v-for="c in campaignOptions" :key="c.id" :value="c.id">{{ c.name }}</SelectItem></SelectContent>
      </Select>
      <span v-else class="flex-1 text-sm font-medium truncate">{{ rule.campaign_name }}</span>
      <Switch :checked="enabled" :aria-label="t('crm.enabled')" @update:checked="enabled = $event" />
    </div>
    <div class="flex items-center gap-2">
      <Select v-model="pipelineId">
        <SelectTrigger class="flex-1"><SelectValue /></SelectTrigger>
        <SelectContent><SelectItem v-for="p in pipelines" :key="p.id" :value="p.id">{{ p.name }}</SelectItem></SelectContent>
      </Select>
      <Select v-model="stageId">
        <SelectTrigger class="flex-1" :aria-label="t('crm.stage')"><SelectValue /></SelectTrigger>
        <SelectContent><SelectItem v-for="s in openStages" :key="s.id" :value="s.id">{{ s.name }}</SelectItem></SelectContent>
      </Select>
      <Button v-if="dirty" size="icon" variant="outline" :disabled="isBusy || !stageId" :aria-label="t('common.save')" @click="save">
        <Loader2 v-if="isBusy" class="h-4 w-4 animate-spin" /><Save v-else class="h-4 w-4" />
      </Button>
      <Button size="icon" variant="ghost" :disabled="isBusy" :aria-label="t('common.delete')" @click="remove"><Trash2 class="h-4 w-4" /></Button>
    </div>
  </div>
</template>
