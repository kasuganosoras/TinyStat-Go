<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import Sortable from 'sortablejs'
import {
  AlertTriangle,
  Bell,
  Check,
  CheckCircle2,
  Clock,
  Heart,
  LogIn,
  LogOut,
  Moon,
  Pencil,
  Plus,
  RefreshCw,
  ShieldCheck,
  SquarePen,
  Sun,
  XCircle,
} from 'lucide-vue-next'
import { api, setCSRFToken } from './api/client'
import LoginModal from './components/LoginModal.vue'
import MarkdownModal from './components/MarkdownModal.vue'
import ServiceChart from './components/ServiceChart.vue'
import ServiceModal from './components/ServiceModal.vue'
import SubscribeModal from './components/SubscribeModal.vue'
import type {
  IncidentItem,
  ServiceDetail,
  ServiceFormPayload,
  ServiceLog,
  UserInfo,
} from './types'
import { build90DayTimeline, formatDuration, formatTime, type ChartDayCell } from './utils/uptime'

const siteTitle = ref('TinyStat')
const siteDescription = ref('Service monitor system')
const statusDescriptionHtml = ref('')
const theme = ref<'light' | 'dark'>('light')
const messages = ref<Record<string, string>>({})
const user = ref<UserInfo | null>(null)

const services = ref<ServiceLog[]>([])
const today = ref('')
const nowUnix = ref(Math.floor(Date.now() / 1000))

const incidentItems = ref<IncidentItem[]>([])
const incidentPage = ref(1)
const incidentPages = ref(1)
const incidentFilter = ref<'events' | 'all'>('events')
const incidentShowDateInput = ref(false)

const editingConfigKey = ref<'site_title' | 'site_description' | null>(null)
const editingConfigVal = ref('')

const isRefreshing = ref(false)
const refreshedFeedback = ref(false)
let refreshedTimer: number | null = null

// Modals state
const loginOpen = ref(false)
const loginSubmitting = ref(false)

const serviceModalOpen = ref(false)
const serviceModalMode = ref<'create' | 'edit'>('create')
const editingService = ref<ServiceDetail | null>(null)
const serviceSubmitting = ref(false)

const broadcastOpen = ref(false)
const broadcastInitial = ref('')
const broadcastSubmitting = ref(false)

const incidentOpen = ref(false)
const incidentDate = ref('')
const incidentInitial = ref('')
const incidentSubmitting = ref(false)

const subscribeOpen = ref(false)
const subscribeSubmitting = ref(false)
const subscribeSuccess = ref('')

const confirmModal = ref<{
  open: boolean
  title: string
  desc: string
  confirmText: string
  cancelText: string
  onConfirm: (() => Promise<void>) | null
}>({
  open: false,
  title: '',
  desc: '',
  confirmText: '',
  cancelText: '',
  onConfirm: null,
})
const confirmSubmitting = ref(false)

const alertModal = ref<{ open: boolean; title: string; message: string }>({
  open: false,
  title: '',
  message: '',
})

// Tooltip state
const tooltip = ref<{
  visible: boolean
  cell: ChartDayCell | null
  left: number
  top: number
}>({
  visible: false,
  cell: null,
  left: 0,
  top: 0,
})
const tooltipRef = ref<HTMLElement | null>(null)
const serviceContainerRef = ref<HTMLElement | null>(null)
let sortableInstance: ReturnType<typeof Sortable.create> | null = null
let refreshTimer: number | null = null

const isDark = computed(() => theme.value === 'dark')
const isLogged = computed(() => user.value !== null)

function t(key: string): string {
  return messages.value[key] ?? key
}

const globalStatus = computed<'normal' | 'warning' | 'error'>(() => {
  let status: 'normal' | 'warning' | 'error' = 'normal'
  for (const svc of services.value) {
    const tl = build90DayTimeline(svc.data, today.value, nowUnix.value, isDark.value)
    if (tl.currentStatus === 'error') {
      return 'error'
    }
    if (tl.currentStatus === 'warning') {
      status = 'warning'
    }
  }
  return status
})

const globalStatusClass = computed(() => {
  if (isDark.value) {
    switch (globalStatus.value) {
      case 'error':
        return 'bg-[#6e2626] border-[#8f3333] text-[#fde8e8]'
      case 'warning':
        return 'bg-[#6b4d16] border-[#8c651d] text-[#fef3d6]'
      default:
        return 'bg-[#1f5e3b] border-[#2b7a4e] text-[#e6f7ed]'
    }
  }
  switch (globalStatus.value) {
    case 'error':
      return 'bg-[#dc4c4c] border-[#dc4c4c] text-white'
    case 'warning':
      return 'bg-[#d9931e] border-[#d9931e] text-white'
    default:
      return 'bg-[#2ea459] border-[#2ea459] text-white'
  }
})

