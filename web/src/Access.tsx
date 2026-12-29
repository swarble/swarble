import { useState, type FormEvent } from 'react'
import { api, type Access as AccessSettings, type Info } from './api'
import { t } from './i18n'
import { AlertIcon, CheckIcon } from './icons'
import { errorText, PageHead, Switch } from './ui'

// list turns what an admin types, names apart by commas or spaces, into a
// list; and back.
const list = (typed: string) => typed.split(/[\s,]+/).filter(Boolean)

// Access is the admins' section of what agents may do on this computer:
// where they read and write files, which commands they run, which sites
// they read, and whether they have a browser. Each agent picks its tools
// among those allowed here. onChanged tells the office.
export function Access({ info, onChanged }: { info: Info; onChanged: () => void }) {
  const [form, setForm] = useState<AccessSettings>(info.access)
  const [only, setOnly] = useState(info.access.only.join(', '))
  const [sites, setSites] = useState(info.access.sites.join(', '))
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null)
  const set = (change: Partial<AccessSettings>) => {
    setForm({ ...form, ...change })
    setNotice(null)
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setNotice(null)
    try {
      const saved = await api.setAccess({ ...form, only: list(only), sites: list(sites) })
      setForm(saved)
      setOnly(saved.only.join(', '))
      setSites(saved.sites.join(', '))
      setNotice({ ok: true, text: t.access.saved })
      onChanged()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  return (
    <section className="settings-section">
      <PageHead title={t.access.title}>{t.access.about}</PageHead>
      <form className="form" onSubmit={save}>
        <section className="settings-group" aria-labelledby="access-files">
          <div className="section-head">
            <h2 className="section-label" id="access-files">
              {t.access.files.title}
            </h2>
          </div>
          <div className="card form access-card">
            <label className="check">
              <input type="radio" name="files" checked={form.files === 'workspace'} onChange={() => set({ files: 'workspace' })} />
              <span>
                <strong>
                  {t.access.files.workspace} <span className="chip">{t.access.recommended}</span>
                </strong>
                <small>{t.access.files.workspaceAbout}</small>
              </span>
            </label>
            <label className="check">
              <input type="radio" name="files" checked={form.files === 'anywhere'} onChange={() => set({ files: 'anywhere' })} />
              <span>
                <strong>{t.access.files.anywhere}</strong>
                <small>{t.access.files.anywhereAbout}</small>
              </span>
            </label>
          </div>
        </section>

        <section className="settings-group" aria-labelledby="access-commands">
          <div className="section-head">
            <h2 className="section-label" id="access-commands">
              {t.access.commands.title}
            </h2>
            <Switch checked={form.commands} onChange={(on) => set({ commands: on })} label={form.commands ? t.access.allowed : t.access.notAllowed} />
          </div>
          <div className={`card form access-card${form.commands ? '' : ' is-off'}`}>
            <p className="muted small">
              {t.access.commands.about}
              {!form.commands && ` ${t.access.commands.off}`}
            </p>
            {form.commands && (
              <>
                <label className="check">
                  <input type="radio" name="sandbox" checked={form.sandbox} onChange={() => set({ sandbox: true })} />
                  <span>
                    <strong>
                      {t.access.commands.sandbox} <span className="chip">{t.access.recommended}</span>
                    </strong>
                    <small>{t.access.commands.sandboxAbout}</small>
                  </span>
                </label>
                <label className="check">
                  <input type="radio" name="sandbox" checked={!form.sandbox} onChange={() => set({ sandbox: false })} />
                  <span>
                    <strong>{t.access.commands.noSandbox}</strong>
                    <small>{t.access.commands.noSandboxAbout}</small>
                  </span>
                </label>
                <label className="field">
                  <span>{t.access.commands.only}</span>
                  <input value={only} onChange={(e) => (setOnly(e.target.value), setNotice(null))} placeholder={t.access.commands.onlyExample} />
                  <span className="field-help">{t.access.commands.onlyHelp}</span>
                </label>
              </>
            )}
          </div>
        </section>

        <section className="settings-group" aria-labelledby="access-web">
          <div className="section-head">
            <h2 className="section-label" id="access-web">
              {t.access.web.title}
            </h2>
            <Switch checked={form.web} onChange={(on) => set({ web: on })} label={form.web ? t.access.allowed : t.access.notAllowed} />
          </div>
          <div className={`card form access-card${form.web ? '' : ' is-off'}`}>
            <p className="muted small">
              {t.access.web.about}
              {!form.web && ` ${t.access.web.off}`}
            </p>
            {form.web && (
              <label className="field">
                <span>{t.access.web.only}</span>
                <input value={sites} onChange={(e) => (setSites(e.target.value), setNotice(null))} placeholder={t.access.web.onlyExample} />
                <span className="field-help">{t.access.web.onlyHelp}</span>
              </label>
            )}
          </div>
        </section>

        <section className="settings-group" aria-labelledby="access-browser">
          <div className="section-head">
            <h2 className="section-label" id="access-browser">
              {t.access.browser.title}
            </h2>
            <Switch checked={form.browser} onChange={(on) => set({ browser: on })} label={form.browser ? t.access.allowed : t.access.notAllowed} />
          </div>
          <div className={`card form access-card${form.browser ? '' : ' is-off'}`}>
            <p className="muted small">
              {t.access.browser.about}
              {!form.browser && ` ${t.access.browser.off}`}
            </p>
            {form.browser && info.browser_problem && (
              <p className="banner">
                <AlertIcon />
                <span>{info.browser_problem}</span>
              </p>
            )}
            {form.browser && (
              <label className="check">
                <input type="checkbox" checked={form.browser_window} onChange={(e) => set({ browser_window: e.target.checked })} />
                {t.access.browser.showWindow}
              </label>
            )}
          </div>
        </section>

        <RunnersTable info={info} />

        {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
        <div className="form-actions">
          <button className="primary" disabled={busy}>
            {t.common.save}
          </button>
        </div>
      </form>
    </section>
  )
}

// RunnersTable says, folded, how each runner keeps to what the page allows:
// they don't all keep to all of it.
function RunnersTable({ info }: { info: Info }) {
  const r = t.access.runners
  const yes = (
    <span className="access-yes">
      <CheckIcon size={13} /> {r.yes}
    </span>
  )
  const name = (id: string) => info.runners.find((x) => x.id === id)?.name ?? id
  const rows = [
    { rule: r.sandbox, claude: yes, codex: yes, opencode: r.opencodeSandbox },
    { rule: r.keys, claude: yes, codex: r.onServer, opencode: r.onServer },
    { rule: r.programs, claude: yes, codex: r.codexPrograms, opencode: yes },
    { rule: r.sites, claude: yes, codex: r.codexSites, opencode: yes },
  ]
  return (
    <details className="card access-runners">
      <summary>{r.title}</summary>
      <div className="access-table-wrap">
        <table className="access-table">
          <thead>
            <tr>
              <th scope="col">{r.rule}</th>
              <th scope="col">{name('claude')}</th>
              <th scope="col">{name('codex')}</th>
              <th scope="col">{name('opencode')}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.rule}>
                <th scope="row">{row.rule}</th>
                <td>{row.claude}</td>
                <td>{row.codex}</td>
                <td>{row.opencode}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="muted small">{r.note(<code>swarble-agent</code>) /* i18n-ignore */}</p>
    </details>
  )
}
