import { useState } from 'react'
import { AgentFace, FaceArt, faceOf, faces, toneOf, tones, type Looks } from './avatars'
import { locale, t } from './i18n'
import { PenIcon } from './icons'

/** An agent's face and color, as a form has them: '' for the ones its ID gives it. */
export type LooksInput = { avatar?: string; color?: string }

// FaceButton is an agent's picture in a form, which opens the picker of
// faces and colors (FacePicker) when clicked.
export function FaceButton({ looks, open, onToggle }: { looks: Looks; open: boolean; onToggle: () => void }) {
  return (
    <button type="button" className="face-btn" onClick={onToggle} aria-expanded={open} aria-controls="face-picker" title={t.facePicker.change}>
      <AgentFace agent={looks} size={64} />
      <span className="face-btn-edit" aria-hidden="true">
        <PenIcon size={13} />
      </span>
      <span className="visually-hidden">{t.facePicker.change}</span>
    </button>
  )
}

// FacePicker picks an agent's face and color. taken are the faces other
// agents wear: they show dimmed, and can still be picked. Until someone
// picks, both come from the agent's ID; "Use the ones it came with" goes
// back to those.
export function FacePicker({ looks, taken = [], onChange, onDone }: { looks: Looks; taken?: string[]; onChange: (l: LooksInput) => void; onDone: () => void }) {
  const face = faceOf(looks).id
  const tone = toneOf(looks)
  const picked = !!(looks.avatar || looks.color)
  return (
    <fieldset className="face-picker-box" id="face-picker">
      <legend className="visually-hidden">{t.facePicker.legend}</legend>
      <span className="face-picker-label">{t.facePicker.face}</span>
      <div className={`face-picker tone-${tone}`} role="radiogroup" aria-label={t.facePicker.face}>
        {faces.map((f) => {
          const other = taken.includes(f.id) && f.id !== face
          return (
            <button
              key={f.id}
              type="button"
              role="radio"
              aria-checked={f.id === face}
              aria-label={t.facePicker.faceNumber(Number(f.id.slice(1)))}
              className={`face-option${other ? ' taken' : ''}`}
              title={other ? t.facePicker.taken : undefined}
              onClick={() => onChange({ avatar: f.id, color: looks.color })}
            >
              <span className="face">
                <FaceArt face={f} />
              </span>
            </button>
          )
        })}
      </div>
      <span className="face-picker-label">{t.facePicker.color}</span>
      <div className="swatches" role="radiogroup" aria-label={t.facePicker.color}>
        {tones.map((c) => {
          const name = t.facePicker.colors[c]
          return (
            <button
              key={c}
              type="button"
              role="radio"
              aria-checked={c === tone}
              aria-label={name}
              title={name[0].toLocaleUpperCase(locale()) + name.slice(1)}
              className={`swatch tone-${c}`}
              onClick={() => onChange({ avatar: looks.avatar, color: c })}
            />
          )
        })}
      </div>
      <div className="face-picker-actions">
        {picked && (
          <button type="button" className="link-btn push-left" onClick={() => onChange({ avatar: '', color: '' })}>
            {t.facePicker.useOriginal}
          </button>
        )}
        <button type="button" className="ghost small-btn" onClick={onDone}>
          {t.common.done}
        </button>
      </div>
    </fieldset>
  )
}

// useFacePicker is whether a form's face picker is open, and a way to open
// or close it.
export function useFacePicker() {
  const [open, setOpen] = useState(false)
  return { open, toggle: () => setOpen((o) => !o), close: () => setOpen(false) }
}
