import { useEffect, useState, type ChangeEvent, type FormEvent, type ReactNode } from 'react'
import { api, type Role, type User } from './api'
import { AlertIcon, Logo } from './icons'
import { roleWithArticle } from './roles'
import { errorText } from './ui'

// The pages before signing in: setting up a new Swarble, signing in, and
// joining by an invite link.

// Gate is the card these pages are in.
function Gate({ children, wide = false }: { children: ReactNode; wide?: boolean }) {
  return (
    <main className="gate">
      <div className={`gate-card${wide ? ' gate-wide' : ''}`}>
        <Logo size={44} />
        {children}
      </div>
    </main>
  )
}

// useForm keeps a form's fields, and whether it is being sent.
function useForm<T extends Record<string, string>>(initial: T) {
  const [form, setForm] = useState(initial)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const field = (key: keyof T) => ({
    value: form[key],
    onChange: (e: ChangeEvent<HTMLInputElement>) => setForm({ ...form, [key]: e.target.value }),
  })
  // send sends the form with f, and shows what went wrong if it fails.
  async function send(e: FormEvent, f: () => Promise<void>) {
    e.preventDefault()
    setSaving(true)
    setError('')
    try {
      await f()
    } catch (err) {
      setError(errorText(err))
      setSaving(false)
    }
  }
  return { form, field, saving, error, send }
}

// Setup sets up a new Swarble: the company's name and its owner.
export function Setup({ onDone }: { onDone: (u: User) => void }) {
  const { form, field, saving, error, send } = useForm({ company: '', name: '', email: '', password: '' })
  return (
    <Gate wide>
      <ol className="steps" aria-label="Steps">
        <li aria-current="step">
          <span className="step-dot">1</span>
          Company and admin
        </li>
        <li>
          <span className="step-dot">2</span>
          AI
        </li>
      </ol>
      <form className="form" onSubmit={(e) => send(e, async () => onDone((await api.setup(form)).user))}>
        <header>
          <h1>Set up Swarble</h1>
          <p className="muted">This server is new. You become its owner; then you invite your team. Everything you enter stays on this server.</p>
        </header>
        <label className="field">
          <span>Company name</span>
          <input {...field('company')} placeholder="e.g. Acme" required autoFocus />
          <span className="field-help">On the office wall. Every agent is told who it works for.</span>
        </label>
        <div className="field-row">
          <label className="field">
            <span>Your name</span>
            <input {...field('name')} autoComplete="name" required />
          </label>
          <label className="field">
            <span>Email</span>
            <input type="email" {...field('email')} autoComplete="email" required />
          </label>
        </div>
        <label className="field">
          <span>Password</span>
          <input type="password" {...field('password')} autoComplete="new-password" minLength={8} required />
          <span className="field-help">At least 8 characters.</span>
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="form-actions">
          <button className="primary" disabled={saving}>
            Create the admin account
          </button>
        </div>
      </form>
    </Gate>
  )
}

// SignIn signs someone in with their email and password.
export function SignIn({ company, onDone }: { company: string; onDone: (u: User) => void }) {
  const { field, saving, error, send, form } = useForm({ email: '', password: '' })
  const [forgot, setForgot] = useState(false)
  return (
    <Gate>
      <form className="form" onSubmit={(e) => send(e, async () => onDone(await api.signIn(form.email, form.password)))}>
        <header>
          <h1>Sign in{company ? ` to ${company}` : ''}</h1>
          <p className="muted">Your office of AI agents.</p>
        </header>
        <label className="field">
          <span>Email</span>
          <input type="email" {...field('email')} autoComplete="email" required autoFocus />
        </label>
        <label className="field">
          <span>Password</span>
          <input type="password" {...field('password')} autoComplete="current-password" required />
        </label>
        {error && <p className="form-error">{error}</p>}
        <button className="primary" disabled={saving}>
          Sign in
        </button>
      </form>
      <div className="gate-foot">
        {forgot ? (
          <p>
            Ask an admin for a new invite link: Swarble doesn’t send email. An admin who forgot theirs gets a new one on the
            server, in a terminal: <code>swarble password you@example.com</code>.
          </p>
        ) : (
          <button type="button" className="link-btn" onClick={() => setForgot(true)}>
            Forgot your password?
          </button>
        )}
      </div>
    </Gate>
  )
}

// Join adds a person by the invite link they opened.
export function Join({ token, onDone }: { token: string; onDone: (u: User) => void }) {
  const [invite, setInvite] = useState<{ role: Role; invited_by: string; company: string } | null>(null)
  const [failed, setFailed] = useState('')
  const { field, saving, error, send, form } = useForm({ name: '', email: '', password: '' })

  useEffect(() => {
    api.invite(token).then(setInvite, (e: Error) => setFailed(e.message))
  }, [token])

  return (
    <Gate>
      {failed ? (
        <>
          <h1>This link doesn’t work</h1>
          <p className="banner err">
            <AlertIcon /> {failed}
          </p>
          <a href="#/">Sign in instead</a>
        </>
      ) : !invite ? (
        <p className="muted">Opening the invite…</p>
      ) : (
        <form className="form" onSubmit={(e) => send(e, async () => onDone(await api.join(token, form)))}>
          <header>
            <h1>Join {invite.company || 'Swarble'}</h1>
            <p className="muted">
              {invite.invited_by || 'An admin'} invited you as {roleWithArticle(invite.role)}.
            </p>
          </header>
          <label className="field">
            <span>Your name</span>
            <input {...field('name')} autoComplete="name" required autoFocus />
          </label>
          <label className="field">
            <span>Email</span>
            <input type="email" {...field('email')} autoComplete="email" required />
          </label>
          <label className="field">
            <span>Choose a password</span>
            <input type="password" {...field('password')} autoComplete="new-password" minLength={8} required />
            <span className="field-help">At least 8 characters.</span>
          </label>
          {error && <p className="form-error">{error}</p>}
          <button className="primary" disabled={saving}>
            Create my account
          </button>
          <p className="gate-foot">
            <a href="#/">I have an account: sign in</a>
          </p>
        </form>
      )}
    </Gate>
  )
}
