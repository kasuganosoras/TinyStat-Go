<script setup lang="ts">
import { ref, watch } from 'vue'

const props = defineProps<{
  open: boolean
  submitting: boolean
  isDark: boolean
  t: (key: string) => string
}>()

const emit = defineEmits<{
  close: []
  submit: [payload: { username: string; password: string }]
}>()

const username = ref('')
const password = ref('')

watch(
  () => props.open,
  (open) => {
    if (open) {
      username.value = ''
      password.value = ''
    }
  },
)
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
  >
    <div
      class="w-full max-w-md rounded-xl shadow-xl p-6"
      :class="isDark ? 'bg-[#202023] text-neutral-100 border border-white/10' : 'bg-white text-neutral-800'"
    >
      <h2 class="text-xl font-bold text-center mb-5">{{ t('alert.login.title') }}</h2>
      <form class="space-y-4" @submit.prevent="emit('submit', { username, password })">
        <input
          v-model="username"
          type="text"
          required
          autocomplete="username"
          :placeholder="t('alert.login.username')"
          class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
          :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
        />
        <input
          v-model="password"
          type="password"
          required
          autocomplete="current-password"
          :placeholder="t('alert.login.password')"
          class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
          :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
        />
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
            {{ t('alert.login.confirm') }}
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
            {{ t('alert.login.cancel') }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
