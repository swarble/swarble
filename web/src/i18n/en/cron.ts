// The words of cron.ts: when a schedule runs, said in words, and when its
// next run comes.

// ordinal writes a day of the month as English counts it: "1st", "22nd".
const ordinal = (n: number) => `${n}${n % 10 === 1 && n !== 11 ? 'st' : n % 10 === 2 && n !== 12 ? 'nd' : n % 10 === 3 && n !== 13 ? 'rd' : 'th'}`

export const cron = {
  // When a schedule runs (describeCron). time is "HH:MM".
  /** Every n minutes, hours or days. */
  every: {
    minutes: (n: number) => (n === 1 ? 'Every minute' : `Every ${n} minutes`),
    hours: (n: number) => (n === 1 ? 'Every hour' : `Every ${n} hours`),
    days: (n: number) => (n === 1 ? 'Every day' : `Every ${n} days`),
  },
  daily: (time: string) => `Every day at ${time}`,
  weekdays: (time: string) => `Weekdays at ${time}`,
  /** weekday is the day's name, as Intl writes it: "Monday". */
  weekly: (weekday: string, time: string) => `Every ${weekday} at ${time}`,
  /** day is the day of the month, 1 to 28. */
  monthly: (day: number, time: string) => `On the ${ordinal(day)} of each month at ${time}`,
  /** expr is a cron expression of one's own. */
  custom: (expr: string) => `Cron ${expr}`,

  // When the next run comes (until), from now. time is "HH:MM".
  inAMoment: 'in a moment',
  inMinutes: (n: number) => `in ${n} min`,
  inHours: (n: number) => `in ${n} h`,
  todayAt: (time: string) => `today at ${time}`,
  tomorrowAt: (time: string) => `tomorrow at ${time}`,
  /** day is the date, as Intl writes it: "Mon, Dec 21". */
  dayAt: (day: string, time: string) => `${day} at ${time}`,
}
