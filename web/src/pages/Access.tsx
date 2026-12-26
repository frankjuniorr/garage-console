import { useQueryClient } from '@tanstack/react-query'
import { request, type Bucket, type Perms } from '../api'
import { useAction } from '../ui'

const FLAGS = [['read', 'Leitura'], ['write', 'Escrita'], ['owner', 'Dono']] as const

export default function Access({ bucket }: { bucket: Bucket }) {
  const client = useQueryClient()
  const run = useAction()

  const toggle = (keyId: string, perms: Perms, flag: keyof Perms) => run(async () => {
    const next = { read: perms.read, write: perms.write, owner: perms.owner, [flag]: !perms[flag] }
    const updated = await request<Bucket>('PUT', `/buckets/${bucket.id}/keys/${keyId}`, next)
    client.setQueryData(['bucket', bucket.id], updated)
    await Promise.all([client.invalidateQueries({ queryKey: ['buckets'] }), client.invalidateQueries({ queryKey: ['keys'] })])
  })

  return (
    <div className="card pad">
      <div>
        <h2 style={{ fontSize: 20 }}>Quem pode acessar</h2>
        <div className="muted">O Garage não usa ACL nem bucket policy: a permissão é por chave, em cada bucket.</div>
      </div>
      <div className="scroll">
        {bucket.permissions.map((p) => (
          <div className="perm" key={p.id}>
            <div><div style={{ fontWeight: 600 }}>{p.name}</div><div className="muted mono">{p.id}</div></div>
            <div className="flags">
              {FLAGS.map(([flag, label]) => (
                <button key={flag} className="flag" aria-pressed={p[flag]} onClick={() => toggle(p.id, p, flag)}>
                  {p[flag] ? '✓ ' : ''}{label}
                </button>
              ))}
            </div>
          </div>
        ))}
        {!bucket.permissions.length && <div className="empty">Nenhuma chave ainda. Crie uma em Chaves.</div>}
      </div>
    </div>
  )
}
