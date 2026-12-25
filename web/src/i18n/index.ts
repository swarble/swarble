// The UI's words, in the company's language (Settings → Company).
//
// Every piece of text people read comes from a catalog, as t.<area>.<key>:
// a string, or a function that writes the words around what it is given (a
// name, a count), so that each language can say it in its own order, with
// its own plurals and endings. English is the catalog in en/, and the one
// every other must match: TypeScript checks that a language has every
// message, with the same parameters.
//
// To add a language, see "Languages" in CONTRIBUTING.md: a catalog in a
// folder of its own (tr/, say), a line in loaders below, and the language
// in Swarble's list on the server (models.Languages).
import { en } from './en'

export type Messages = typeof en

// The catalogs other than English, by language code, loaded when a company
// picks the language, so that a page carries only the words it shows.
const loaders: Record<string, () => Promise<Messages>> = {
  // tr: () => import('./tr').then((m) => m.tr),
}

// The catalogs loaded, by language code: English always.
const loaded: { en: Messages } & Record<string, Messages | undefined> = { en }

let current = 'en'

// t is the UI's words in the language it is in now.
export const t: Messages = localized(loaded)

// localized gives words of their own, such as a module's, in the language
// the UI is in, from their catalogs by language code: English, which every
// other matches, and any other they have. A language they lack is English.
export function localized<M extends object>(catalogs: { en: M } & Record<string, M | undefined>): M {
  return new Proxy({} as M, {
    get: (_, key) => (catalogs[current] ?? catalogs.en)[key as keyof M],
    has: (_, key) => key in (catalogs[current] ?? catalogs.en),
    ownKeys: () => Reflect.ownKeys(catalogs[current] ?? catalogs.en),
    getOwnPropertyDescriptor: (_, key) => Reflect.getOwnPropertyDescriptor(catalogs[current] ?? catalogs.en, key),
  })
}

// language is the code of the language the UI is in: "en".
export const language = () => current

// hasWords says whether the UI has words in language code.
export const hasWords = (code: string) => code in loaded || code in loaders

// setLanguage puts the UI in language code, once its catalog is loaded, and
// returns the code of the language it is in: English, if it has no words in
// that one. Pages show it when they render next.
export async function setLanguage(code: string) {
  if (!(code in loaded) && code in loaders) {
    try {
      loaded[code] = await loaders[code]()
    } catch {
      // It couldn't be loaded, as after an update while the page was open: English.
    }
  }
  current = loaded[code] ? code : 'en'
  document.documentElement.lang = current
  return current
}

// browserLanguage is the first of codes that the browser asks for, by its
// person's settings, and the UI has words in; else "en". It is the language
// a new Swarble's setup starts in.
export function browserLanguage(codes: string[]) {
  for (const tag of navigator.languages ?? [navigator.language]) {
    const base = tag.toLowerCase().split('-')[0]
    const match = codes.find((c) => c.toLowerCase() === tag.toLowerCase()) ?? codes.find((c) => c.toLowerCase().split('-')[0] === base)
    if (match && hasWords(match)) return match
  }
  return 'en'
}

// locale is how numbers, dates and times are written: the browser's way for
// the UI's language (en-GB's dates for someone in Britain), or else the
// language's own.
export function locale() {
  const base = current.split('-')[0]
  return (navigator.languages ?? [navigator.language]).find((tag) => tag.toLowerCase().split('-')[0] === base) ?? current
}

// plural picks the form of a word for count n, by the rules of the UI's
// language (Intl.PluralRules): plural(3, { one: 'task', other: 'tasks' }).
// A language gives the forms it has; other is the one every language has.
export function plural(n: number, forms: Partial<Record<Intl.LDMLPluralRule, string>> & { other: string }) {
  return forms[new Intl.PluralRules(locale()).select(n)] ?? forms.other
}
