<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { toast } from 'vue-sonner'
import { Upload, Trash2 } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { DEFAULT_LOGO, LOGO_TYPES, toLogoDataUrl } from '@/lib/org-logo'

// The organization logo, as a data URL ("" = none). Saved with the other
// general settings; the server re-validates type and size.
const logo = defineModel<string>({ default: '' })

const { t } = useI18n()
const fileInput = ref<HTMLInputElement | null>(null)

async function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    logo.value = await toLogoDataUrl(file)
  } catch (error) {
    const reason = error instanceof Error ? error.message : ''
    toast.error(reason === 'too-large' ? t('settings.logoTooLarge') : t('settings.logoUnsupported'))
  }
}
</script>

<template>
  <div class="space-y-2">
    <Label class="text-white/70 light:text-gray-700">{{ $t('settings.organizationLogo') }}</Label>
    <div class="flex items-center gap-4">
      <div class="h-14 w-14 rounded-lg border border-white/[0.08] light:border-gray-200 bg-white/[0.04] light:bg-gray-50 flex items-center justify-center overflow-hidden shrink-0">
        <img :src="logo || DEFAULT_LOGO" :alt="$t('settings.organizationLogo')" class="max-h-full max-w-full object-contain" />
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Button type="button" variant="outline" size="sm" @click="fileInput?.click()">
          <Upload class="h-4 w-4 mr-2" />
          {{ logo ? $t('settings.changeLogo') : $t('settings.uploadLogo') }}
        </Button>
        <Button v-if="logo" type="button" variant="ghost" size="sm" @click="logo = ''">
          <Trash2 class="h-4 w-4 mr-2" />
          {{ $t('settings.removeLogo') }}
        </Button>
        <input ref="fileInput" type="file" class="hidden" :accept="LOGO_TYPES.join(',')" @change="onFileChange" />
      </div>
    </div>
    <p class="text-xs text-white/40 light:text-gray-500">{{ $t('settings.organizationLogoDesc') }}</p>
  </div>
</template>
