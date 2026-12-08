<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { campaignsService } from '@/services/api'
import { crmService } from '@/services/crm'
import { getErrorMessage } from '@/lib/api-utils'
import { useAuthStore } from '@/stores/auth'
import type { CRMCampaignRule, CRMPipeline, CRMSettings } from '@/types/crm'
import CampaignRuleRow from './CampaignRuleRow.vue'
import { Plus, Loader2 } from 'lucide-vue-next'

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ pipelines: CRMPipeline[] }>()
const { t } = useI18n()
const authStore = useAuthStore()

const DEFAULT_PIPELINE = '__default__'
const settings = ref<CRMSettings>({ organic_tracking_enabled: false, organic_pipeline_id: null })
const rules = ref<CRMCampaignRule[]>([])
const campaigns = ref<{ id: string; name: string }[]>([])
const isLoading = ref(false)
const isSavingSettings = ref(false)
const canListCampaigns = computed(() => authStore.hasPermission('campaigns', 'read'))
const unusedCampaigns = computed(() => campaigns.value.filter(c => !rules.value.some(r => r.campaign_id === c.id)))
// Rows not yet saved, plus a stable key per row object (campaign can change on a new row).
const newRules = new WeakSet<CRMCampaignRule>()
const rowKeys = new WeakMap<CRMCampaignRule, number>()
let keySeq = 0
function rowKey(rule: CRMCampaignRule): number {
  if (!rowKeys.has(rule)) rowKeys.set(rule, ++keySeq)
  return rowKeys.get(rule)!
}
function optionsFor(rule: CRMCampaignRule) {
  return campaigns.value.filter(c => c.id === rule.campaign_id || !rules.value.some(r => r.campaign_id === c.id))
}

const organicPipeline = computed({
  get: () => settings.value.organic_pipeline_id ?? DEFAULT_PIPELINE,
  set: v => { settings.value = { ...settings.value, organic_pipeline_id: v === DEFAULT_PIPELINE ? null : v } },
})

watch(open, async isOpen => {
  if (!isOpen) return
  isLoading.value = true
  try {
    const [s, r] = await Promise.all([crmService.getSettings(), crmService.listRules()])
    settings.value = s
    rules.value = r
    if (canListCampaigns.value) {
      const res = await campaignsService.list({ limit: 200 })
      const data = (res.data as any).data ?? res.data
      campaigns.value = (data.campaigns ?? []).map((c: any) => ({ id: c.id, name: c.name }))
    }
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.rules')))
  } finally {
    isLoading.value = false
  }
})

async function saveSettings() {
  isSavingSettings.value = true
  try {
    settings.value = await crmService.saveSettings(settings.value)
    toast.success(t('crm.rulesSaved'))
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.rules')))
  } finally {
    isSavingSettings.value = false
  }
}

function addRule() {
  const campaign = unusedCampaigns.value[0]
  const pipeline = props.pipelines.find(p => p.is_default) ?? props.pipelines[0]
  const stage = pipeline?.stages.find(s => !s.is_won && !s.is_lost)
  if (!campaign || !pipeline || !stage) return
  const rule: CRMCampaignRule = {
    campaign_id: campaign.id, campaign_name: campaign.name, campaign_status: '',
    auto_create_deal: true, pipeline_id: pipeline.id, stage_id: stage.id,
  }
  newRules.add(rule)
  rules.value = [...rules.value, rule]
}

function onRuleSaved(old: CRMCampaignRule, saved: CRMCampaignRule) {
  rowKeys.set(saved, rowKey(old))
  rules.value = rules.value.map(r => (r === old ? saved : r))
}

function onRuleRemoved(rule: CRMCampaignRule) {
  rules.value = rules.value.filter(r => r !== rule)
}
</script>

<template>
  <Sheet v-model:open="open">
    <SheetContent class="w-full sm:max-w-xl overflow-y-auto">
      <SheetHeader>
        <SheetTitle>{{ t('crm.rules') }}</SheetTitle>
        <SheetDescription>{{ t('crm.rulesDesc') }}</SheetDescription>
      </SheetHeader>

      <div v-if="isLoading" class="flex justify-center py-10"><Loader2 class="h-5 w-5 animate-spin" /></div>
      <div v-else class="space-y-8 py-6 px-1">
        <section class="space-y-4">
          <div class="flex items-start justify-between gap-4">
            <div>
              <Label class="text-sm font-medium">{{ t('crm.organicTracking') }}</Label>
              <p class="text-xs text-muted-foreground mt-1">{{ t('crm.organicTrackingDesc') }}</p>
            </div>
            <Switch :checked="settings.organic_tracking_enabled" @update:checked="settings = { ...settings, organic_tracking_enabled: $event }" />
          </div>
          <div class="grid gap-2">
            <Label>{{ t('crm.organicPipeline') }}</Label>
            <Select v-model="organicPipeline" :disabled="!settings.organic_tracking_enabled">
              <SelectTrigger><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem :value="DEFAULT_PIPELINE">{{ t('crm.defaultPipeline') }}</SelectItem>
                <SelectItem v-for="p in pipelines" :key="p.id" :value="p.id">{{ p.name }}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <Button size="sm" :disabled="isSavingSettings" @click="saveSettings">
            <Loader2 v-if="isSavingSettings" class="h-4 w-4 mr-1 animate-spin" />{{ t('common.save') }}
          </Button>
        </section>

        <section class="space-y-3">
          <div>
            <h3 class="text-sm font-medium">{{ t('crm.campaignRules') }}</h3>
            <p class="text-xs text-muted-foreground mt-1">{{ t('crm.campaignRulesDesc') }}</p>
          </div>
          <p v-if="rules.length === 0" class="text-xs text-muted-foreground">{{ t('crm.noRules') }}</p>
          <CampaignRuleRow
            v-for="rule in rules"
            :key="rowKey(rule)"
            :rule="rule"
            :pipelines="pipelines"
            :is-new="newRules.has(rule)"
            :campaign-options="optionsFor(rule)"
            @saved="onRuleSaved(rule, $event)"
            @removed="onRuleRemoved(rule)"
          />
          <p v-if="!canListCampaigns" class="text-xs text-muted-foreground">{{ t('crm.campaignsUnavailable') }}</p>
          <Button v-else variant="outline" size="sm" :disabled="unusedCampaigns.length === 0 || pipelines.length === 0" @click="addRule">
            <Plus class="h-4 w-4 mr-1" />{{ t('crm.addRule') }}
          </Button>
        </section>
      </div>
    </SheetContent>
  </Sheet>
</template>
