import { useState, type FormEvent } from 'react'
import { api, type Access as AccessSettings, type Info } from './api'
import { AlertIcon } from './icons'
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
      setNotice({ ok: true, text: 'Saved. Runs from now on get it.' })
      onChanged()
    } catch (err) {
      setNotice({ ok: false, text: errorText(err) })
    }
    setBusy(false)
  }

  return (
    <section className="settings-section">
      <PageHead title="Computer access">
        What agents may do on this computer, the one Swarble runs on. Each agent gets only the tools picked for it, among
        these. Nobody is there to approve anything while an agent works: what isn’t allowed here, it doesn’t do.
      </PageHead>
      <form className="form" onSubmit={save}>
        <section className="settings-group" aria-labelledby="access-files">
          <div className="section-head">
            <h2 className="section-label" id="access-files">
              Files
            </h2>
          </div>
          <div className="card form access-card">
            <label className="check">
              <input type="radio" name="files" checked={form.files === 'workspace'} onChange={() => set({ files: 'workspace' })} />
              <span>
                <strong>In their own workspace and the company’s files only</strong>
                <small>
                  Each agent reads and writes the files of its own folder, which only it sees, and the company’s files, which
                  everyone shares: nothing else.
                </small>
              </span>
            </label>
            <label className="check">
              <input type="radio" name="files" checked={form.files === 'anywhere'} onChange={() => set({ files: 'anywhere' })} />
              <span>
                <strong>Anywhere on this computer</strong>
                <small>
                  Agents read and change any file the user that runs them can, by its full path: your projects, say. Never
                  Swarble’s own database and keys, or the other agents’ folders and workspaces; and they don’t change the
                  agents’ folders or the company memory.
                </small>
              </span>
            </label>
          </div>
        </section>

        <section className="settings-group" aria-labelledby="access-commands">
          <div className="section-head">
            <h2 className="section-label" id="access-commands">
              Commands
            </h2>
            <Switch checked={form.commands} onChange={(on) => set({ commands: on })} label="Agents run commands" hideLabel />
          </div>
          <div className={`card form access-card${form.commands ? '' : ' is-off'}`}>
            <p className="muted small">
              Agents run programs in a terminal: git, npm, python, a script of their own.{!form.commands && ' Off: they run none.'}
            </p>
            {form.commands && (
              <>
                <label className="check">
                  <input type="radio" name="sandbox" checked={form.sandbox} onChange={() => set({ sandbox: true })} />
                  <span>
                    <strong>In a sandbox</strong>
                    <small>
                      Claude Code runs them in its sandbox: they change only the agent’s workspace and the company’s files, and
                      can’t read Swarble’s database, its keys or the other agents’ folders.
                    </small>
                  </span>
                </label>
                <label className="check">
                  <input type="radio" name="sandbox" checked={!form.sandbox} onChange={() => set({ sandbox: false })} />
                  <span>
                    <strong>Without a sandbox</strong>
                    <small>As you would in a terminal: they reach the network, and change what the user that runs agents may change.</small>
                  </span>
                </label>
                <label className="field">
                  <span>Only these programs</span>
                  <input value={only} onChange={(e) => (setOnly(e.target.value), setNotice(null))} placeholder="any: or git, npm, gh" />
                  <span className="field-help">
                    Leave it empty to allow any. opencode has no sandbox: it keeps to this list, and its commands can read what
                    the user that runs agents can
                    {info.agent_user ? ` (${info.agent_user}, which can’t read Swarble’s database or keys)` : ', Swarble’s database and keys too: on a server, install.sh runs agents as a user of their own, which can’t'}
                    .
                  </span>
                </label>
              </>
            )}
          </div>
        </section>

        <section className="settings-group" aria-labelledby="access-web">
          <div className="section-head">
            <h2 className="section-label" id="access-web">
              The web
            </h2>
            <Switch checked={form.web} onChange={(on) => set({ web: on })} label="Agents use the web" hideLabel />
          </div>
          <div className={`card form access-card${form.web ? '' : ' is-off'}`}>
            <p className="muted small">Agents search the web, and read pages as text.{!form.web && ' Off: they don’t.'}</p>
            {form.web && (
              <label className="field">
                <span>Only these sites</span>
                <input value={sites} onChange={(e) => (setSites(e.target.value), setNotice(null))} placeholder="any: or github.com, *.acme.com" />
                <span className="field-help">Leave it empty for any. Searching isn’t limited, only the pages they read.</span>
              </label>
            )}
          </div>
        </section>

        <section className="settings-group" aria-labelledby="access-browser">
          <div className="section-head">
            <h2 className="section-label" id="access-browser">
              A browser
            </h2>
            <Switch checked={form.browser} onChange={(on) => set({ browser: on })} label="Agents use a browser" hideLabel />
          </div>
          <div className={`card form access-card${form.browser ? '' : ' is-off'}`}>
            <p className="muted small">
              Agents open pages in Google Chrome, click, type and take screenshots, which show in their replies. Each agent has
              a profile of its own, so what it signs in to stays signed in. It goes to any site.{!form.browser && ' Off: they have none.'}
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
                Show its window on this computer’s screen
              </label>
            )}
          </div>
        </section>

        {notice && <p className={notice.ok ? 'form-ok' : 'form-error'}>{notice.text}</p>}
        <div className="form-actions">
          <button className="primary" disabled={busy}>
            Save
          </button>
        </div>
      </form>
      <p className="muted small">
        On a server set up by install.sh, agents run as their own user, <code>swarble-agent</code>, which can’t read Swarble’s
        data. On your own computer, agents run as you: allow them only what you would let a new colleague do on it.
      </p>
    </section>
  )
}
