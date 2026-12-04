<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check, Copy, ExternalLink, Mail, Rss } from 'lucide-vue-next'
import type { ServiceLog } from '../types'

const props = defineProps<{
  open: boolean
  services: ServiceLog[]
  submitting: boolean
  successMessage: string
  isDark: boolean
  t: (key: string) => string
}>()

const emit = defineEmits<{
  close: []
  submitEmail: [payload: { email: string; services: number[] }]
}>()

const activeTab = ref<'email' | 'rss'>('email')
const email = ref('')
const selectedIds = ref<number[]>([])
const copied = ref(false)

watch(
  () => props.open,
  (open) => {
    if (open) {
      copied.value = false
    }
  },
)

const rssUrl = computed(() => {
  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  if (selectedIds.value.length === 0) {
    return `${origin}/api/rss`
  }
  return `${origin}/api/rss?services=${selectedIds.value.join(',')}`
})

function toggleService(id: number) {
  const idx = selectedIds.value.indexOf(id)
  if (idx >= 0) {
    selectedIds.value.splice(idx, 1)
  } else {
    selectedIds.value.push(id)
  }
}

async function copyRssUrl() {
  try {
    await navigator.clipboard.writeText(rssUrl.value)
    copied.value = true
    window.setTimeout(() => {
      copied.value = false
    }, 1500)
  } catch {
    // Fallback ignored if clipboard permission denied
  }
}

