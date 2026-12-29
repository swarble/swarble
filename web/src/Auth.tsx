import { useEffect, useState, type ChangeEvent, type FormEvent, type ReactNode } from 'react'
import { api, type Language, type Role, type User } from './api'
import { FirstAgent } from './FirstAgent'
import { SetupAI, type Thinks } from './Providers'
import { useInfo } from './useInfo'
import { setLanguage, t } from './i18n'
import { AlertIcon, CheckIcon, Logo } from './icons'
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
    onChange: (e: ChangeEvent<HTMLInputElement | HTMLSelectElement>) => setForm({ ...form, [key]: e.target.value }),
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
  return { form, setForm, field, saving, error, send }
}

// codeShape is what a setup code looks like: ten letters and digits.
const codeShape = 'XXXXX-XXXXX' // i18n-ignore

// Setup sets up a new Swarble, in steps: the company (its name, and its
// language, which the page turns to as soon as it is picked); its owner's
// admin account, which signs them in; what agents think with, a simpler
// Settings → AI; and the first agent, the office manager, whose name and
// face the owner picks. The last two can be skipped. onDone opens the
// office. askCode asks for the setup code with the admin account: Swarble
// isn't opened on the computer it runs on.
export function Setup({
  languages,
  language,
  askCode,
  onDone,
}: {
  languages: Language[]
  language: string
  askCode: boolean
  onDone: (u: User) => void
}) {
  const { form, setForm, field, saving, error, send } = useForm({ company: '', language, name: '', email: '', password: '', setup_code: '' })
  const [step, setStep] = useState<1 | 2 | 3 | 4>(1)
  // The owner, once the admin account is made; and what agents can run on.
  const [owner, setOwner] = useState<User | null>(null)
  const [info, reloadInfo] = useInfo()
  const [thinks, setThinks] = useState<Thinks | null>(null)
  useEffect(() => {
    if (owner) reloadInfo()
  }, [owner, reloadInfo])
  return (
    <Gate wide>
      <ol className="steps" aria-label={t.auth.steps}>
        {[t.auth.stepCompany, t.auth.stepAdmin, t.auth.stepAI, t.auth.stepAgent].map((label, i) => (
          <li key={label} aria-current={step === i + 1 ? 'step' : undefined} className={step > i + 1 ? 'done' : undefined}>
            <span className="step-dot">{step > i + 1 ? <CheckIcon size={13} /> : i + 1}</span>
            {label}
          </li>
        ))}
      </ol>
      {step === 1 ? (
        <form
          className="form"
          onSubmit={(e) => {
            e.preventDefault()
            setStep(2)
          }}
        >
          <header>
            <h1>{t.auth.setupTitle}</h1>
            <p className="muted">{t.auth.setupAbout}</p>
          </header>
          <label className="field">
            <span>{t.auth.companyName}</span>
            <input {...field('company')} placeholder={t.auth.companyExample} required autoFocus />
            <span className="field-help">{t.auth.companyHelp}</span>
          </label>
          <LanguageField
            languages={languages}
            value={form.language}
            help={t.auth.languageHelp}
            onChange={async (code) => {
              await setLanguage(code)
              setForm({ ...form, language: code })
            }}
          />
          <div className="form-actions">
            <button className="primary">{t.auth.next}</button>
          </div>
        </form>
      ) : step === 3 ? (
        <div className="form">
          <header>
            <h1>{t.auth.aiTitle}</h1>
            <p className="muted">{t.auth.aiAbout}</p>
          </header>
          <SetupAI
            info={info}
            onChanged={reloadInfo}
            onDone={(picked) => {
              setThinks(picked)
              setStep(4)
            }}
          />
        </div>
      ) : step === 4 ? (
        <FirstAgent info={info} company={form.company} thinks={thinks} onDone={() => owner && onDone(owner)} />
      ) : (
        <form
          className="form"
          onSubmit={(e) =>
            send(e, async () => {
              setOwner((await api.setup(form)).user)
              setStep(3)
            })
          }
        >
          <header>
            <h1>{t.auth.adminTitle}</h1>
            <p className="muted">{t.auth.adminAbout(form.company)}</p>
          </header>
          {askCode && (
            <label className="field">
              <span>{t.auth.setupCode}</span>
              <input {...field('setup_code')} autoComplete="off" spellCheck={false} placeholder={codeShape} required autoFocus />
              <span className="field-help">{t.auth.setupCodeHelp}</span>
            </label>
          )}
          <label className="field">
            <span>{t.auth.yourName}</span>
            <input {...field('name')} autoComplete="name" required autoFocus={!askCode} />
          </label>
          <label className="field">
            <span>{t.auth.email}</span>
            <input type="email" {...field('email')} autoComplete="email" required />
          </label>
          <label className="field">
            <span>{t.auth.password}</span>
            <input type="password" {...field('password')} autoComplete="new-password" minLength={8} required />
            <span className="field-help">{t.auth.passwordHelp}</span>
          </label>
          {error && <p className="form-error">{error}</p>}
          <div className="form-actions">
            <button type="button" className="ghost" onClick={() => setStep(1)} disabled={saving}>
              {t.auth.back}
            </button>
            <button className="primary" disabled={saving}>
              {t.auth.createAdmin}
            </button>
          </div>
        </form>
      )}
    </Gate>
  )
}

