<script setup lang="ts">
import { reactive, watch } from 'vue'
import type { ServiceDetail, ServiceFormPayload } from '../types'

const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  initialService: ServiceDetail | null
  submitting: boolean
  isDark: boolean
  t: (key: string) => string
}>()

const emit = defineEmits<{
  close: []
  submit: [payload: ServiceFormPayload]
}>()

const form = reactive({
  id: 0,
  name: '',
  description: '',
  type: 'http' as 'http' | 'tcp' | 'udp' | 'icmp',
  host: '',
  port: '',
  status: '',
  response: '',
  ssl_verify: '1',
  method: 'GET',
  data: '',
  headers: '',
  hide_sensitive: '0',
})

watch(
  () => [props.open, props.mode, props.initialService] as const,
  ([open, mode, svc]) => {
    if (!open) return
    if (mode === 'edit' && svc) {
      form.id = svc.id
      form.name = svc.name || ''
      form.description = svc.description || ''
      form.type = svc.type || 'http'
      form.host = svc.host || ''
      form.port = svc.port ? String(svc.port) : ''
      form.status = svc.status ? String(svc.status) : ''
      form.response = svc.response || ''
      form.ssl_verify = svc.extra?.ssl_verify ? '1' : '0'
      form.method = svc.extra?.method || 'GET'
      form.data = svc.extra?.data || ''
      form.headers = (svc.extra?.headers || []).join('\n')
      form.hide_sensitive = svc.extra?.hide_sensitive ? '1' : '0'
    } else {
      form.id = 0
      form.name = ''
      form.description = ''
      form.type = 'http'
      form.host = ''
      form.port = ''
      form.status = ''
      form.response = ''
      form.ssl_verify = '1'
      form.method = 'GET'
      form.data = ''
      form.headers = ''
      form.hide_sensitive = '0'
    }
  },
  { immediate: true },
)

function onSubmit() {
  const payload: ServiceFormPayload = {
    name: form.name,
    description: form.description,
    type: form.type,
    host: form.host,
    port: form.port ? parseInt(form.port, 10) || 0 : 0,
    status: form.status ? parseInt(form.status, 10) || null : null,
    response: form.response,
    ssl_verify: form.ssl_verify === '1',
    method: form.method,
    data: form.data,
    headers: form.headers,
    hide_sensitive: form.hide_sensitive === '1',
  }
  if (props.mode === 'edit') {
    payload.id = form.id
  }
  emit('submit', payload)
}
</script>