function onSubmitEmail() {
  emit('submitEmail', {
    email: email.value,
    services: [...selectedIds.value],
  })
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 overflow-y-auto"
  >
    <div
      class="w-full max-w-lg rounded-xl shadow-xl p-6"
      :class="isDark ? 'bg-[#202023] text-neutral-100 border border-white/10' : 'bg-white text-neutral-800'"
    >
      <h2 class="text-xl font-bold text-center mb-4">{{ t('sub.title') }}</h2>

      <!-- Tabs -->
      <div
        class="grid grid-cols-2 rounded-lg border p-1 mb-5 text-sm"
        :class="isDark ? 'border-white/15 bg-white/5' : 'border-black/15 bg-neutral-100'"
      >
        <button
          type="button"
          class="py-1.5 rounded-md inline-flex items-center justify-center gap-1.5 cursor-pointer transition-colors"
          :class="
            activeTab === 'email'
              ? isDark
                ? 'bg-white/15 text-white font-medium'
                : 'bg-white text-neutral-900 font-medium shadow-xs'
              : isDark
                ? 'text-neutral-400 hover:text-neutral-200'
                : 'text-neutral-600 hover:text-neutral-900'
          "
          @click="activeTab = 'email'"
        >
          <Mail class="w-4 h-4" />
          <span>{{ t('sub.tab.email') }}</span>
        </button>
        <button
          type="button"
          class="py-1.5 rounded-md inline-flex items-center justify-center gap-1.5 cursor-pointer transition-colors"
          :class="
            activeTab === 'rss'
              ? isDark
                ? 'bg-white/15 text-white font-medium'
                : 'bg-white text-neutral-900 font-medium shadow-xs'
              : isDark
                ? 'text-neutral-400 hover:text-neutral-200'
                : 'text-neutral-600 hover:text-neutral-900'
          "
          @click="activeTab = 'rss'"
        >
          <Rss class="w-4 h-4" />
          <span>{{ t('sub.tab.rss') }}</span>
        </button>
      </div>

      <!-- Optional Service Selection -->
      <div v-if="services.length > 0" class="mb-4">
        <div class="flex items-center justify-between mb-2">
          <label class="text-sm font-semibold">{{ t('sub.services.label') }}</label>
          <button
            v-if="selectedIds.length > 0"
            type="button"
            class="text-xs opacity-70 hover:opacity-100 cursor-pointer underline"
            @click="selectedIds = []"
          >
            {{ t('sub.services.all') }}
          </button>
        </div>
        <div
          class="max-h-36 overflow-y-auto rounded-lg border p-2.5 grid grid-cols-1 sm:grid-cols-2 gap-1.5"
          :class="isDark ? 'bg-[#141416] border-white/15' : 'bg-neutral-50 border-neutral-200'"
        >
          <label
            v-for="svc in services"
            :key="svc.id"
            class="flex items-center gap-2 px-2 py-1 rounded-md text-sm cursor-pointer transition-colors"
            :class="isDark ? 'hover:bg-white/5' : 'hover:bg-black/5'"
          >
            <input
              type="checkbox"
              :checked="selectedIds.includes(svc.id)"
              class="rounded accent-neutral-600"
              @change="toggleService(svc.id)"
            />
            <span class="truncate">{{ svc.name }}</span>
          </label>
        </div>
      </div>

      <!-- Email Tab -->
      <form v-if="activeTab === 'email'" class="space-y-4" @submit.prevent="onSubmitEmail">
        <div>
          <label class="block text-sm font-semibold mb-1">{{ t('sub.email.label') }}</label>
          <input
            v-model="email"
            type="email"
            required
            :placeholder="t('sub.email.placeholder')"
            class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
            :class="
              isDark
                ? 'bg-[#141416] border-white/15 focus:ring-neutral-500'
                : 'bg-white border-neutral-300 focus:ring-neutral-400'
            "
          />
        </div>

        <div
          v-if="successMessage"
          class="rounded-lg px-3 py-2 text-sm bg-[#2fcc66]/15 text-[#2fcc66]"
        >
          {{ successMessage }}
        </div>

        <div class="flex justify-center gap-3 pt-2">
          <button
            type="submit"
            :disabled="submitting"
            class="px-5 py-2 rounded-lg text-sm font-medium cursor-pointer disabled:opacity-60 transition-colors"
            :class="
              isDark
                ? 'bg-white/15 hover:bg-white/25 text-white border border-white/15'
                : 'bg-neutral-800 hover:bg-neutral-700 text-white'
            "
          >
            {{ t('sub.submit') }}
          </button>
          <button
            type="button"
            class="px-5 py-2 rounded-lg text-sm font-medium border cursor-pointer transition-colors"
            :class="
              isDark
                ? 'bg-transparent border-white/15 hover:bg-white/10 text-neutral-300'
                : 'bg-transparent border-black/15 hover:bg-black/5 text-neutral-700'
            "
            @click="emit('close')"
          >
            {{ t('alert.edit.incident.cancel') }}
          </button>
        </div>
      </form>

      <!-- RSS Tab -->
      <div v-else class="space-y-4">
        <div>
          <label class="block text-sm font-semibold mb-1">{{ t('sub.rss.label') }}</label>
          <div class="flex items-center gap-2">
            <input
              :value="rssUrl"
              type="text"
              readonly
              class="flex-1 rounded-lg border px-3 py-2 text-xs font-mono outline-none"
              :class="isDark ? 'bg-[#141416] border-white/15 text-neutral-200' : 'bg-neutral-50 border-neutral-300 text-neutral-700'"
            />
            <button
              type="button"
              class="px-3 py-2 rounded-lg border text-xs font-medium inline-flex items-center gap-1.5 cursor-pointer transition-colors shrink-0"
              :class="
                isDark
                  ? 'bg-white/10 hover:bg-white/20 text-neutral-100 border-white/15'
                  : 'bg-white hover:bg-neutral-100 text-neutral-700 border-black/15'
              "
              @click="copyRssUrl"
            >
              <Check v-if="copied" class="w-3.5 h-3.5 text-[#2fcc66]" />
              <Copy v-else class="w-3.5 h-3.5" />
              <span>{{ copied ? t('sub.rss.copied') : t('sub.rss.copy') }}</span>
            </button>
          </div>
        </div>

        <div class="flex justify-center gap-3 pt-2">
          <a
            :href="rssUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="px-5 py-2 rounded-lg text-sm font-medium inline-flex items-center gap-1.5 transition-colors"
            :class="
              isDark
                ? 'bg-white/15 hover:bg-white/25 text-white border border-white/15'
                : 'bg-neutral-800 hover:bg-neutral-700 text-white'
            "
          >
            <ExternalLink class="w-4 h-4" />
            <span>{{ t('sub.rss.open') }}</span>
          </a>
          <button
            type="button"
            class="px-5 py-2 rounded-lg text-sm font-medium border cursor-pointer transition-colors"
            :class="
              isDark
                ? 'bg-transparent border-white/15 hover:bg-white/10 text-neutral-300'
                : 'bg-transparent border-black/15 hover:bg-black/5 text-neutral-700'
            "
            @click="emit('close')"
          >
            {{ t('alert.edit.incident.cancel') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
