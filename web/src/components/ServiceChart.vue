<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Info, Pencil, Trash2 } from 'lucide-vue-next'
import type { ServiceLog } from '../types'
import { build90DayTimeline, type ChartDayCell } from '../utils/uptime'

const props = defineProps<{
  service: ServiceLog
  today: string
  nowUnix: number
  isDark: boolean
  isLogged: boolean
  t: (key: string) => string
}>()

const emit = defineEmits<{
  edit: [id: number]
  delete: [id: number]
  hoverCell: [payload: { cell: ChartDayCell; rect: DOMRect } | null]
}>()

const graphicRef = ref<HTMLElement | null>(null)

const timeline = computed(() =>
  build90DayTimeline(props.service.data, props.today, props.nowUnix, props.isDark),
)

const statusTextClass = computed(() => {
  switch (timeline.value.currentStatus) {
    case 'normal':
      return 'text-[#2fcc66]'
    case 'warning':
      return 'text-[#e9a420]'
    case 'error':
      return 'text-[#e92020]'
    default:
      return props.isDark ? 'text-neutral-400' : 'text-neutral-500'
  }
})

const statusLabel = computed(() => props.t(`status.label.${timeline.value.currentStatus}`))

function onMouseEnter(cell: ChartDayCell, ev: MouseEvent) {
  const target = ev.currentTarget as SVGElement | null
  if (!target) return
  emit('hoverCell', { cell, rect: target.getBoundingClientRect() })
}

function onMouseLeave() {
  emit('hoverCell', null)
}

onMounted(() => {
  if (graphicRef.value) {
    graphicRef.value.scrollLeft = graphicRef.value.scrollWidth
  }
})
</script>

<template>
  <div :data-id="service.id" class="mb-3 last:mb-0 min-w-0 w-full">
    <div class="flex items-center justify-between gap-2 min-w-0">
      <span
        class="inline-flex items-center gap-2 text-base font-normal min-w-0 flex-1"
        :class="{ 'cursor-move service-drag-handle': isLogged }"
      >
        <span class="truncate">{{ service.name }}</span>
        <span
          v-if="service.description"
          class="relative inline-flex items-center group/desc cursor-help shrink-0"
          :aria-label="service.description"
        >
          <Info
            class="w-3.5 h-3.5 transition-colors"
            :class="isDark ? 'text-neutral-400 group-hover/desc:text-neutral-200' : 'text-neutral-400 group-hover/desc:text-neutral-700'"
          />
          <span
            class="hidden group-hover/desc:block pointer-events-none absolute left-0 bottom-full mb-2 w-64 max-w-[75vw] rounded-lg border px-3 py-2 text-xs leading-relaxed shadow-lg z-50 whitespace-pre-wrap"
            :class="
              isDark
                ? 'bg-[#202023] text-neutral-200 border-white/15'
                : 'bg-white text-neutral-700 border-black/10'
            "
          >
            {{ service.description }}
          </span>
        </span>
        <template v-if="isLogged">
          <button
            type="button"
            :title="t('chart.edit.service')"
            class="cursor-pointer transition-colors"
            :class="isDark ? 'text-neutral-400 hover:text-neutral-100' : 'text-neutral-500 hover:text-neutral-900'"
            @click.stop="emit('edit', service.id)"
          >
            <Pencil class="w-3.5 h-3.5" />
          </button>
          <button
            type="button"
            :title="t('chart.delete.service')"
            class="cursor-pointer transition-colors"
            :class="isDark ? 'text-neutral-400 hover:text-neutral-100' : 'text-neutral-500 hover:text-neutral-900'"
            @click.stop="emit('delete', service.id)"
          >
            <Trash2 class="w-3.5 h-3.5" />
          </button>
        </template>
      </span>
      <span class="text-sm font-bold shrink-0" :class="statusTextClass">
        {{ statusLabel }}
      </span>
    </div>

    <div class="mt-2">
      <div ref="graphicRef" class="w-full overflow-x-auto">
        <svg
          class="w-full h-[34px] min-w-[768px] md:min-w-0 block"
          preserveAspectRatio="none"
          height="34"
          viewBox="0 0 448 34"
        >
          <rect
            v-for="cell in timeline.cells"
            :key="cell.date"
            height="34"
            width="3"
            rx="1.5"
            :x="cell.index * 5"
            y="0"
            :fill="cell.color"
            class="transition-opacity hover:opacity-60 cursor-pointer"
            @mouseenter="onMouseEnter(cell, $event)"
            @mouseleave="onMouseLeave"
          />
        </svg>
      </div>

      <div class="flex flex-row justify-between items-center mt-1">
        <div
          class="flex-none text-sm opacity-50"
          :class="isDark ? 'text-[#aaaaaa]' : 'text-[#333333]'"
        >
          90 {{ t('chart.days.ago') }}
        </div>
        <div
          class="flex-1 h-px mx-4 opacity-30"
          :class="isDark ? 'bg-[#aaaaaa]' : 'bg-[#333333]'"
        />
        <div
          class="flex-none text-sm"
          :class="isDark ? 'text-[#aaaaaa]' : 'text-[#333333]'"
        >
          <span>{{ timeline.uptimePercent }}</span> % {{ t('chart.online') }}
        </div>
        <div
          class="flex-1 h-px mx-4 opacity-30"
          :class="isDark ? 'bg-[#aaaaaa]' : 'bg-[#333333]'"
        />
        <div
          class="flex-none text-sm opacity-50"
          :class="isDark ? 'text-[#aaaaaa]' : 'text-[#333333]'"
        >
          {{ t('chart.today') }}
        </div>
      </div>
    </div>
  </div>
</template>
