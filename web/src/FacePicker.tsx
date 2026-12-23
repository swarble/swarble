import { useState } from 'react'
import { AgentFace, FaceArt, faceOf, faces, toneOf, tones, type Looks } from './avatars'
import { PenIcon } from './icons'

/** An agent's face and color, as a form has them: '' for the ones its ID gives it. */
export type LooksInput = { avatar?: string; color?: string }

// FaceButton is an agent's picture in a form, which opens the picker of
// faces and colors (FacePicker) when clicked.
export function FaceButton({ looks, open, onToggle }: { looks: Looks; open: boolean; onToggle: () => void }) {
  return (
    <button type="button" className="face-btn" onClick={onToggle} aria-expanded={open} aria-controls="face-picker" title="Change its face and color">
      <AgentFace agent={looks} size={64} />
      <span className="face-btn-edit" aria-hidden="true">
        <PenIcon size={13} />
      </span>
      <span className="visually-hidden">Change its face and color</span>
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
      <legend className="visually-hidden">Its face and color</legend>
      <span className="face-picker-label">Face</span>
      <div className={`face-picker tone-${tone}`} role="radiogroup" aria-label="Face">
        {faces.map((f) => {
          const other = taken.includes(f.id) && f.id !== face
          return (
            <button
              key={f.id}
              type="button"
              role="radio"
              aria-checked={f.id === face}
              aria-label={`Face ${Number(f.id.slice(1))}`}
              className={`face-option${other ? ' taken' : ''}`}
              title={other ? 'Another agent has this face' : undefined}
              onClick={() => onChange({ avatar: f.id, color: looks.color })}
            >
              <span className="face">
                <FaceArt face={f} />
              </span>
            </button>
          )
        })}
      </div>
      <span className="face-picker-label">Color</span>
      <div className="swatches" role="radiogroup" aria-label="Color">
        {tones.map((c) => (
          <button
            key={c}
            type="button"
            role="radio"
            aria-checked={c === tone}
            aria-label={c}
            title={c[0].toUpperCase() + c.slice(1)}
            className={`swatch tone-${c}`}
            onClick={() => onChange({ avatar: looks.avatar, color: c })}
          />
        ))}
      </div>
      <div className="face-picker-actions">
        {picked && (
          <button type="button" className="link-btn push-left" onClick={() => onChange({ avatar: '', color: '' })}>
            Use the ones it came with
          </button>
        )}
        <button type="button" className="ghost small-btn" onClick={onDone}>
          Done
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