function showError(msg: string) {
  alertModal.value = {
    open: true,
    title: t('alert.error'),
    message: msg || t('alert.error.network'),
  }
}

function applyThemeBody() {
  document.body.classList.toggle('theme-dark', isDark.value)
}

function toggleTheme() {
  theme.value = isDark.value ? 'light' : 'dark'
  localStorage.setItem('tinystat_theme', theme.value)
  applyThemeBody()
}

function updateDocumentTitle() {
  document.title = `${siteTitle.value} - ${siteDescription.value}`
}

async function loadBootstrap() {
  const data = await api.bootstrap()
  siteTitle.value = data.site_title
  siteDescription.value = data.site_description
  statusDescriptionHtml.value = data.status_description_html
  const savedTheme = localStorage.getItem('tinystat_theme')
  if (savedTheme === 'light' || savedTheme === 'dark') {
    theme.value = savedTheme
  } else {
    theme.value = data.theme === 'dark' ? 'dark' : 'light'
  }
  messages.value = data.messages || {}
  user.value = data.user
  setCSRFToken(data.csrf_token || '')
  applyThemeBody()
  updateDocumentTitle()
}

async function loadLogs() {
  const data = await api.getLogs()
  today.value = data.today
  nowUnix.value = data.now_unix
  services.value = data.services || []
}

async function loadIncidents(page = 1) {
  const data = await api.getIncidents(page, incidentFilter.value)
  incidentPage.value = data.page
  incidentPages.value = data.pages
  incidentItems.value = data.items || []
}

async function switchIncidentFilter(filter: 'events' | 'all') {
  if (incidentFilter.value === filter) return
  incidentFilter.value = filter
  try {
    await loadIncidents(1)
  } catch {
    showError(t('alert.error.network'))
  }
}

async function refreshData(manual = false) {
  if (isRefreshing.value) return
  isRefreshing.value = true
  try {
    await Promise.all([loadLogs(), loadIncidents(incidentPage.value)])
    await nextTick()
    initSortable()
    if (manual) {
      refreshedFeedback.value = true
      if (refreshedTimer !== null) clearTimeout(refreshedTimer)
      refreshedTimer = window.setTimeout(() => {
        refreshedFeedback.value = false
      }, 1500)
    }
  } catch {
    showError(t('alert.error.network'))
  } finally {
    isRefreshing.value = false
  }
}

function initSortable() {
  if (sortableInstance) {
    sortableInstance.destroy()
    sortableInstance = null
  }
  if (!isLogged.value || window.innerWidth <= 768 || !serviceContainerRef.value) {
    return
  }
  sortableInstance = Sortable.create(serviceContainerRef.value, {
    handle: '.service-drag-handle',
    animation: 150,
    onEnd: async () => {
      if (!serviceContainerRef.value) return
      const ids: number[] = []
      const children = serviceContainerRef.value.children
      for (let i = 0; i < children.length; i++) {
        const raw = children[i].getAttribute('data-id')
        if (raw) ids.push(parseInt(raw, 10))
      }
      try {
        await api.sortService(ids)
      } catch (err) {
        showError(err instanceof Error ? err.message : t('alert.error.network'))
        await refreshData()
      }
    },
  })
}

function startEditConfig(key: 'site_title' | 'site_description') {
  if (!isLogged.value) return
  editingConfigKey.value = key
  editingConfigVal.value = key === 'site_title' ? siteTitle.value : siteDescription.value
}

async function commitEditConfig() {
  const key = editingConfigKey.value
  if (!key) return
  const val = editingConfigVal.value.trim()
  editingConfigKey.value = null
  if (!val) return
  try {
    await api.editConfig(key, val)
    if (key === 'site_title') siteTitle.value = val
    else siteDescription.value = val
    updateDocumentTitle()
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  }
}

async function handleHoverCell(payload: { cell: ChartDayCell; rect: DOMRect } | null) {
  if (!payload) {
    tooltip.value.visible = false
    return
  }
  tooltip.value.cell = payload.cell
  tooltip.value.visible = true
  await nextTick()
  const tipH = tooltipRef.value?.offsetHeight || 80
  const tipW = tooltipRef.value?.offsetWidth || 400
  let left = payload.rect.left - 150
  left = Math.max(12, Math.min(window.innerWidth - tipW - 12, left))
  const top = Math.max(12, payload.rect.top - tipH - 12)
  tooltip.value.left = left
  tooltip.value.top = top
}

