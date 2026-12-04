<script setup lang="ts">
import { ref, watch } from 'vue'

const props = defineProps<{
  open: boolean
  title: string
  placeholder: string
  confirmText: string
  cancelText: string
  initialValue: string
  submitting: boolean
  isDark: boolean
  dateLabel?: string
  initialDate?: string
  showDateInput?: boolean
}>()

const emit = defineEmits<{
  close: []
  submit: [value: string, date?: string]
}>()

const text = ref('')
const dateInput = ref('')

watch(
  () => [props.open, props.initialValue, props.initialDate] as const,
  ([open, val, d]) => {
    if (open) {
      text.value = val || ''
      dateInput.value = d ? d.replace(/\./g, '-') : ''
    }
  },
  { immediate: true },
)

function onSubmit() {
  if (props.showDateInput) {
    emit('submit', text.value, dateInput.value.replace(/-/g, '.'))
  } else {
    emit('submit', text.value)
  }
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
  >
    <div
      class="w-full max-w-[800px] rounded-xl shadow-xl p-6"
      :class="isDark ? 'bg-[#202023] text-neutral-100 border border-white/10' : 'bg-white text-neutral-800'"
    >
      <h2 class="text-xl font-bold text-center mb-4">{{ title }}</h2>
      <form @submit.prevent="onSubmit">
        <div v-if="showDateInput" class="mb-3">
          <label class="block text-sm font-semibold mb-1">{{ dateLabel }}</label>
          <input
            v-model="dateInput"
            type="date"
            required
            class="rounded-lg border px-3 py-1.5 text-sm outline-none focus:ring-2"
            :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
          />
        </div>
        <textarea
          v-model="text"
          :placeholder="placeholder"
          class="w-full h-64 rounded-lg border p-3 text-sm outline-none focus:ring-2"
          :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
        />
        <div class="flex justify-center gap-3 mt-4">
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
            {{ confirmText }}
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
            {{ cancelText }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
