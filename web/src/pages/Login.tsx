import { useState, type FormEvent } from 'react'
import { request } from '../api'
import { Brand } from '../App'

export default function Login({ onEnter }: { onEnter: () => unknown }) {
  const [user, setUser] = useState('')
  const [password, setPassword] = useState('')
  const [show, setShow] = useState(false)
  const [keep, setKeep] = useState(false)
  const [entering, setEntering] = useState(false)
  const [opening, setOpening] = useState(false)
  const [error, setError] = useState('')

  const userBad = !!error && (!user.trim() || !!password)
  const passBad = !!error && (!password || !!user.trim())

  async function enter(e: FormEvent) {
    e.preventDefault()
    if (entering) return
    if (!user.trim() || !password) {
      setError(!user.trim() && !password ? 'Informe o usuário e a senha.' : password ? 'Informe o usuário.' : 'Informe a senha.')
      return
    }
    setEntering(true)
    setError('')
    try {
      await request('POST', '/auth/login', { user: user.trim(), password, keep })
      setOpening(true) // the garage door goes up before the app shows
      const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
      window.setTimeout(onEnter, reduced ? 0 : 600)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Não foi possível entrar.')
      setEntering(false)
    }
  }

  return (
    <main className="login">
      <Brand />
      <div className="login-card">
        <div className="garage" aria-hidden="true">
          <div className={'door' + (opening ? ' up' : '')}><i /><i /><i /><b /></div>
        </div>
        <form onSubmit={enter} noValidate>
          <h1>Entrar</h1>
          {error && <div className="alert" id="login-error" role="alert">{error}</div>}
          <label className="field">Usuário
            <input value={user} onChange={(e) => { setUser(e.target.value); setError('') }} autoComplete="username"
              autoCapitalize="none" spellCheck={false} autoFocus aria-invalid={userBad} aria-describedby="login-error" />
          </label>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            <label htmlFor="password" style={{ fontWeight: 500 }}>Senha</label>
            <div className="password">
              <input id="password" type={show ? 'text' : 'password'} value={password} autoComplete="current-password"
                onChange={(e) => { setPassword(e.target.value); setError('') }} aria-invalid={passBad} aria-describedby="login-error" />
              <button type="button" onClick={() => setShow(!show)} aria-label={show ? 'Ocultar senha' : 'Mostrar senha'}>
                {show ? 'Ocultar' : 'Mostrar'}
              </button>
            </div>
          </div>
          <label className="check">
            <input type="checkbox" checked={keep} onChange={() => setKeep(!keep)} />Manter conectado neste navegador
          </label>
          <button type="submit" className="btn primary" aria-disabled={entering}>{entering ? 'Entrando…' : 'Entrar'}</button>
        </form>
      </div>
    </main>
  )
}