function openCreateService() {
  serviceModalMode.value = 'create'
  editingService.value = null
  serviceModalOpen.value = true
}

async function openEditService(id: number) {
  try {
    const res = await api.getService(id)
    editingService.value = res.service
    serviceModalMode.value = 'edit'
    serviceModalOpen.value = true
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  }
}

async function submitService(payload: ServiceFormPayload) {
  serviceSubmitting.value = true
  try {
    if (serviceModalMode.value === 'create') {
      await api.createService(payload)
    } else {
      await api.editService(payload)
    }
    serviceModalOpen.value = false
    await refreshData()
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  } finally {
    serviceSubmitting.value = false
  }
}

function confirmDeleteService(id: number) {
  confirmModal.value = {
    open: true,
    title: t('alert.delete.service.title'),
    desc: t('alert.delete.service.desc'),
    confirmText: t('alert.delete.service.confirm'),
    cancelText: t('alert.delete.service.cancel'),
    onConfirm: async () => {
      await api.deleteService(id)
      await refreshData()
    },
  }
}

async function openEditBroadcast() {
  try {
    const res = await api.getBroadcast()
    broadcastInitial.value = res.broadcast || ''
    broadcastOpen.value = true
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  }
}

async function submitBroadcast(val: string) {
  broadcastSubmitting.value = true
  try {
    const res = await api.editBroadcast(val)
    statusDescriptionHtml.value = res.status_description_html
    broadcastOpen.value = false
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  } finally {
    broadcastSubmitting.value = false
  }
}

async function openEditIncident(date: string) {
  if (!isLogged.value) return
  try {
    const res = await api.getIncident(date)
    incidentDate.value = date
    incidentInitial.value = res.incident || ''
    incidentShowDateInput.value = false
    incidentOpen.value = true
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  }
}

async function openAddIncident() {
  if (!isLogged.value) return
  const d = today.value || new Date().toISOString().slice(0, 10).replace(/-/g, '.')
  try {
    const res = await api.getIncident(d)
    incidentDate.value = d
    incidentInitial.value = res.incident || ''
  } catch {
    incidentDate.value = d
    incidentInitial.value = ''
  }
  incidentShowDateInput.value = true
  incidentOpen.value = true
}

async function submitIncident(val: string, chosenDate?: string) {
  incidentSubmitting.value = true
  const targetDate = chosenDate || incidentDate.value
  try {
    await api.editIncident(targetDate, val)
    incidentOpen.value = false
    await loadIncidents(incidentPage.value)
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  } finally {
    incidentSubmitting.value = false
  }
}

function openSubscribe() {
  subscribeSuccess.value = ''
  subscribeOpen.value = true
}

async function submitSubscribe(payload: { email: string; services: number[] }) {
  subscribeSubmitting.value = true
  subscribeSuccess.value = ''
  try {
    const res = await api.subscribe(payload.email, payload.services)
    subscribeSuccess.value = res.message || t('sub.success')
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  } finally {
    subscribeSubmitting.value = false
  }
}

async function submitLogin(payload: { username: string; password: string }) {
  loginSubmitting.value = true
  try {
    const res = await api.login(payload.username, payload.password)
    user.value = res.user
    setCSRFToken(res.csrf_token)
    loginOpen.value = false
    await nextTick()
    initSortable()
  } catch (err) {
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  } finally {
    loginSubmitting.value = false
  }
}

function confirmLogout() {
  confirmModal.value = {
    open: true,
    title: t('alert.logout.title'),
    desc: '',
    confirmText: t('alert.logout.confirm'),
    cancelText: t('alert.logout.cancel'),
    onConfirm: async () => {
      await api.logout()
      user.value = null
      setCSRFToken('')
      await nextTick()
      initSortable()
    },
  }
}

async function runConfirmAction() {
  if (!confirmModal.value.onConfirm) return
  confirmSubmitting.value = true
  try {
    await confirmModal.value.onConfirm()
    confirmModal.value.open = false
  } catch (err) {
    confirmModal.value.open = false
    showError(err instanceof Error ? err.message : t('alert.error.network'))
  } finally {
    confirmSubmitting.value = false
  }
}

