import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

// Renders an object from a bucket, which is untrusted: raw HTML is never interpreted (no rehype-raw) and
// react-markdown drops dangerous URL schemes.
export default function Markdown({ text }: { text: string }) {
  return (
    <div className="markdown">
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={{
        // Relative and #anchor links would navigate the console itself, so only absolute ones are links.
        a: ({ href, children }) => /^(https?:|mailto:)/i.test(href ?? '')
          ? <a href={href} target="_blank" rel="noopener noreferrer">{children}</a>
          : <span title={href}>{children}</span>,
        img: ({ src, alt }) => typeof src === 'string' && /^https?:/i.test(src)
          ? <img src={src} alt={alt ?? ''} />
          : <span className="muted">[imagem: {alt || String(src ?? '')}]</span>,
      }}>{text}</ReactMarkdown>
    </div>
  )
}
