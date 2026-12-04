import type { DayStatus, StatusIncident } from '../types'

export interface ChartDayCell {
  index: number
  date: string
  hasData: boolean
  status: 'normal' | 'warning' | 'error' | 'unknown'
  onlinePercent: number
  color: string
  incidents: StatusIncident[]
}

export function pad2(n: number): string {
  return n < 10 ? `0${n}` : `${n}`
}

export function formatTime(unixSec: number): string {
  const d = new Date(unixSec * 1000)
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`
}

export function formatSeconds(diffSec: number): string {
  const diff = Math.max(0, Math.floor(diffSec))
  if (diff < 60) return `${diff}s`
  const mins = Math.floor(diff / 60)
  const secs = diff % 60
  if (mins < 60) return secs > 0 ? `${mins}m ${secs}s` : `${mins}m`
  const hours = Math.floor(mins / 60)
  const remMins = mins % 60
  return remMins > 0 ? `${hours}h ${remMins}m` : `${hours}h`
}

export function formatDuration(startSec: number, endSec: number | null, nowUnix: number): string {
  const end = endSec ?? nowUnix
  return formatSeconds(end - startSec)
}

/**
 * Parses "YYYY.MM.DD" into local midnight Date without browser-specific parsing quirks.
 */
export function parseYMD(ymd: string): Date {
  const [y, m, d] = ymd.split('.').map((n) => parseInt(n, 10))
  return new Date(y, (m || 1) - 1, d || 1, 0, 0, 0, 0)
}

export function formatYMD(d: Date): string {
  return `${d.getFullYear()}.${pad2(d.getMonth() + 1)}.${pad2(d.getDate())}`
}

export function addDays(ymd: string, delta: number): string {
  const d = parseYMD(ymd)
  d.setDate(d.getDate() + delta)
  return formatYMD(d)
}

function lerp(a: number, b: number, t: number): number {
  return a + (b - a) * t
}

/**
 * Returns a muted, eye-friendly color gradient from green (100%) -> amber (75%) -> red (<=50%).
 */
export function getColorByPercent(percent: number, isDark = false): string {
  const green = isDark ? [54, 155, 92] : [63, 185, 109]
  const amber = isDark ? [196, 142, 51] : [217, 164, 58]
  const red = isDark ? [194, 77, 77] : [214, 90, 90]

  let c: number[]
  if (percent >= 75) {
    const t = Math.min(1, Math.max(0, (percent - 75) / 25))
    c = [lerp(amber[0], green[0], t), lerp(amber[1], green[1], t), lerp(amber[2], green[2], t)]
  } else if (percent >= 50) {
    const t = Math.min(1, Math.max(0, (percent - 50) / 25))
    c = [lerp(red[0], amber[0], t), lerp(red[1], amber[1], t), lerp(red[2], amber[2], t)]
  } else {
    c = red
  }
  return `rgb(${Math.round(c[0])},${Math.round(c[1])},${Math.round(c[2])})`
}

/**
 * Computes merged downtime seconds within [dayStart, dayEnd] clamped to [0, 86400].
 */
export function computeDowntimeSeconds(
  incidents: StatusIncident[],
  dayYMD: string,
  nowUnix: number,
): number {
  const dayStart = Math.floor(parseYMD(dayYMD).getTime() / 1000)
  const dayEnd = dayStart + 86400
  const effectiveNow = Math.min(nowUnix, dayEnd)

  const intervals: Array<[number, number]> = []
  for (const inc of incidents) {
    if (inc.status === 'normal') continue
    const start = Math.max(inc.start, dayStart)
    const rawEnd = inc.end !== null && inc.end !== undefined ? inc.end : effectiveNow
    const end = Math.min(rawEnd, dayEnd)
    if (end > start) {
      intervals.push([start, end])
    }
  }

  if (intervals.length === 0) return 0
  intervals.sort((a, b) => a[0] - b[0])

  let total = 0
  let [curStart, curEnd] = intervals[0]
  for (let i = 1; i < intervals.length; i++) {
    const [s, e] = intervals[i]
    if (s <= curEnd) {
      curEnd = Math.max(curEnd, e)
    } else {
      total += curEnd - curStart
      curStart = s
      curEnd = e
    }
  }
  total += curEnd - curStart
  return Math.max(0, Math.min(86400, total))
}

/**
 * Builds an exact 90-day calendar-aligned array from (today - 89) to today,
 * fixing missing-day alignment and NaN/out-of-bounds uptime calculations.
 */
export function build90DayTimeline(
  data: DayStatus[],
  todayYMD: string,
  nowUnix: number,
  isDark: boolean,
): {
  cells: ChartDayCell[]
  currentStatus: 'normal' | 'warning' | 'error' | 'unknown'
  uptimePercent: string
} {
  const byDate = new Map<string, DayStatus>()
  for (const row of data) {
    byDate.set(row.date, row)
  }

  const cells: ChartDayCell[] = []
  const percents: number[] = []
  let currentStatus: 'normal' | 'warning' | 'error' | 'unknown' = 'normal'

  for (let i = 0; i < 90; i++) {
    const date = addDays(todayYMD, -(89 - i))
    const row = byDate.get(date)
    if (!row) {
      cells.push({
        index: i,
        date,
        hasData: false,
        status: 'unknown',
        onlinePercent: 100,
        color: isDark ? 'rgba(255, 255, 255, 0.3)' : '#cccccc',
        incidents: [],
      })
      continue
    }

    const incidents = (row.incident || []).filter((inc) => inc.status !== 'normal')
    const downSec = computeDowntimeSeconds(incidents, date, nowUnix)
    const onlinePercent = Math.max(0, Math.min(100, 100 - (downSec / 86400) * 100))
    percents.push(onlinePercent)
    currentStatus = row.status || 'normal'

    cells.push({
      index: i,
      date,
      hasData: true,
      status: currentStatus,
      onlinePercent,
      color: getColorByPercent(onlinePercent, isDark),
      incidents,
    })
  }

  if (percents.length === 0) {
    currentStatus = 'unknown'
  }
  const avg =
    percents.length > 0
      ? (percents.reduce((acc, v) => acc + v, 0) / percents.length).toFixed(1)
      : '100.0'

  return { cells, currentStatus, uptimePercent: avg }
}