onMounted(async () => {
  try {
    await loadBootstrap()
    await refreshData()
  } catch {
    showError(t('alert.error.network'))
  }
  refreshTimer = window.setInterval(refreshData, 30000)
})

onUnmounted(() => {
  if (refreshTimer !== null) clearInterval(refreshTimer)
  if (refreshedTimer !== null) clearTimeout(refreshedTimer)
  if (sortableInstance) sortableInstance.destroy()
})
</script>

<template>
  <!-- Floating Tooltip -->
  <div
    v-show="tooltip.visible && tooltip.cell"
    ref="tooltipRef"
    class="ts-floating-tooltip"
    :style="{ left: `${tooltip.left}px`, top: `${tooltip.top}px` }"
  >
    <template v-if="tooltip.cell">
      <div>
        <b>{{ tooltip.cell.date }}</b> | {{ tooltip.cell.onlinePercent.toFixed(1) }}%
      </div>
      <div v-if="!tooltip.cell.hasData">{{ t('chart.no.data') }}</div>
      <div v-else-if="tooltip.cell.incidents.length === 0">{{ t('chart.no.incident') }}</div>
      <div v-else class="space-y-0.5 mt-1">
        <div v-for="(inc, idx) in tooltip.cell.incidents" :key="idx">
          <b>{{ formatTime(inc.start) }}</b>
          {{ t(`status.label.${inc.status}`) }}
          <span v-if="inc.reason"> | {{ inc.reason }}</span>
        </div>
      </div>
    </template>
  </div>

  <div class="max-w-5xl mx-auto px-4 py-8">
    <!-- Header -->
    <div class="flex items-start sm:items-center justify-between gap-3">
      <div class="min-w-0 flex-1">
        <h1
          v-if="editingConfigKey !== 'site_title'"
          class="text-2xl sm:text-4xl font-medium m-0 leading-tight truncate"
          :class="{ 'cursor-pointer': isLogged }"
          :title="isLogged ? t('frontend.editable.title') : undefined"
          @click="startEditConfig('site_title')"
        >
          {{ siteTitle }}
        </h1>
        <input
          v-else
          v-model="editingConfigVal"
          type="text"
          autofocus
          class="text-2xl sm:text-4xl font-medium bg-transparent border-b outline-none w-full"
          @keyup.enter="commitEditConfig"
          @blur="commitEditConfig"
        />

        <h4
          v-if="editingConfigKey !== 'site_description'"
          class="text-sm sm:text-lg font-normal mt-1.5 sm:mt-2 mb-0 opacity-85"
          :class="{ 'cursor-pointer': isLogged }"
          :title="isLogged ? t('frontend.editable.title') : undefined"
          @click="startEditConfig('site_description')"
        >
          {{ siteDescription }}
        </h4>
        <input
          v-else
          v-model="editingConfigVal"
          type="text"
          autofocus
          class="text-sm sm:text-lg font-normal mt-1.5 sm:mt-2 bg-transparent border-b outline-none w-full"
          @keyup.enter="commitEditConfig"
          @blur="commitEditConfig"
        />
      </div>

      <div class="flex items-center gap-1.5 sm:gap-2 shrink-0 pt-0.5 sm:pt-0">
        <button
          type="button"
          :title="t('button.subscribe')"
          :aria-label="t('button.subscribe')"
          class="h-9 w-9 sm:h-10 sm:w-auto sm:px-4 rounded-lg border text-sm font-medium inline-flex items-center justify-center gap-2 cursor-pointer transition-colors"
          :class="
            isDark
              ? 'bg-white/5 hover:bg-white/10 text-neutral-200 border-white/15'
              : 'bg-white/80 hover:bg-neutral-100 text-neutral-700 border-black/15'
          "
          @click="openSubscribe"
        >
          <Bell class="w-4 h-4 shrink-0" />
          <span class="hidden sm:inline">{{ t('button.subscribe') }}</span>
        </button>
        <button
          type="button"
          :disabled="isRefreshing"
          :title="isRefreshing ? t('button.refreshing') : refreshedFeedback ? t('button.refreshed') : t('button.refresh')"
          :aria-label="t('button.refresh')"
          class="h-9 w-9 sm:h-10 sm:w-10 shrink-0 rounded-lg border inline-flex items-center justify-center cursor-pointer transition-colors disabled:opacity-70"
          :class="
            isDark
              ? 'bg-white/5 hover:bg-white/10 text-neutral-200 border-white/15'
              : 'bg-white/80 hover:bg-neutral-100 text-neutral-700 border-black/15'
          "
          @click="refreshData(true)"
        >
          <RefreshCw v-if="!refreshedFeedback" class="w-4 h-4" :class="{ 'animate-spin': isRefreshing }" />
          <Check v-else class="w-4 h-4 text-[#2fcc66]" />
        </button>
        <button
          type="button"
          :title="isDark ? 'Light' : 'Dark'"
          :aria-label="isDark ? 'Switch to light theme' : 'Switch to dark theme'"
          class="h-9 w-9 sm:h-10 sm:w-10 shrink-0 rounded-lg border inline-flex items-center justify-center cursor-pointer transition-colors"
          :class="
            isDark
              ? 'bg-white/5 border-white/15 text-neutral-200 hover:bg-white/10'
              : 'bg-white/80 border-black/15 text-neutral-700 hover:bg-neutral-100'
          "
          @click="toggleTheme"
        >
          <Sun v-if="isDark" class="w-4 h-4" />
          <Moon v-else class="w-4 h-4" />
        </button>
      </div>
    </div>

    <!-- Global Status Banner -->
    <div class="w-full rounded-xl border-2 my-8 overflow-hidden" :class="globalStatusClass">
      <div class="px-5 h-16 flex items-center gap-3 text-xl font-bold">
        <CheckCircle2 v-if="globalStatus === 'normal'" class="w-6 h-6 shrink-0" />
        <AlertTriangle v-else-if="globalStatus === 'warning'" class="w-6 h-6 shrink-0" />
        <XCircle v-else class="w-6 h-6 shrink-0" />
        <span>{{ t(`status.text.${globalStatus}`) }}</span>
      </div>
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div
        v-if="statusDescriptionHtml"
        class="ts-markdown px-5 py-4 text-base font-normal leading-relaxed"
        :class="isDark ? 'bg-[#1b1b1e] text-neutral-200' : 'bg-[#f4f4f5] text-[#333333]'"
        v-html="statusDescriptionHtml"
      />
    </div>

    <!-- Admin Controls & Service Container -->
    <div>
      <div v-if="isLogged" class="flex justify-end items-center gap-4 mb-2 text-sm">
        <button
          type="button"
          class="inline-flex items-center gap-1.5 cursor-pointer hover:underline transition-colors"
          :class="isDark ? 'text-neutral-300 hover:text-white' : 'text-neutral-600 hover:text-neutral-900'"
          @click="openCreateService"
        >
          <Plus class="w-4 h-4" />
          <span>{{ t('button.add.service') }}</span>
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1.5 cursor-pointer hover:underline transition-colors"
          :class="isDark ? 'text-neutral-300 hover:text-white' : 'text-neutral-600 hover:text-neutral-900'"
          @click="openEditBroadcast"
        >
          <SquarePen class="w-4 h-4" />
          <span>{{ t('button.edit.broadcast') }}</span>
        </button>
      </div>

      <div
        ref="serviceContainerRef"
        class="p-4 rounded-xl border-2"
        :class="isDark ? 'border-white/10' : 'border-black/10'"
      >
        <ServiceChart
          v-for="svc in services"
          :key="svc.id"
          :service="svc"
          :today="today"
          :now-unix="nowUnix"
          :is-dark="isDark"
          :is-logged="isLogged"
          :t="t"
          @edit="openEditService"
          @delete="confirmDeleteService"
          @hover-cell="handleHoverCell"
        />
      </div>
    </div>

    <!-- Past Incidents -->
    <div class="mt-8 mb-8">
      <div class="flex flex-wrap items-center justify-between gap-3 mb-4">
        <h3 class="text-2xl font-medium m-0">{{ t('incidents.list') }}</h3>
        <div class="flex items-center gap-2">
          <div
            class="inline-flex rounded-lg border p-0.5 text-xs"
            :class="isDark ? 'border-white/15 bg-white/5' : 'border-black/15 bg-white/70'"
          >
            <button
              type="button"
              class="px-2.5 py-1 rounded-md cursor-pointer transition-colors"
              :class="
                incidentFilter === 'events'
                  ? isDark
                    ? 'bg-white/15 text-white font-medium'
                    : 'bg-neutral-200 text-neutral-900 font-medium'
                  : isDark
                    ? 'text-neutral-400 hover:text-neutral-200'
                    : 'text-neutral-600 hover:text-neutral-900'
              "
              @click="switchIncidentFilter('events')"
            >
              {{ t('incidents.filter.events') }}
            </button>
            <button
              type="button"
              class="px-2.5 py-1 rounded-md cursor-pointer transition-colors"
              :class="
                incidentFilter === 'all'
                  ? isDark
                    ? 'bg-white/15 text-white font-medium'
                    : 'bg-neutral-200 text-neutral-900 font-medium'
                  : isDark
                    ? 'text-neutral-400 hover:text-neutral-200'
                    : 'text-neutral-600 hover:text-neutral-900'
              "
              @click="switchIncidentFilter('all')"
            >
              {{ t('incidents.filter.all') }}
            </button>
          </div>
          <button
            v-if="isLogged"
            type="button"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border text-xs font-medium cursor-pointer transition-colors"
            :class="
              isDark
                ? 'bg-white/5 hover:bg-white/10 text-neutral-200 border-white/15'
                : 'bg-white/80 hover:bg-neutral-100 text-neutral-700 border-black/15'
            "
            @click="openAddIncident"
          >
            <Plus class="w-3.5 h-3.5" />
            <span>{{ t('incidents.add') }}</span>
          </button>
        </div>
      </div>

      <!-- Empty State -->
      <div
        v-if="incidentItems.length === 0"
        class="rounded-xl border-2 px-6 py-8 text-center"
        :class="isDark ? 'border-white/10 bg-white/[0.03]' : 'border-black/10 bg-white/70'"
      >
        <ShieldCheck class="w-9 h-9 mx-auto mb-2 text-[#2fcc66]" />
        <div class="text-base font-medium">{{ t('incidents.empty.title') }}</div>
        <div class="text-sm opacity-65 mt-1">{{ t('incidents.empty.desc') }}</div>
      </div>

      <!-- Timeline Cards -->
      <div v-else class="space-y-4">
        <div
          v-for="item in incidentItems"
          :key="item.date"
          class="rounded-xl border-2 p-4 transition-colors"
          :class="isDark ? 'border-white/10 bg-white/[0.03]' : 'border-black/10 bg-white/80'"
        >
          <div
            class="flex items-center justify-between gap-2 pb-2 mb-3 border-b"
            :class="isDark ? 'border-white/10' : 'border-black/10'"
          >
            <div class="flex items-center gap-2.5">
              <span class="text-lg font-semibold tracking-tight">{{ item.date }}</span>
              <span
                v-if="item.auto_incidents.some((a) => a.end === null)"
                class="px-2 py-0.5 rounded-full text-xs font-medium bg-[#ff5a5a]/15 text-[#e92020]"
              >
                {{ t('incidents.ongoing') }}
              </span>
              <span
                v-else-if="item.auto_incidents.length > 0"
                class="px-2 py-0.5 rounded-full text-xs font-medium bg-[#2fcc66]/15 text-[#2fcc66]"
              >
                {{ t('incidents.resolved') }}
              </span>
            </div>
            <button
              v-if="isLogged"
              type="button"
              :title="t('frontend.editable.title')"
              class="inline-flex items-center gap-1 text-xs cursor-pointer transition-colors"
              :class="isDark ? 'text-neutral-400 hover:text-neutral-100' : 'text-neutral-500 hover:text-neutral-900'"
              @click="openEditIncident(item.date)"
            >
              <Pencil class="w-3.5 h-3.5" />
            </button>
          </div>

          <!-- Manual Markdown Post -->
          <!-- eslint-disable-next-line vue/no-v-html -->
          <div
            v-if="item.html"
            class="ts-markdown text-sm mb-3 last:mb-0"
            :class="[
              isDark ? 'text-[#d4d4d8]' : 'text-[#333333]',
              isLogged ? 'cursor-pointer' : '',
            ]"
            @click="openEditIncident(item.date)"
            v-html="item.html"
          />

          <!-- Auto-detected Service Alerts -->
          <div v-if="item.auto_incidents.length > 0" class="space-y-2">
            <div
              v-for="(inc, idx) in item.auto_incidents"
              :key="`${inc.service_id}-${inc.start}-${idx}`"
              class="flex flex-col sm:flex-row sm:items-center justify-between gap-1.5 rounded-lg px-3 py-2 text-sm"
              :class="isDark ? 'bg-white/5' : 'bg-neutral-100/80'"
            >
              <div class="flex items-start sm:items-center gap-2 min-w-0">
                <span
                  class="w-2 h-2 rounded-full shrink-0 mt-1.5 sm:mt-0"
                  :class="inc.status === 'error' ? 'bg-[#e92020]' : 'bg-[#e9a420]'"
                />
                <span class="font-medium shrink-0">{{ inc.service_name }}</span>
                <span
                  class="text-xs font-semibold shrink-0"
                  :class="inc.status === 'error' ? 'text-[#e92020]' : 'text-[#e9a420]'"
                >
                  {{ t(`status.label.${inc.status}`) }}
                </span>
                <span v-if="inc.reason" class="text-xs opacity-75 truncate" :title="inc.reason">
                  · {{ inc.reason }}
                </span>
              </div>
              <div class="flex items-center gap-1.5 text-xs opacity-70 shrink-0 pl-4 sm:pl-0">
                <Clock class="w-3 h-3" />
                <span>
                  {{ formatTime(inc.start) }} -
                  {{ inc.end ? formatTime(inc.end) : t('incidents.ongoing') }}
                </span>
                <span
                  class="px-1.5 py-0.5 rounded text-[11px]"
                  :class="isDark ? 'bg-white/10' : 'bg-black/5'"
                >
                  {{ formatDuration(inc.start, inc.end, nowUnix) }}
                </span>
              </div>
            </div>
          </div>

          <!-- Empty Day Fallback (only visible in 'all' filter) -->
          <div
            v-if="!item.html && item.auto_incidents.length === 0"
            class="text-sm opacity-60"
            :class="{ 'cursor-pointer': isLogged }"
            @click="openEditIncident(item.date)"
          >
            {{ t('chart.no.incident') }}
          </div>
        </div>
      </div>

      <div v-if="incidentPages > 1" class="flex justify-center mt-6">
        <nav class="inline-flex rounded-lg overflow-hidden border" :class="isDark ? 'border-white/15' : 'border-black/15'">
          <button
            v-for="p in incidentPages"
            :key="p"
            type="button"
            class="px-3 py-1.5 text-sm cursor-pointer border-r last:border-r-0 transition-colors"
            :class="[
              isDark ? 'border-white/15' : 'border-black/15',
              p === incidentPage
                ? isDark
                  ? 'bg-white/20 text-white font-medium'
                  : 'bg-neutral-200 text-neutral-900 font-medium'
                : isDark
                  ? 'bg-transparent text-neutral-400 hover:bg-white/10 hover:text-neutral-200'
                  : 'bg-white/70 text-neutral-600 hover:bg-neutral-100',
            ]"
            @click="loadIncidents(p)"
          >
            {{ p }}
          </button>
        </nav>
      </div>
    </div>

    <!-- Footer -->
    <hr class="my-5 border-t" :class="isDark ? 'border-white/10' : 'border-black/10'" />
    <div class="flex flex-col sm:flex-row justify-between items-center gap-3 text-sm">
      <div>
        <template v-if="user">
          <span>{{ t('text.logged_in_as') }} {{ user.username }}</span>
          <span class="mx-2">|</span>
          <button
            type="button"
            class="inline-flex items-center gap-1 cursor-pointer hover:underline transition-colors"
            :class="isDark ? 'text-neutral-300 hover:text-white' : 'text-neutral-600 hover:text-neutral-900'"
            @click="confirmLogout"
          >
            <LogOut class="w-3.5 h-3.5" />
            <span>{{ t('button.logout') }}</span>
          </button>
        </template>
        <template v-else>
          <span>{{ t('text.not_logged_in') }}</span>
          <span class="mx-2">|</span>
          <button
            type="button"
            class="inline-flex items-center gap-1 cursor-pointer hover:underline transition-colors"
            :class="isDark ? 'text-neutral-300 hover:text-white' : 'text-neutral-600 hover:text-neutral-900'"
            @click="loginOpen = true"
          >
            <LogIn class="w-3.5 h-3.5" />
            <span>{{ t('button.login') }}</span>
          </button>
        </template>
      </div>

      <div class="inline-flex items-center gap-1.5">
        <span>
          Powered by
          <a
            href="https://github.com/kasuganosoras/TinyStat-Go"
            target="_blank"
            rel="noopener noreferrer"
            class="hover:underline transition-colors"
            :class="isDark ? 'text-neutral-300 hover:text-white' : 'text-neutral-600 hover:text-neutral-900'"
          >TinyStat-Go</a>
        </span>
        <span>|</span>
        <span class="inline-flex items-center gap-1">
          Made with <Heart class="w-3.5 h-3.5 text-[#e92020] fill-[#e92020]" />
        </span>
      </div>
    </div>
  </div>

  <!-- Modals -->
  <SubscribeModal
    :open="subscribeOpen"
    :services="services"
    :submitting="subscribeSubmitting"
    :success-message="subscribeSuccess"
    :is-dark="isDark"
    :t="t"
    @close="subscribeOpen = false"
    @submit-email="submitSubscribe"
  />

  <LoginModal
    :open="loginOpen"
    :submitting="loginSubmitting"
    :is-dark="isDark"
    :t="t"
    @close="loginOpen = false"
    @submit="submitLogin"
  />

  <ServiceModal
    :open="serviceModalOpen"
    :mode="serviceModalMode"
    :initial-service="editingService"
    :submitting="serviceSubmitting"
    :is-dark="isDark"
    :t="t"
    @close="serviceModalOpen = false"
    @submit="submitService"
  />

  <MarkdownModal
    :open="broadcastOpen"
    :title="t('alert.edit.broadcast.title')"
    :placeholder="t('alert.edit.broadcast.desc')"
    :confirm-text="t('alert.edit.broadcast.confirm')"
    :cancel-text="t('alert.edit.broadcast.cancel')"
    :initial-value="broadcastInitial"
    :submitting="broadcastSubmitting"
    :is-dark="isDark"
    @close="broadcastOpen = false"
    @submit="submitBroadcast"
  />

  <MarkdownModal
    :open="incidentOpen"
    :title="t('alert.edit.incident.title')"
    :placeholder="t('alert.edit.incident.desc')"
    :confirm-text="t('alert.edit.incident.confirm')"
    :cancel-text="t('alert.edit.incident.cancel')"
    :initial-value="incidentInitial"
    :submitting="incidentSubmitting"
    :is-dark="isDark"
    :date-label="t('incidents.date')"
    :initial-date="incidentDate"
    :show-date-input="incidentShowDateInput"
    @close="incidentOpen = false"
    @submit="submitIncident"
  />

  <!-- Confirm Modal -->
  <div
    v-if="confirmModal.open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
  >
    <div
      class="w-full max-w-md rounded-xl shadow-xl p-6 text-center"
      :class="isDark ? 'bg-[#202023] text-neutral-100 border border-white/10' : 'bg-white text-neutral-800'"
    >
      <AlertTriangle class="w-12 h-12 mx-auto mb-3 text-[#f7ac21]" />
      <h3 class="text-xl font-bold mb-2">{{ confirmModal.title }}</h3>
      <p v-if="confirmModal.desc" class="text-sm opacity-80 mb-5">{{ confirmModal.desc }}</p>
      <div class="flex justify-center gap-3 mt-4">
        <button
          type="button"
          :disabled="confirmSubmitting"
          class="px-5 py-2 rounded-lg text-sm font-medium cursor-pointer disabled:opacity-60 transition-colors"
          :class="
            isDark
              ? 'bg-white/15 hover:bg-white/25 text-white border border-white/15'
              : 'bg-neutral-800 hover:bg-neutral-700 text-white'
          "
          @click="runConfirmAction"
        >
          {{ confirmModal.confirmText }}
        </button>
        <button
          type="button"
          class="px-5 py-2 rounded-lg text-sm font-medium border cursor-pointer transition-colors"
          :class="
            isDark
              ? 'bg-transparent border-white/15 hover:bg-white/10 text-neutral-300'
              : 'bg-transparent border-black/15 hover:bg-black/5 text-neutral-700'
          "
          @click="confirmModal.open = false"
        >
          {{ confirmModal.cancelText }}
        </button>
      </div>
    </div>
  </div>

  <!-- Error Alert Modal -->
  <div
    v-if="alertModal.open"
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
  >
    <div
      class="w-full max-w-md rounded-xl shadow-xl p-6 text-center"
      :class="isDark ? 'bg-[#202023] text-neutral-100 border border-white/10' : 'bg-white text-neutral-800'"
    >
      <XCircle class="w-12 h-12 mx-auto mb-3 text-[#e92020]" />
      <h3 class="text-xl font-bold mb-2">{{ alertModal.title }}</h3>
      <p class="text-sm opacity-85 mb-5">{{ alertModal.message }}</p>
      <button
        type="button"
        class="px-5 py-2 rounded-lg text-sm font-medium cursor-pointer transition-colors"
        :class="
          isDark
            ? 'bg-white/15 hover:bg-white/25 text-white border border-white/15'
            : 'bg-neutral-800 hover:bg-neutral-700 text-white'
        "
        @click="alertModal.open = false"
      >
        {{ t('alert.confirm') }}
      </button>
    </div>
  </div>
</template>
