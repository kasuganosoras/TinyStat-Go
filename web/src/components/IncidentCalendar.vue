<script setup lang="ts">
import { computed } from 'vue'
import type { AutoIncident, IncidentsCalendarResponse, StatusIncident } from '../types'
import { computeDowntimeSeconds, getColorByPercent, pad2, parseYMD } from '../utils/uptime'

export interface CalendarDayTooltipPayload {
  date: string
  hasData: boolean
  onlinePercent: number
  manualHtml: string
  autoIncidents: AutoIncident[]
  rect: DOMRect
}

interface CalendarCell {
  key: string
  dayNum: number | null
  date: string
  isFuture: boolean
  isToday: boolean
  hasData: boolean
  hasManual: boolean
  onlinePercent: number
  bgColor: string
  manualHtml: string
  autoIncidents: AutoIncident[]
}

interface CalendarMonth {
  key: string
  label: string
  leadingBlanks: number
  cells: CalendarCell[]
}

const props = defineProps<{
  calendarData: IncidentsCalendarResponse | null
  isDark: boolean
  isLogged: boolean
  t: (key: string) => string
}>()

const emit = defineEmits<{
  hoverDay: [payload: CalendarDayTooltipPayload | null]
  editDay: [date: string]
}>()

const weekdays = computed(() => props.t('incidents.weekdays').split(','))

const months = computed<CalendarMonth[]>(() => {
  const data = props.calendarData
  if (!data || !data.today || !data.end_month) return []

  const [endY, endM] = data.end_month.split('.').map((n) => parseInt(n, 10))
  const endMonthFirst = new Date(endY, (endM || 1) - 1, 1)
  const result: CalendarMonth[] = []

  for (let offset = -2; offset <= 0; offset++) {
    const first = new Date(endMonthFirst.getFullYear(), endMonthFirst.getMonth() + offset, 1)
    const year = first.getFullYear()
    const month = first.getMonth() + 1
    const daysInMonth = new Date(year, month, 0).getDate()
    const leadingBlanks = first.getDay()
    const cells: CalendarCell[] = []

    for (let d = 1; d <= daysInMonth; d++) {
      const ymd = `${year}.${pad2(month)}.${pad2(d)}`
      const isFuture = ymd > data.today
      const isToday = ymd === data.today
      const hasData = !!data.has_data_dates?.[ymd]
      const manualHtml = data.manual_html?.[ymd] || ''
      const autoIncidents = data.auto_incidents?.[ymd] || []

      let onlinePercent = 100
      if (!isFuture && autoIncidents.length > 0) {
        const bySvc = new Map<number, StatusIncident[]>()
        for (const inc of autoIncidents) {
          const list = bySvc.get(inc.service_id) || []
          list.push({
            start: inc.start,
            end: inc.end,
            status: inc.status,
            reason: inc.reason,
          })
          bySvc.set(inc.service_id, list)
        }
        let minPct = 100
        for (const list of bySvc.values()) {
          const downSec = computeDowntimeSeconds(list, ymd, data.now_unix)
          const pct = Math.max(0, Math.min(100, 100 - (downSec / 86400) * 100))
          if (pct < minPct) minPct = pct
        }
        onlinePercent = minPct
      }

      let bgColor = ''
      if (!isFuture && (hasData || autoIncidents.length > 0 || manualHtml)) {
        bgColor = getColorByPercent(onlinePercent, props.isDark)
      }

      cells.push({
        key: ymd,
        dayNum: d,
        date: ymd,
        isFuture,
        isToday,
        hasData: hasData || autoIncidents.length > 0 || !!manualHtml,
        hasManual: !!manualHtml,
        onlinePercent,
        bgColor,
        manualHtml,
        autoIncidents,
      })
    }

    result.push({
      key: `${year}.${pad2(month)}`,
      label: `${year}.${pad2(month)}`,
      leadingBlanks,
      cells,
    })
  }

  return result
})

function onEnter(cell: CalendarCell, ev: MouseEvent) {
  if (cell.isFuture) return
  const target = ev.currentTarget as HTMLElement | null
  if (!target) return
  emit('hoverDay', {
    date: cell.date,
    hasData: cell.hasData,
    onlinePercent: cell.onlinePercent,
    manualHtml: cell.manualHtml,
    autoIncidents: cell.autoIncidents,
    rect: target.getBoundingClientRect(),
  })
}

function onLeave() {
  emit('hoverDay', null)
}
</script>

<template>
  <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
    <div
      v-for="m in months"
      :key="m.key"
      class="rounded-xl border-2 p-4"
      :class="isDark ? 'border-white/10 bg-white/[0.03]' : 'border-black/10 bg-white/80'"
    >
      <div class="text-sm font-semibold mb-3 text-center tracking-wide">
        {{ m.label }}
      </div>

      <div class="grid grid-cols-7 gap-1.5 mb-1.5 text-center text-[11px] opacity-55">
        <span v-for="(wd, idx) in weekdays" :key="idx">{{ wd }}</span>
      </div>

      <div class="grid grid-cols-7 gap-1.5">
        <span v-for="b in m.leadingBlanks" :key="`b-${m.key}-${b}`" class="h-8" />

        <button
          v-for="cell in m.cells"
          :key="cell.key"
          type="button"
          :disabled="cell.isFuture"
          class="relative h-8 rounded-md text-xs font-medium flex items-center justify-center transition-opacity"
          :class="[
            cell.isFuture
              ? 'opacity-25 cursor-default'
              : cell.bgColor
                ? 'text-white hover:opacity-80 cursor-pointer'
                : isDark
                  ? 'bg-white/[0.07] text-neutral-400 hover:bg-white/15 cursor-pointer'
                  : 'bg-neutral-200/70 text-neutral-500 hover:bg-neutral-300/70 cursor-pointer',
            cell.isToday ? (isDark ? 'ring-1 ring-white/70' : 'ring-1 ring-neutral-800/70') : '',
          ]"
          :style="cell.bgColor ? { backgroundColor: cell.bgColor } : undefined"
          @mouseenter="onEnter(cell, $event)"
          @mouseleave="onLeave"
          @click="isLogged && !cell.isFuture && emit('editDay', cell.date)"
        >
          <span>{{ cell.dayNum }}</span>
          <span
            v-if="cell.hasManual"
            class="absolute top-1 right-1 w-1.5 h-1.5 rounded-full bg-white/90 shadow-xs"
          />
        </button>
      </div>
    </div>
  </div>
</template>