// LanguageField picks the company's language, of languages: Swarble's
// screens are in it, and its agents write in it. Each is named in itself;
// help says what picking one does.
export function LanguageField({
  languages,
  value,
  onChange,
  help,
  disabled = false,
}: {
  languages: Language[]
  value: string
  onChange: (code: string) => void
  help: string
  disabled?: boolean
}) {
  return (
    <label className="field">
      <span>{t.auth.language}</span>
      <select value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled}>
        {languages.map((l) => (
          <option key={l.code} value={l.code}>
            {l.native}
          </option>
        ))}
      </select>
      <span className="field-help">{help}</span>
    </label>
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
          <h1>{company ? t.auth.signInTo(company) : t.auth.signIn}</h1>
          <p className="muted">{t.auth.signInAbout}</p>
        </header>
        <label className="field">
          <span>{t.auth.email}</span>
          <input type="email" {...field('email')} autoComplete="email" required autoFocus />
        </label>
        <label className="field">
          <span>{t.auth.password}</span>
          <input type="password" {...field('password')} autoComplete="current-password" required />
        </label>
        {error && <p className="form-error">{error}</p>}
        <button className="primary" disabled={saving}>
          {t.auth.signIn}
        </button>
      </form>
      <div className="gate-foot">
        {forgot ? (
          <p>
            {/* i18n-ignore: a command, the same in every language */}
            {t.auth.forgotHelp(<code>swarble password you@example.com</code>)}
          </p>
        ) : (
          <button type="button" className="link-btn" onClick={() => setForgot(true)}>
            {t.auth.forgot}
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
          <h1>{t.auth.linkBroken}</h1>
          <p className="banner err">
            <AlertIcon /> {failed}
          </p>
          <a href="#/">{t.auth.signInInstead}</a>
        </>
      ) : !invite ? (
        <p className="muted">{t.auth.openingInvite}</p>
      ) : (
        <form className="form" onSubmit={(e) => send(e, async () => onDone(await api.join(token, form)))}>
          <header>
            {/* i18n-ignore: the name of a company that has none yet is Swarble's */}
            <h1>{t.auth.join(invite.company || 'Swarble')}</h1>
            <p className="muted">{t.auth.invitedYou(invite.invited_by || t.auth.anAdmin, roleWithArticle(invite.role))}</p>
          </header>
          <label className="field">
            <span>{t.auth.yourName}</span>
            <input {...field('name')} autoComplete="name" required autoFocus />
          </label>
          <label className="field">
            <span>{t.auth.email}</span>
            <input type="email" {...field('email')} autoComplete="email" required />
          </label>
          <label className="field">
            <span>{t.auth.choosePassword}</span>
            <input type="password" {...field('password')} autoComplete="new-password" minLength={8} required />
            <span className="field-help">{t.auth.passwordHelp}</span>
          </label>
          {error && <p className="form-error">{error}</p>}
          <button className="primary" disabled={saving}>
            {t.auth.createAccount}
          </button>
          <p className="gate-foot">
            <a href="#/">{t.auth.haveAccount}</a>
          </p>
        </form>
      )}
    </Gate>
  )
}
