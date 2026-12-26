import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { request, type AccessKey, type Bucket, type BucketSummary } from '../api'
import { bytes, plural } from '../format'
import { Loading, Modal, useAction, useToast } from '../ui'

export default function Buckets() {
  const [filter, setFilter] = useState('')
  const [name, setName] = useState<string | null>(null)
  const buckets = useQuery({ queryKey: ['buckets'], queryFn: () => request<BucketSummary[]>('GET', '/buckets') })
  const keys = useQuery({ queryKey: ['keys'], queryFn: () => request<AccessKey[]>('GET', '/keys') })
  const client = useQueryClient()
  const navigate = useNavigate()
  const say = useToast()
  const run = useAction()

  const all = buckets.data ?? []
  const rows = all.filter((b) => b.name.includes(filter.toLowerCase()))
  const stats = [
    { label: 'Buckets', value: String(all.length), hint: plural(all.filter((b) => b.web).length, 'publicado como site', 'publicados como site') },
    { label: 'Objetos', value: String(all.reduce((n, b) => n + b.objects, 0)), hint: 'em todos os buckets' },
    { label: 'Armazenado', value: bytes(all.reduce((n, b) => n + b.bytes, 0)), hint: 'tamanho lógico' },
    { label: 'Chaves de acesso', value: String(keys.data?.length ?? '–'), hint: 'ativas' },
  ]

  const create = () => run(async () => {
    const b = await request<Bucket>('POST', '/buckets', { name: name?.trim() })
    await client.invalidateQueries({ queryKey: ['buckets'] })
    setName(null)
    say(`Bucket ${b.name} criado. Dê acesso a uma chave na aba Acesso.`)
    navigate(`/buckets/${b.id}/access`)
  })

  return (
    <>
      <div className="head">
        <div>
          <h1>Buckets</h1>
          <div className="muted">Os assets das suas aplicações, em um só lugar.</div>
        </div>
        <button className="btn primary" onClick={() => setName('')}>+ Criar bucket</button>
      </div>
      {!buckets.data ? <Loading error={buckets.error} /> : (
        <>
          <div className="stats">
            {stats.map((s) => (
              <div className="card" key={s.label}>
                <span className="muted">{s.label}</span><strong>{s.value}</strong><span className="muted small">{s.hint}</span>
              </div>
            ))}
          </div>
          <div className="card" style={{ overflow: 'hidden' }}>
            <div className="toolbar">
              <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="Buscar bucket…" aria-label="Buscar bucket"
                style={{ width: '100%', maxWidth: 320 }} />
            </div>
            <div className="scroll">
              <div className="buckets">
                <div className="columns"><span>NOME</span><span>OBJETOS</span><span>TAMANHO</span><span>COTA</span><span>SITE</span><span /></div>
                {rows.map((b) => (
                  <div className="row" key={b.id}>
                    <Link className="open" to={`/buckets/${b.id}`}>
                      <span className="badge">{b.name[0]?.toUpperCase()}</span>
                      <span style={{ minWidth: 0 }}>
                        <span className="ellipsis" style={{ display: 'block', fontWeight: 600, fontSize: 15 }}>{b.name}</span>
                        <span className="muted small">{plural(b.keys, 'chave', 'chaves')} com acesso</span>
                      </span>
                    </Link>
                    <span>{b.objects}</span>
                    <span>{bytes(b.bytes)}</span>
                    <span>
                      <span className="meter">
                        <i style={{ width: b.quotas.maxSize ? Math.min(100, Math.max(2, (b.bytes / b.quotas.maxSize) * 100)) + '%' : 0 }} />
                      </span>
                      <span className="muted small">{b.quotas.maxSize ? 'de ' + bytes(b.quotas.maxSize) : 'sem cota'}</span>
                    </span>
                    <span><span className={'tag' + (b.web ? ' public' : '')}>{b.web ? 'Público' : 'Privado'}</span></span>
                    <Link className="btn" style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', color: 'inherit', textDecoration: 'none' }}
                      to={`/buckets/${b.id}`}>Abrir</Link>
                  </div>
                ))}
                {!rows.length && <div className="empty">{all.length ? 'Nenhum bucket com esse nome.' : 'Nenhum bucket ainda.'}</div>}
              </div>
            </div>
          </div>
        </>
      )}
      {name !== null && (
        <Modal title="Criar bucket" ok="Criar bucket" onClose={() => setName(null)} onOk={create}>
          <div className="muted">Use de 3 a 63 caracteres: letras minúsculas, números, ponto e hífen.</div>
          <label className="field">Nome (alias global)<input value={name} onChange={(e) => setName(e.target.value)} /></label>
        </Modal>
      )}
    </>
  )
}
