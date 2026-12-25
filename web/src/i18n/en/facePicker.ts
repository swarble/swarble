// The words of FacePicker.tsx: picking an agent's face and color.
export const facePicker = {
  change: 'Change its face and color',
  legend: 'Its face and color',
  face: 'Face',
  /** n is the face's number in the collection: "Face 7". */
  faceNumber: (n: number) => `Face ${n}`,
  taken: 'Another agent has this face',
  color: 'Color',
  /** The colors agents wear, as a sentence says them; the picker's tooltip starts them with a capital. */
  colors: {
    blue: 'blue',
    violet: 'violet',
    teal: 'teal',
    amber: 'amber',
    rose: 'rose',
    green: 'green',
    orange: 'orange',
    slate: 'slate',
  },
  useOriginal: 'Use the ones it came with',
}
