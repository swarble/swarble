// A schedule's frequency as its form edits it, and the cron expression the
// server keeps: every n minutes, hours or days; every day, on weekdays, every
// week or every month at a time; or a cron expression of one's own.
import { locale, t } from './i18n'

export type Frequency = {
  kind: 'every' | 'daily' | 'weekdays' | 'weekly' | 'monthly' | 'custom'
  every: number // for every: how many units between runs
  unit: 'minutes' | 'hours' | 'days'
  time: string // HH:MM, for daily, weekdays, weekly and monthly
  weekday: number // 0 is Sunday, for weekly
  day: number // 1 to 28, for monthly
  custom: string // a cron expression, for custom
}

// weekdays are the names of the days of the week, from Sunday, in the UI's
// language: "Sunday", "Monday"... (1 January 2023 was a Sunday.)
export function weekdays() {
  const name = new Intl.DateTimeFormat(locale(), { weekday: 'long', timeZone: 'UTC' })
  return Array.from({ length: 7 }, (_, i) => name.format(new Date(Date.UTC(2023, 0, 1 + i))))
}

export const defaultFrequency: Frequency = { kind: 'daily', every: 30, unit: 'minutes', time: '09:00', weekday: 1, day: 1, custom: '0 9 * * *' }

// maxEvery is the most minutes, hours or days "every" takes.
export const maxEvery = { minutes: 720, hours: 168, days: 31 }

// everyCron is a run every n minutes, hours or days. Intervals that divide
// the hour, or the day, stay on the clock (:00, :15, :30); the others count
// from when the schedule is saved, and then from each run.
function everyCron(n: number, unit: Frequency['unit']): string {
  if (unit === 'days') return n === 1 ? '0 0 * * *' : `@every ${n * 24}h` // i18n-ignore: cron expressions
  if (unit === 'minutes') {
    if (n === 1) return '* * * * *'
    if (n < 60 && 60 % n === 0) return `*/${n} * * * *`
    if (n % 60 === 0) return everyCron(n / 60, 'hours')
    return `@every ${n}m` // i18n-ignore
  }
  if (n === 1) return '0 * * * *'
  if (n < 24 && 24 % n === 0) return `0 */${n} * * *`
  return `@every ${n}h` // i18n-ignore
}

// everyOk reports whether f's "every" is a whole number in range.
export const everyOk = (f: Frequency) => f.kind !== 'every' || (Number.isInteger(f.every) && f.every >= 1 && f.every <= maxEvery[f.unit])

export function toCron(f: Frequency): string {
  const [h, m] = f.time.split(':').map((n) => Number(n) || 0)
  switch (f.kind) {
    case 'every':
      return everyCron(Math.max(1, Math.round(f.every) || 1), f.unit)
    case 'daily':
      return `${m} ${h} * * *`
    case 'weekdays':
      return `${m} ${h} * * 1-5`
    case 'weekly':
      return `${m} ${h} * * ${f.weekday}`
    case 'monthly':
      return `${m} ${h} ${f.day} * *`
    case 'custom':
      return f.custom.trim().replace(/\s+/g, ' ')
  }
}

const pad = (n: string) => n.padStart(2, '0')

// fromCron reads a cron expression back into the form's shape.
export function fromCron(expr: string): Frequency {
  const e = expr.trim()
  const base = { ...defaultFrequency, custom: e }
  const every = (n: number, unit: Frequency['unit']): Frequency => ({ ...base, kind: 'every', every: n, unit })
  if (e === '0 * * * *' || e === '@hourly') return every(1, 'hours')
  if (e === '* * * * *') return every(1, 'minutes')
  if (e === '@daily' || e === '@midnight') return { ...base, kind: 'daily', time: '00:00' }
  let m = /^@every\s+(\d+)([mh])$/.exec(e)
  if (m && Number(m[1]) > 0) {
    const n = Number(m[1])
    if (m[2] === 'h' && n % 24 === 0 && n >= 48) return every(n / 24, 'days')
    return every(n, m[2] === 'm' ? 'minutes' : 'hours')
  }
  if ((m = /^\*\/(\d+) \* \* \* \*$/.exec(e))) return every(Number(m[1]), 'minutes')
  if ((m = /^0 \*\/(\d+) \* \* \*$/.exec(e))) return every(Number(m[1]), 'hours')
  const parts = e.split(/\s+/)
  if (parts.length !== 5 || !/^\d+$/.test(parts[0]) || !/^\d+$/.test(parts[1]) || parts[3] !== '*') {
    return { ...base, kind: 'custom' }
  }
  const time = `${pad(parts[1])}:${pad(parts[0])}`
  if (/^\d+$/.test(parts[2]) && Number(parts[2]) <= 28 && parts[4] === '*') return { ...base, kind: 'monthly', time, day: Number(parts[2]) }
  if (parts[2] !== '*') return { ...base, kind: 'custom' }
  if (parts[4] === '*') return { ...base, kind: 'daily', time }
  if (parts[4] === '1-5') return { ...base, kind: 'weekdays', time }
  if (/^[0-6]$/.test(parts[4])) return { ...base, kind: 'weekly', time, weekday: Number(parts[4]) }
  return { ...base, kind: 'custom' }
}

// describeCron says when a schedule runs: "Every 15 minutes", "Every day at
// 09:00", "Weekdays at 08:30", "On the 1st of each month at 09:00".
export function describeCron(expr: string): string {
  const f = fromCron(expr)
  switch (f.kind) {
    case 'every':
      return t.cron.every[f.unit](f.every)
    case 'daily':
      return t.cron.daily(f.time)
    case 'weekdays':
      return t.cron.weekdays(f.time)
    case 'weekly':
      return t.cron.weekly(weekdays()[f.weekday], f.time)
    case 'monthly':
      return t.cron.monthly(f.day, f.time)
    case 'custom':
      return t.cron.custom(expr)
  }
}

// browserTimezone is the time zone of this browser, e.g. "Europe/Istanbul".
export const browserTimezone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'

// timezones are the time zones to pick from: this browser's knows them all.
export const timezones: string[] = (() => {
  try {
    return (Intl as unknown as { supportedValuesOf: (k: string) => string[] }).supportedValuesOf('timeZone') // i18n-ignore: a key of Intl
  } catch {
    return ['UTC']
  }
})()

// scheduleText says when a schedule runs, with its time zone when it isn't
// this browser's: "Weekdays at 09:00 (Europe/London)".
export function scheduleText(s: { cron: string; timezone: string }) {
  const tz = s.timezone && s.timezone !== browserTimezone() && fromCron(s.cron).kind !== 'every' ? ` (${s.timezone})` : ''
  return `${describeCron(s.cron)}${tz}`
}

// until says when ms comes: "in 5 min", "in 3 h", "tomorrow at 09:00",
// "Mon 21 Dec at 09:00".
export function until(ms: number) {
  const s = Math.round((ms - Date.now()) / 1000)
  if (s < 60) return t.cron.inAMoment
  if (s < 3600) return t.cron.inMinutes(Math.round(s / 60))
  const at = new Date(ms)
  const time = at.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
  const today = new Date()
  const tomorrow = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 1)
  if (at.toDateString() === today.toDateString()) return s < 6 * 3600 ? t.cron.inHours(Math.round(s / 3600)) : t.cron.todayAt(time)
  if (at.toDateString() === tomorrow.toDateString()) return t.cron.tomorrowAt(time)
  return t.cron.dayAt(at.toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'short' }), time)
}
