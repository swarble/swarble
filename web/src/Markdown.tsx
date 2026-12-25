import { useState } from 'react'
import ReactMarkdown, { defaultUrlTransform } from 'react-markdown'
import remarkBreaks from 'remark-breaks'
import remarkGfm from 'remark-gfm'
import { fileURL } from './api'
import { t } from './i18n'
import { FileIcon } from './icons'

// Markdown shows what an agent wrote, as it reads: headings, lists, tables,
// code, with each line break kept, as in a chat. With files, a link or a
// picture by the path of one of the company's files opens that file; a
// picture that can't be shown is a link to its file. No HTML in the text is
// ever run.
export function Markdown({ text, files }: { text: string; files?: boolean }) {
  const toFile = (url: string) => {
    if (!files) return url
    let path = url
    if (/^([a-z][a-z0-9+.-]*:|\/|#)/i.test(path)) return url // an address, or a page of Swarble's
    path = path.replace(/^\.\//, '')
    try {
      path = decodeURI(path)
    } catch {
      // not encoded
    }
    return fileURL(path)
  }
  return (
    <div className="markdown">
      <ReactMarkdown
        remarkPlugins={[remarkGfm, remarkBreaks]}
        urlTransform={(url) => toFile(defaultUrlTransform(url))}
        components={{
          // A page of Swarble's own, like an artifact (#/artifacts/3), opens here.
          a: ({ href, children }) =>
            href?.startsWith('#/') ? (
              <a href={href}>{children}</a>
            ) : (
              <a href={href} target="_blank" rel="noreferrer">
                {children}
              </a>
            ),
          img: ({ src, alt }) => <Picture src={typeof src === 'string' ? src : ''} alt={alt ?? ''} />,
        }}
      >
        {text}
      </ReactMarkdown>
    </div>
  )
}

/** A picture in what an agent wrote; a link to its file if it can't be shown. */
function Picture({ src, alt }: { src: string; alt: string }) {
  const [broken, setBroken] = useState(false)
  if (broken || !src) {
    return (
      <a className="chip" href={src} target="_blank" rel="noreferrer" title={t.markdown.openFile}>
        <FileIcon size={14} /> {alt || t.markdown.picture}
      </a>
    )
  }
  return <img src={src} alt={alt} loading="lazy" onError={() => setBroken(true)} />
}
