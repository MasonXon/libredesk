<template>
  <div class="flex items-center justify-center gap-3">
    <div class="h-px w-24 bg-border"></div>
    <span class="font-mono text-xs text-muted-foreground">{{ label }}</span>
    <div class="h-px w-24 bg-border"></div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { isToday, isYesterday, format } from 'date-fns'
import { enUS, zhCN } from 'date-fns/locale'

const DATE_LOCALES = { en: enUS, 'en-US': enUS, zh: zhCN, 'zh-CN': zhCN }

const props = defineProps({
  date: {
    type: [String, Date],
    required: true
  }
})

const { t, locale } = useI18n()

const dateLocale = computed(() => DATE_LOCALES[locale.value] || enUS)

const label = computed(() => {
  const date = new Date(props.date)
  if (isToday(date)) return t('globals.terms.today')
  if (isYesterday(date)) return t('globals.terms.yesterday')
  return format(date, 'PPP', { locale: dateLocale.value })
})
</script>
