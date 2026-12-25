import type { ReactNode } from 'react'
import type { Integration } from './api'
import { t } from './i18n'

// The marks of the kinds of integrations, each in its service's colors, and
// whether an integration works.

/** Whether an integration works: connected, not set up, or needing attention. */
export function IntegrationBadge({ integration }: { integration: Pick<Integration, 'configured' | 'problem'> }) {
  if (integration.problem) return <span className="chip chip-err">{t.integrationMarks.needsAttention}</span>
  if (integration.configured) return <span className="chip chip-on">{t.integrationMarks.connected}</span>
  return <span className="chip">{t.integrationMarks.notSetUp}</span>
}

/** The mark of a kind of integration, in its service's colors. */
export function IntegrationLogo({ type, name }: { type: string; name: string }) {
  return (
    <span className={`tile integration-logo logo-${type}`} aria-hidden="true">
      {marks[type] ?? name.slice(0, 1)}
    </span>
  )
}

const marks: Record<string, ReactNode> = {
  // Jira's two diamonds.
  jira: (
    <svg viewBox="0 0 24 24" width={20} height={20} aria-hidden="true">
      <path d="M11.6 2.5 21.5 12.4l-3.3 3.3-6.6-6.6L5 15.7l-3.3-3.3z" fill="currentColor" opacity="0.55" />
      <path d="m11.6 8.9 3.3 3.3-3.3 3.3-3.3-3.3zM11.6 15.5l3.3 3.3-3.3 3.3-3.3-3.3z" fill="currentColor" />
    </svg>
  ),
  // GitHub's cat.
  github: (
    <svg viewBox="0 0 24 24" width={20} height={20} aria-hidden="true">
      <path
        fill="currentColor"
        d="M12 .5C5.65.5.5 5.65.5 12a11.5 11.5 0 0 0 7.86 10.92c.58.1.79-.25.79-.56v-2c-3.2.7-3.87-1.37-3.87-1.37-.52-1.33-1.28-1.69-1.28-1.69-1.05-.72.08-.7.08-.7 1.16.08 1.77 1.19 1.77 1.19 1.03 1.77 2.7 1.26 3.36.96.1-.75.4-1.26.73-1.55-2.55-.29-5.24-1.28-5.24-5.69 0-1.26.45-2.28 1.19-3.09-.12-.29-.52-1.46.11-3.05 0 0 .97-.31 3.17 1.18a11 11 0 0 1 5.77 0c2.2-1.49 3.17-1.18 3.17-1.18.63 1.59.23 2.76.11 3.05.74.81 1.19 1.83 1.19 3.09 0 4.42-2.69 5.39-5.25 5.68.41.36.78 1.06.78 2.14v3.17c0 .31.21.67.8.56A11.5 11.5 0 0 0 23.5 12C23.5 5.65 18.35.5 12 .5Z"
      />
    </svg>
  ),
  // A calendar page, for Google Calendar and Apple Calendar, each in its color.
  google_calendar: <CalendarMark />,
  caldav: <CalendarMark />,
  // Google Analytics' three bars.
  google_analytics: (
    <svg viewBox="0 0 24 24" width={20} height={20} aria-hidden="true">
      <rect x="15.5" y="3" width="5" height="18" rx="2.5" fill="#f9ab00" />
      <rect x="9.5" y="9" width="5" height="12" rx="2.5" fill="#e37400" />
      <circle cx="6" cy="18.5" r="2.5" fill="#e37400" />
    </svg>
  ),
  // An envelope.
  email: (
    <svg viewBox="0 0 24 24" width={20} height={20} aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round">
      <rect x="3" y="5" width="18" height="14" rx="2.5" />
      <path d="m3.5 6.5 8.5 6.5 8.5-6.5" />
    </svg>
  ),
  // Slack's four colored strokes, round at their ends.
  slack: (
    <svg viewBox="0 0 24 24" width={20} height={20} aria-hidden="true" fill="none" strokeWidth="3.4" strokeLinecap="round">
      <path d="M9.2 3.8v6.4" stroke="#36c5f0" />
      <path d="M3.8 14.8h6.4" stroke="#2eb67d" />
      <path d="M14.8 3.8v6.4" stroke="#2eb67d" />
      <path d="M13.8 14.8h6.4" stroke="#ecb22e" />
      <path d="M14.8 13.8v6.4" stroke="#ecb22e" />
      <path d="M3.8 9.2h6.4" stroke="#36c5f0" />
      <path d="M9.2 13.8v6.4" stroke="#e01e5a" />
      <path d="M13.8 9.2h6.4" stroke="#e01e5a" />
    </svg>
  ),
  // Telegram's paper plane on its blue.
  telegram: (
    <svg viewBox="0 0 24 24" width={20} height={20} aria-hidden="true">
      <circle cx="12" cy="12" r="10.5" fill="#29a9eb" />
      <path
        d="M6.2 11.7 16.4 7.6c.5-.2.9.1.8.7l-1.7 8.1c-.1.6-.5.7-1 .4l-2.7-2-1.3 1.3c-.2.2-.3.3-.6.3l.2-2.8 5-4.6c.2-.2 0-.3-.3-.1l-6.2 3.9-2.7-.8c-.6-.2-.6-.6.1-.8Z"
        fill="#fff"
      />
    </svg>
  ),
}

/** A calendar page. */
function CalendarMark() {
  return (
    <svg viewBox="0 0 24 24" width={20} height={20} aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
      <rect x="3.5" y="5" width="17" height="15.5" rx="2.5" />
      <path d="M3.5 10h17M8 3v4M16 3v4" />
      <path d="M8 14h2m3 0h3m-8 3h2" />
    </svg>
  )
}

/** Slack's mark, for buttons that open Slack. */
export const SlackMark = () => marks.slack
/** Telegram's mark, for buttons that open Telegram. */
export const TelegramMark = () => marks.telegram