<template>
  <div
    v-if="open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 overflow-y-auto"
  >
    <div
      class="w-full max-w-[800px] rounded-xl shadow-xl p-6"
      :class="isDark ? 'bg-[#202023] text-neutral-100 border border-white/10' : 'bg-white text-neutral-800'"
    >
      <h2 class="text-xl font-bold text-center mb-5">
        {{ mode === 'create' ? t('alert.add.service.title') : t('alert.edit.service.title') }}
      </h2>

      <form class="space-y-4 text-left" @submit.prevent="onSubmit">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label class="block text-sm font-semibold mb-1">{{ t('edit.service.name') }}</label>
            <input
              v-model="form.name"
              type="text"
              required
              :placeholder="t('edit.service.name')"
              class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
              :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
            />
            <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.name.desc') }}</small>
          </div>

          <div>
            <label class="block text-sm font-semibold mb-1">{{ t('edit.service.type') }}</label>
            <select
              v-model="form.type"
              class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
              :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
            >
              <option value="http">HTTP</option>
              <option value="tcp">TCP</option>
              <option value="udp">UDP</option>
              <option value="icmp">ICMP</option>
            </select>
            <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.type.desc') }}</small>
          </div>

          <div>
            <label class="block text-sm font-semibold mb-1">{{ t('edit.service.host') }}</label>
            <input
              v-model="form.host"
              type="text"
              required
              :placeholder="t('edit.service.host')"
              class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
              :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
            />
            <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.host.desc') }}</small>
          </div>

          <div>
            <label class="block text-sm font-semibold mb-1">{{ t('edit.service.port') }}</label>
            <input
              v-model="form.port"
              type="number"
              :placeholder="t('edit.service.port')"
              class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
              :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
            />
            <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.port.desc') }}</small>
          </div>

          <div class="sm:col-span-2">
            <label class="block text-sm font-semibold mb-1">{{ t('edit.service.description') }}</label>
            <textarea
              v-model="form.description"
              rows="2"
              :placeholder="t('edit.service.description')"
              class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
              :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
            />
            <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.description.desc') }}</small>
          </div>

          <div class="sm:col-span-2">
            <label class="block text-sm font-semibold mb-1">{{ t('edit.service.hide_sensitive') }}</label>
            <select
              v-model="form.hide_sensitive"
              class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
              :class="isDark ? 'bg-[#141416] border-white/15 focus:ring-neutral-500' : 'bg-white border-neutral-300 focus:ring-neutral-400'"
            >
              <option value="0">{{ t('edit.service.no') }}</option>
              <option value="1">{{ t('edit.service.yes') }}</option>
            </select>
            <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.hide_sensitive.desc') }}</small>
          </div>
        </div>

        <div v-if="form.type === 'http'" class="pt-2">
          <div class="flex items-center text-sm opacity-75 mb-4">
            <div class="flex-1 border-b" :class="isDark ? 'border-white/15' : 'border-black/10'" />
            <span class="px-3">{{ t('edit.service.http.optional') }}</span>
            <div class="flex-1 border-b" :class="isDark ? 'border-white/15' : 'border-black/10'" />
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label class="block text-sm font-semibold mb-1">{{ t('edit.service.status') }}</label>
              <input
                v-model="form.status"
                type="number"
                :placeholder="t('edit.service.status')"
                class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
                :class="isDark ? 'bg-[#151822] border-white/15 focus:ring-[#b73333]' : 'bg-white border-neutral-300 focus:ring-blue-500'"
              />
              <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.status.desc') }}</small>
            </div>

            <div>
              <label class="block text-sm font-semibold mb-1">{{ t('edit.service.response') }}</label>
              <input
                v-model="form.response"
                type="text"
                :placeholder="t('edit.service.response')"
                class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
                :class="isDark ? 'bg-[#151822] border-white/15 focus:ring-[#b73333]' : 'bg-white border-neutral-300 focus:ring-blue-500'"
              />
              <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.response.desc') }}</small>
            </div>

            <div>
              <label class="block text-sm font-semibold mb-1">{{ t('edit.service.ssl_verify') }}</label>
              <select
                v-model="form.ssl_verify"
                class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
                :class="isDark ? 'bg-[#151822] border-white/15 focus:ring-[#b73333]' : 'bg-white border-neutral-300 focus:ring-blue-500'"
              >
                <option value="1">{{ t('edit.service.yes') }}</option>
                <option value="0">{{ t('edit.service.no') }}</option>
              </select>
              <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.ssl_verify.desc') }}</small>
            </div>

            <div>
              <label class="block text-sm font-semibold mb-1">{{ t('edit.service.method') }}</label>
              <select
                v-model="form.method"
                class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
                :class="isDark ? 'bg-[#151822] border-white/15 focus:ring-[#b73333]' : 'bg-white border-neutral-300 focus:ring-blue-500'"
              >
                <option value="GET">GET</option>
                <option value="POST">POST</option>
                <option value="PUT">PUT</option>
                <option value="DELETE">DELETE</option>
                <option value="HEAD">HEAD</option>
                <option value="OPTIONS">OPTIONS</option>
                <option value="PATCH">PATCH</option>
              </select>
              <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.method.desc') }}</small>
            </div>

            <div>
              <label class="block text-sm font-semibold mb-1">{{ t('edit.service.data') }}</label>
              <textarea
                v-model="form.data"
                rows="3"
                :placeholder="t('edit.service.data')"
                class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
                :class="isDark ? 'bg-[#151822] border-white/15 focus:ring-[#b73333]' : 'bg-white border-neutral-300 focus:ring-blue-500'"
              />
              <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.data.desc') }}</small>
            </div>

            <div>
              <label class="block text-sm font-semibold mb-1">{{ t('edit.service.headers') }}</label>
              <textarea
                v-model="form.headers"
                rows="3"
                :placeholder="t('edit.service.headers')"
                class="w-full rounded-lg border px-3 py-2 text-sm outline-none focus:ring-2"
                :class="isDark ? 'bg-[#151822] border-white/15 focus:ring-[#b73333]' : 'bg-white border-neutral-300 focus:ring-blue-500'"
              />
              <small class="block mt-1 text-xs opacity-65">{{ t('edit.service.headers.desc') }}</small>
            </div>
          </div>
        </div>

        <div class="flex justify-center gap-3 pt-4">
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
            {{ mode === 'create' ? t('alert.add.service.confirm') : t('alert.edit.service.confirm') }}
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
            {{ mode === 'create' ? t('alert.add.service.cancel') : t('alert.edit.service.cancel') }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>
