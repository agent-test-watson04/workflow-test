const ist = 'Asia/Kolkata'
export const money = (paise: number) => new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR' }).format(paise / 100)
export const hours = (minutes: number) => `${(minutes / 60).toLocaleString('en-IN', { maximumFractionDigits: 2 })} h`
export const displayTime = (utc: string) => new Intl.DateTimeFormat('en-IN', { timeZone: ist, dateStyle: 'medium', timeStyle: 'short' }).format(new Date(utc))
export const dayKey = (utc: string) => {
  const parts = new Intl.DateTimeFormat('en-GB', { timeZone: ist, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date(utc))
  const part = (name: string) => parts.find(item => item.type === name)?.value
  return `${part('year')}-${part('month')}-${part('day')}`
}
export function weekKey(utc: string): string {
  const parts = new Intl.DateTimeFormat('en-GB', { timeZone: ist, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date(utc))
  const value = (name: string) => Number(parts.find(part => part.type === name)?.value)
  const date = new Date(Date.UTC(value('year'), value('month') - 1, value('day')))
  const day = (date.getUTCDay() + 6) % 7
  date.setUTCDate(date.getUTCDate() - day + 3)
  const year = date.getUTCFullYear()
  const firstThursday = new Date(Date.UTC(year, 0, 4))
  firstThursday.setUTCDate(firstThursday.getUTCDate() - (firstThursday.getUTCDay() + 6) % 7 + 3)
  const week = 1 + Math.round((date.getTime() - firstThursday.getTime()) / 604800000)
  return `${year}-W${String(week).padStart(2, '0')}`
}
export const currentWeek = () => weekKey(new Date().toISOString())
export const toISTInput = (utc: string) => {
  const parts = new Intl.DateTimeFormat('en-GB', { timeZone: ist, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).formatToParts(new Date(utc))
  const part = (name: string) => parts.find(item => item.type === name)?.value
  return `${part('year')}-${part('month')}-${part('day')}T${part('hour')}:${part('minute')}`
}
export const fromISTInput = (local: string) => new Date(`${local}:00+05:30`).toISOString()
