import { useEffect, useRef, useState, type ReactNode } from 'react'
import { t } from './i18n'
import { CloseIcon, CopyIcon } from './icons'

// Pieces that many pages share.

// Dialog is a modal, built on <dialog>: focus stays inside, and Escape
// closes it. A field marked data-autofocus gets the focus as it opens.
export function Dialog({
  title,
  onClose,
  children,
  footer,
  wide = false,
}: {
  title: ReactNode
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  wide?: boolean
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const d = ref.current
    d?.showModal()
    ;(d?.querySelector<HTMLElement>('[data-autofocus]') ?? d)?.focus()
    return () => d?.close()
  }, [])
  return (
    <dialog
      ref={ref}
      tabIndex={-1}
      className={`dialog${wide ? ' dialog-wide' : ''}`}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
    >
      <header className="dialog-header">
        <h2>{title}</h2>
        <button type="button" className="icon-btn" onClick={onClose} aria-label={t.common.close}>
          <CloseIcon />
        </button>
      </header>
      <div className="dialog-body">{children}</div>
      {footer && <footer className="dialog-footer">{footer}</footer>}
    </dialog>
  )
}

// PageHead is a page's title, what the page is for, and on its right what
// it does.
export function PageHead({ title, children, actions }: { title: ReactNode; children?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="page-head">
      <div className="page-head-text">
        <h1>{title}</h1>
        {children && <p className="muted">{children}</p>}
      </div>
      {actions && <div className="page-head-actions">{actions}</div>}
    </header>
  )
}

// Switch turns something on or off: a checkbox, drawn as a switch, with its
// label beside it (hidden, if the switch sits by what it names).
export function Switch({
  checked,
  onChange,
  label,
  hideLabel = false,
  disabled = false,
}: {
  checked: boolean
  onChange: (on: boolean) => void
  label: string
  hideLabel?: boolean
  disabled?: boolean
}) {
  return (
    <label className="switch">
      <input type="checkbox" role="switch" checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
      <span className="switch-track" aria-hidden="true">
        <span className="switch-thumb" />
      </span>
      <span className={hideLabel ? 'visually-hidden' : 'switch-label'}>{label}</span>
    </label>
  )
}

// CopyField shows text that people copy, such as a link or a code, with a
// button that copies it.
export function CopyField({ value, label, big = false }: { value: string; label: string; big?: boolean }) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
    } catch {
      setCopied(false)
    }
  }
  return (
    <div className={`copy-field${big ? ' copy-field-big' : ''}`}>
      <input value={value} readOnly aria-label={label} className="mono" onFocus={(e) => e.target.select()} />
      <button type="button" className="ghost" onClick={copy}>
        <CopyIcon /> {copied ? t.ui.copied : t.ui.copy}
      </button>
    </div>
  )
}

// useStored is a value kept in this browser under key, one of allowed.
export function useStored<T extends string>(key: string, allowed: readonly T[], fallback: T) {
  const [value, setValue] = useState<T>(() => {
    try {
      const v = localStorage.getItem(key) as T | null
      return v && allowed.includes(v) ? v : fallback
    } catch {
      return fallback
    }
  })
  const set = (v: T) => {
    setValue(v)
    try {
      localStorage.setItem(key, v)
    } catch {
      // storage unavailable: it lasts as long as the page
    }
  }
  return [value, set] as const
}

// errorText is what went wrong, for the person looking.
export const errorText = (err: unknown) => (err instanceof Error ? err.message : t.ui.unreachable)
