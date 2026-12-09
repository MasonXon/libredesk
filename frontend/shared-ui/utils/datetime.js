import { differenceInMinutes, differenceInHours, differenceInDays, differenceInMonths, differenceInYears } from 'date-fns'

export function getRelativeTime (timestamp, now = new Date()) {
  try {
    const mins = differenceInMinutes(now, timestamp)
    const hours = differenceInHours(now, timestamp)
    const days = differenceInDays(now, timestamp)
    const months = differenceInMonths(now, timestamp)
    const years = differenceInYears(now, timestamp)

    if (mins === 0) return 'now'
    if (mins < 60) return `${mins}m`
    if (hours < 24) return `${hours}h`
    if (days < 31) return `${days}d`
    if (months < 12) return `${months}mo`
    return `${years}y`
  } catch (error) {
    console.error('Error parsing time', error, 'timestamp', timestamp)
    return ''
  }
}

export const formatDuration = (seconds, showSeconds = true) => {
  const totalSeconds = Math.floor(seconds)
  if (totalSeconds < 60) return `${totalSeconds}s`
  if (totalSeconds < 3600) return `${Math.floor(totalSeconds / 60)}m ${totalSeconds % 60}s`
  const hours = Math.floor(totalSeconds / 3600)
  const mins = Math.floor((totalSeconds % 3600) / 60)
  const secs = totalSeconds % 60
  return `${hours}h ${mins}m ${showSeconds ? `${secs}s` : ''}`
}

const MESSAGE_TIME_OPTIONS = { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }
const FULL_TIME_OPTIONS = { dateStyle: 'medium', timeStyle: 'short' }

// Intl keeps month names, day order and the clock in the reader's locale.
export const formatMessageTimestamp = (time, locale = 'en-US') => {
  return new Intl.DateTimeFormat(locale, MESSAGE_TIME_OPTIONS).format(new Date(time))
}

export const formatFullTimestamp = (time, locale = 'en-US') => {
  return new Intl.DateTimeFormat(locale, FULL_TIME_OPTIONS).format(new Date(time))
}

export const formatDate = (time, locale = 'en-US') => {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(new Date(time))
}
