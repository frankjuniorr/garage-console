import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'

type Toast = (message: string) => void
const ToastContext = createContext<Toast>(() => {})
export const useToast = () => useContext(ToastContext)

export function ToastProvider({ children }: { children: ReactNode }) {
  const [message, setMessage] = useState('')
  const timer = useRef<number | undefined>(undefined)
  const say = useCallback((text: string) => {
    window.clearTimeout(timer.current)
    setMessage(text)
    timer.current = window.setTimeout(() => setMessage(''), 3500)
  }, [])
  return (
    <ToastContext value={say}>
      {children}
      {message && (
        <div className="toast" role="status">
          {message}
          <button onClick={() => setMessage('')} aria-label="Dispensar aviso">×</button>
        </div>
      )}
    </ToastContext>
  )
}

/** Runs an action and shows its error as a toast. */
export function useAction() {
  const say = useToast()
  return useCallback(async (fn: () => Promise<unknown>) => {
    try {
      await fn()
    } catch (e) {
      say(e instanceof Error ? e.message : 'Algo deu errado.')
    }
  }, [say])
}

export function useCopy() {
  const say = useToast()
  return (text: string) => {
    navigator.clipboard.writeText(text).then(
      () => say('Copiado: ' + (text.length > 40 ? text.slice(0, 40) + '…' : text)),
      () => say('Não foi possível copiar.'),
    )
  }
}

export function Modal({ title, onClose, cancel = 'Cancelar', ok, danger, onOk, wide, children }: {
  title: string; onClose: () => void; cancel?: string; ok?: string; danger?: boolean
  onOk?: () => unknown; wide?: boolean; children?: ReactNode
}) {
  const ref = useRef<HTMLFormElement>(null)
  const [busy, setBusy] = useState(false)
  const close = useRef(onClose)
  close.current = onClose
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null
    ref.current?.querySelector<HTMLElement>('input, textarea, footer button:last-child')?.focus()
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close.current()
    window.addEventListener('keydown', onKey)
    return () => {
      window.removeEventListener('keydown', onKey)
      before?.focus()
    }
  }, [])
  return (
    <div className="overlay">
      <form ref={ref} className={wide ? 'modal wide' : 'modal'} role="dialog" aria-modal="true" aria-label={title}
        onSubmit={async (e) => {
          e.preventDefault()
          if (busy || !onOk) return
          setBusy(true)
          try { await onOk() } finally { setBusy(false) }
        }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 12 }}>
          <h2>{title}</h2>
          <button type="button" className="close" onClick={onClose} aria-label="Fechar">×</button>
        </div>
        {children}
        <footer>
          <button type="button" className="btn" onClick={onClose}>{cancel}</button>
          {ok && <button type="submit" className={'btn ' + (danger ? 'danger' : 'primary')} disabled={busy}>{ok}</button>}
        </footer>
      </form>
    </div>
  )
}

export function Loading({ error }: { error?: Error | null }) {
  return <div className="empty" role="status">{error ? error.message : 'Carregando…'}</div>
}
