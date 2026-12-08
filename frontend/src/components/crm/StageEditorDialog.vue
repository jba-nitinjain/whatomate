<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { crmService } from '@/services/crm'
import { getErrorMessage } from '@/lib/api-utils'
import type { CRMPipeline, CRMStageInput } from '@/types/crm'
import { STAGE_COLORS, stageDotClass } from './crmUtils'
import { ArrowUp, ArrowDown, Trash2, Plus, Loader2 } from 'lucide-vue-next'

type StageKind = 'open' | 'won' | 'lost'
interface Row extends CRMStageInput { key: string; kind: StageKind }

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ pipeline: CRMPipeline | null }>()
const emit = defineEmits<{ saved: [pipeline: CRMPipeline] }>()
const { t } = useI18n()

const rows = ref<Row[]>([])
const isSaving = ref(false)
let seq = 0

watch(open, isOpen => {
  if (!isOpen || !props.pipeline) return
  rows.value = props.pipeline.stages.map(s => ({
    key: s.id, id: s.id, name: s.name, color: s.color, is_won: s.is_won, is_lost: s.is_lost,
    kind: s.is_won ? 'won' : s.is_lost ? 'lost' : 'open',
  }))
})

function move(i: number, dir: -1 | 1) {
  const j = i + dir
  if (j < 0 || j >= rows.value.length) return
  const next = [...rows.value]
  ;[next[i], next[j]] = [next[j], next[i]]
  rows.value = next
}

function add() {
  rows.value = [...rows.value, { key: `new-${++seq}`, name: '', color: 'blue', is_won: false, is_lost: false, kind: 'open' }]
}

function setKind(row: Row, kind: StageKind) {
  // Only one won and one lost stage: taking the role moves it off the other row.
  if (kind !== 'open') rows.value.forEach(r => { if (r !== row && r.kind === kind) r.kind = 'open' })
  row.kind = kind
}

async function save() {
  if (!props.pipeline) return
  if (rows.value.some(r => !r.name.trim())) { toast.error(t('crm.nameRequired')); return }
  isSaving.value = true
  try {
    const stages: CRMStageInput[] = rows.value.map(r => ({
      id: r.id, name: r.name.trim(), color: r.color, is_won: r.kind === 'won', is_lost: r.kind === 'lost',
    }))
    const saved = await crmService.saveStages(props.pipeline.id, stages)
    emit('saved', saved)
    toast.success(t('crm.stagesSaved'))
    open.value = false
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.editStages')))
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>{{ t('crm.editStages') }}</DialogTitle>
        <DialogDescription>{{ t('crm.stagesDesc') }}</DialogDescription>
      </DialogHeader>
      <div class="space-y-2 max-h-[55vh] overflow-y-auto py-1">
        <div v-for="(row, i) in rows" :key="row.key" class="flex items-center gap-2">
          <div class="flex flex-col">
            <Button variant="ghost" size="icon" class="h-5 w-6" :aria-label="t('crm.moveUp')" :disabled="i === 0" @click="move(i, -1)"><ArrowUp class="h-3 w-3" /></Button>
            <Button variant="ghost" size="icon" class="h-5 w-6" :aria-label="t('crm.moveDown')" :disabled="i === rows.length - 1" @click="move(i, 1)"><ArrowDown class="h-3 w-3" /></Button>
          </div>
          <Input v-model="row.name" :placeholder="t('crm.stageName')" maxlength="80" class="flex-1" />
          <Select v-model="row.color">
            <SelectTrigger class="w-32" :aria-label="t('crm.color')"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem v-for="c in STAGE_COLORS" :key="c" :value="c">
                <span class="flex items-center gap-2"><span class="h-2.5 w-2.5 rounded-full" :class="stageDotClass(c)" />{{ c }}</span>
              </SelectItem>
            </SelectContent>
          </Select>
          <Select :model-value="row.kind" @update:model-value="setKind(row, $event as StageKind)">
            <SelectTrigger class="w-28"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value="open">{{ t('crm.open') }}</SelectItem>
              <SelectItem value="won">{{ t('crm.won') }}</SelectItem>
              <SelectItem value="lost">{{ t('crm.lost') }}</SelectItem>
            </SelectContent>
          </Select>
          <Button variant="ghost" size="icon" :aria-label="t('crm.removeStage')" :disabled="rows.length <= 1" @click="rows = rows.filter(r => r !== row)"><Trash2 class="h-4 w-4" /></Button>
        </div>
      </div>
      <Button variant="outline" size="sm" class="w-fit" :disabled="rows.length >= 30" @click="add"><Plus class="h-4 w-4 mr-1" />{{ t('crm.addStage') }}</Button>
      <DialogFooter>
        <Button variant="outline" @click="open = false">{{ t('common.cancel') }}</Button>
        <Button :disabled="isSaving" @click="save"><Loader2 v-if="isSaving" class="h-4 w-4 mr-1 animate-spin" />{{ t('common.save') }}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
