// Finds text in the UI's code that people would read but that isn't in the
// language catalogs (src/i18n): words between tags, the words of attributes
// such as title and placeholder, and strings that read as a sentence or a
// label. Each must come from the catalogs, as t.<area>.<key>, so that the
// UI can be in another language.
//
//   npm run i18n:check
//
// It exits 1 if it finds any. A line that must keep its words as they are,
// such as a brand or an example of code, says so with a comment on it, or on
// the line before:  // i18n-ignore
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseAst } from 'vite'

const src = fileURLToPath(new URL('../src', import.meta.url))
// The catalogs themselves, and what only developers read.
const skipped = [/(^|\/)i18n\//, /\.d\.ts$/, /^office\/sounds\.ts$/, /^office\/room\.ts$/, /^office\/panzoom\.ts$/]
// The attributes whose words people read or hear.
const readAttrs = new Set(['title', 'placeholder', 'aria-label', 'aria-description', 'alt', 'label', 'aria-placeholder', 'aria-roledescription'])

const files = []
;(function walk(dir) {
  for (const name of readdirSync(dir)) {
    const path = join(dir, name)
    if (statSync(path).isDirectory()) walk(path)
    else if (/\.(ts|tsx)$/.test(name) && !skipped.some((re) => re.test(relative(src, path)))) files.push(path)
  }
})(src)

// reads says whether s has words people read: a letter, and not only a
// name in code (a class, a key, an ID, a path).
const hasWords = (s) => /\p{L}/u.test(s)
const looksLikeText = (s) => {
  const v = s.trim()
  if (!hasWords(v)) return false
  if (/^[a-z0-9_.:/#?=&%@+-]+$/.test(v)) return false // ids, keys, paths, classes
  if (/^[a-z0-9-]+( [a-z0-9-]+)*$/.test(v) && !/ /.test(v)) return false
  if (/^([a-z0-9-]+ )*[a-z0-9-]+$/.test(v) && /-/.test(v)) return false // "card form", "btn-ghost small"
  if (/^[A-Z0-9_]+$/.test(v)) return false // GET, POST, constants
  if (/^(https?:|mailto:|data:|\/|\.\/|#\/)/.test(v)) return false
  if (/^[MmLlHhVvCcSsQqTtAaZz][\d\s.,MmLlHhVvCcSsQqTtAaZz-]*$/.test(v)) return false // an SVG path
  if (/^(translate|rotate|scale|matrix|rgba?|hsla?|var|calc|url)\(/.test(v)) return false // CSS and SVG values
  return /\p{Lu}\p{Ll}/u.test(v) || / /.test(v) || /[.!?…:]$/.test(v)
}

let found = 0
for (const file of files) {
  const code = readFileSync(file, 'utf8')
  const lines = code.split('\n')
  const lineOf = (pos) => code.slice(0, pos).split('\n').length
  const ignored = (line) => /i18n-ignore/.test(lines[line - 1] ?? '') || /i18n-ignore/.test(lines[line - 2] ?? '')
  let ast
  try {
    ast = parseAst(code, { lang: file.endsWith('.tsx') ? 'tsx' : 'ts' }, file)
  } catch (err) {
    console.error(`${relative(src, file)}: can't be read: ${err.message}`)
    process.exitCode = 1
    continue
  }
  const report = (node, text) => {
    const line = lineOf(node.start)
    if (ignored(line)) return
    found++
    console.log(`${relative(src, file)}:${line}  ${JSON.stringify(text.trim().replace(/\s+/g, ' ').slice(0, 90))}`)
  }
  // visit walks the tree; parent is the node above, and key the field of
  // it the node is in.
  const visit = (node, parent, key) => {
    if (!node || typeof node.type !== 'string') return
    switch (node.type) {
      case 'ImportDeclaration':
      case 'ExportAllDeclaration':
      case 'TSTypeAnnotation':
      case 'TSTypeAliasDeclaration':
      case 'TSInterfaceDeclaration':
      case 'TSLiteralType':
        return
      case 'JSXText':
        if (hasWords(node.value)) report(node, node.value)
        return
      case 'JSXAttribute': {
        const name = node.name?.name
        if (readAttrs.has(name) && node.value?.type === 'Literal' && typeof node.value.value === 'string' && hasWords(node.value.value))
          report(node, node.value.value)
        if (node.value?.type === 'JSXExpressionContainer') visit(node.value, node, 'value')
        return
      }
      case 'Literal':
        if (typeof node.value === 'string' && looksLikeText(node.value) && !isCodeName(parent, key)) report(node, node.value)
        return
      case 'TemplateLiteral': {
        const text = node.quasis.map((q) => q.value.cooked ?? '').join(' ')
        if (looksLikeText(text) && /\p{L}{2,}/u.test(node.quasis.map((q) => q.value.cooked ?? '').join('')) && !isCodeName(parent, key))
          report(node, node.quasis.map((q) => q.value.cooked).join('…'))
        for (const e of node.expressions) visit(e, node, 'expressions')
        return
      }
    }
    for (const k of Object.keys(node)) {
      if (k === 'start' || k === 'end' || k === 'type') continue
      const v = node[k]
      if (Array.isArray(v)) v.forEach((c) => visit(c, node, k))
      else if (v && typeof v === 'object') visit(v, node, k)
    }
  }
  visit(ast, null, '')
}

// isCodeName says whether a string, in field key of parent, is a name in
// code rather than words: an object's key, a comparison's other side, a
// case, an argument of a call that takes names (a key, an event, a selector).
function isCodeName(parent, key) {
  if (!parent) return false
  if (parent.type === 'Property' && key === 'key') return true
  if (parent.type === 'BinaryExpression' && ['===', '!==', '==', '!=', 'in'].includes(parent.operator)) return true
  if (parent.type === 'SwitchCase') return true
  if (parent.type === 'MemberExpression' && key === 'property') return true
  if (parent.type === 'CallExpression' && parent.callee?.type === 'MemberExpression') {
    const m = parent.callee.property?.name
    if (['addEventListener', 'removeEventListener', 'querySelector', 'querySelectorAll', 'getItem', 'setItem', 'removeItem', 'get', 'has', 'set', 'delete', 'includes', 'startsWith', 'endsWith', 'split', 'replace', 'replaceAll', 'join', 'matchMedia', 'closest', 'getAttribute', 'setAttribute', 'getPropertyValue', 'setProperty', 'createElement', 'toLocaleString', 'toLocaleDateString', 'toLocaleTimeString'].includes(m))
      return true
  }
  if (parent.type === 'NewExpression' && ['Event', 'CustomEvent', 'RegExp', 'URL', 'Intl'].includes(parent.callee?.name)) return true
  return false
}

if (found > 0) {
  console.log(`\n${found} piece${found === 1 ? '' : 's'} of text aren't in the language catalogs (src/i18n). Move each into one, or mark its line // i18n-ignore.`)
  process.exitCode = 1
}
