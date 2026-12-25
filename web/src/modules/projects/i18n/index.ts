// The Projects module's words, in the language the UI is in: English, and
// any other language the module has a catalog for.
import { localized } from '../../../i18n'
import { en } from './en'
export type Messages = typeof en
export const t = localized({ en })
