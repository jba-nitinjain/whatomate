<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { crmService } from '@/services/crm'
import { getErrorMessage } from '@/lib/api-utils'
import type { CRMPipeline } from '@/types/crm'
import { Loader2 } from 'lucide-vue-next'

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ pipeline: CRMPipeline | null }>()
const emit = defineEmits<{ saved: [pipeline: CRMPipeline] }>()
const { t } = useI18n()

const name = ref('')
const currency = ref('INR')
const isDefault = ref(false)
const isSaving = ref(false)

watch(open, isOpen => {
  if (!isOpen) return
  name.value = props.pipeline?.name ?? ''
  currency.value = props.pipeline?.currency ?? 'INR'
  isDefault.value = props.pipeline?.is_default ?? false
})

async function submit() {
  if (!name.value.trim()) { toast.error(t('crm.nameRequired')); return }
  const code = currency.value.trim().toUpperCase()
  isSaving.value = true
  try {
    const body = { name: name.value.trim(), currency: code || 'INR', is_default: isDefault.value }
    const saved = props.pipeline
      ? await crmService.updatePipeline(props.pipeline.id, body)
      : await crmService.createPipeline(body)
    emit('saved', saved)
    toast.success(t('crm.pipelineSaved'))
    open.value = false
  } catch (e) {
    toast.error(getErrorMessage(e, t('crm.pipelineSaved')))
  } finally {
    isSaving.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-md">
      <DialogHeader><DialogTitle>{{ pipeline ? t('crm.editPipeline') : t('crm.newPipeline') }}</DialogTitle></DialogHeader>
      <form class="grid gap-4 py-2" @submit.prevent="submit">
        <div class="grid gap-2">
          <Label for="pipeline-name">{{ t('crm.pipelineName') }}</Label>
          <Input id="pipeline-name" v-model="name" maxlength="120" autofocus />
        </div>
        <div class="grid gap-2">
          <Label for="pipeline-currency">{{ t('crm.currency') }}</Label>
          <Input id="pipeline-currency" v-model="currency" maxlength="3" class="w-24 uppercase" />
        </div>
        <div class="flex items-center justify-between gap-4">
          <Label for="pipeline-default" class="font-normal">{{ t('crm.makeDefault') }}</Label>
          <Switch id="pipeline-default" :checked="isDefault" :disabled="pipeline?.is_default" @update:checked="isDefault = $event" />
        </div>
      </form>
      <DialogFooter>
        <Button variant="outline" @click="open = false">{{ t('common.cancel') }}</Button>
        <Button :disabled="isSaving" @click="submit"><Loader2 v-if="isSaving" class="h-4 w-4 mr-1 animate-spin" />{{ t('common.save') }}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
