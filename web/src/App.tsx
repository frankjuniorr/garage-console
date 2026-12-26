import { useEffect } from 'react'
import { NavLink, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { request, setOnExpired, type Cluster, type Me } from './api'
import Login from './pages/Login'
import Buckets from './pages/Buckets'
import BucketPage from './pages/Bucket'
import Keys from './pages/Keys'
import ClusterPage from './pages/Cluster'
import About from './pages/About'
import { Loading } from './ui'

export function Brand({ s3Url }: { s3Url?: string }) {
  return (
    <div className="brand">
      <div className="logo"><img src="/logo.webp" alt="Logo do Garage" /></div>
      <div>
        <div className="title">Garage <b>Console</b></div>
        <div className="small" style={{ color: 'var(--muted-2)' }}>homelab · {s3Url?.replace(/^https?:\/\//, '') ?? window.location.hostname.replace(/^[^.]+(?=\..+\.)/, 's3')}</div>
      </div>
    </div>
  )
}

const HEALTH: Record<string, string> = { healthy: 'Cluster saudável', degraded: 'Cluster degradado', unavailable: 'Cluster indisponível' }

export default function App() {
  const client = useQueryClient()
  const location = useLocation()
  const me = useQuery({ queryKey: ['me'], queryFn: () => request<Me>('GET', '/auth/me'), staleTime: Infinity })
  const cluster = useQuery({
    queryKey: ['cluster'], queryFn: () => request<Cluster>('GET', '/cluster'), enabled: !!me.data, refetchInterval: 30_000,
  })

  useEffect(() => setOnExpired(() => void client.resetQueries({ queryKey: ['me'] })), [client])

  if (me.isPending) return <Loading />
  if (!me.data) return <Login onEnter={() => client.resetQueries()} />

  const status = cluster.data?.health.status
  const logout = async () => {
    await request('POST', '/auth/logout').catch(() => {})
    client.clear()
    window.location.assign('/')
  }
  return (
    <>
      <header>
        <div className="bar">
          <Brand s3Url={me.data.s3Url} />
          <nav aria-label="Principal">
            <NavLink to="/" className={() => (location.pathname === '/' || location.pathname.startsWith('/buckets') ? 'on' : '')}>Buckets</NavLink>
            <NavLink to="/keys" className={({ isActive }) => (isActive ? 'on' : '')}>Chaves</NavLink>
            <NavLink to="/cluster" className={({ isActive }) => (isActive ? 'on' : '')}>Cluster</NavLink>
            <NavLink to="/about" className={({ isActive }) => (isActive ? 'on' : '')}>Sobre</NavLink>
          </nav>
          <div style={{ display: 'flex', alignItems: 'center', gap: 12, padding: '12px 0' }}>
            <span className="pill">
              <span className={'dot ' + (status ?? 'unavailable')} />
              {status ? HEALTH[status] ?? status : cluster.isError ? 'Cluster indisponível' : 'Verificando…'}
            </span>
            <button className="logout" onClick={logout}>Sair</button>
          </div>
        </div>
      </header>
      <main className="page">
        <Routes>
          <Route path="/" element={<Buckets />} />
          <Route path="/buckets/:id/:tab?" element={<BucketPage />} />
          <Route path="/keys" element={<Keys />} />
          <Route path="/cluster" element={<ClusterPage />} />
          <Route path="/about" element={<About />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
    </>
  )
}
