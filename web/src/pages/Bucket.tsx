import { Link, useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { request, type Bucket } from '../api'
import { bytes, plural } from '../format'
import { Loading, useCopy } from '../ui'
import Files from './Files'
import Access from './Access'
import Settings from './Settings'

const TABS = [['files', 'Arquivos'], ['access', 'Acesso'], ['settings', 'Configurações']] as const

export default function BucketPage() {
  const { id = '', tab = 'files' } = useParams()
  const bucket = useQuery({ queryKey: ['bucket', id], queryFn: () => request<Bucket>('GET', `/buckets/${id}`) })
  const copy = useCopy()
  const b = bucket.data

  return (
    <>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
        <Link className="back" to="/">← Buckets</Link>
        {b && (
          <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '12px 16px' }}>
            <h1>{b.name}</h1>
            <button className="btn mini mono" onClick={() => copy(b.id)}>{b.id.slice(0, 8)} · copiar ID</button>
            <span className="muted">{plural(b.objects, 'objeto', 'objetos')} · {bytes(b.bytes)}</span>
          </div>
        )}
      </div>
      {!b ? <Loading error={bucket.error} /> : (
        <>
          <div className="tabs">
            {TABS.map(([key, label]) => <Link key={key} className={tab === key ? 'on' : ''} to={`/buckets/${id}/${key}`}>{label}</Link>)}
          </div>
          {tab === 'access' ? <Access bucket={b} /> : tab === 'settings' ? <Settings key={b.id} bucket={b} /> : <Files key={b.id} bucket={b} />}
        </>
      )}
    </>
  )
}
