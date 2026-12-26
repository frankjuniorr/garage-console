import { useQuery } from '@tanstack/react-query'
import { request, type Cluster } from '../api'
import { bytes } from '../format'
import { Loading } from '../ui'

const STATUS: Record<string, string> = { healthy: 'Saudável', degraded: 'Degradado', unavailable: 'Indisponível' }

export default function ClusterPage() {
  const cluster = useQuery({ queryKey: ['cluster'], queryFn: () => request<Cluster>('GET', '/cluster') })
  const c = cluster.data

  return (
    <>
      <div>
        <h1>Cluster</h1>
        <div className="muted">Saúde, nós e capacidade. Somente leitura: mudanças de layout continuam na CLI do Garage.</div>
      </div>
      {!c ? <Loading error={cluster.error} /> : (
        <>
          <div className="stats">
            {[
              { label: 'Status', value: STATUS[c.health.status] ?? c.health.status, hint: `${c.health.connectedNodes} de ${c.health.knownNodes} nós conectados` },
              { label: 'Partições ok', value: `${c.health.partitionsAllOk}/${c.health.partitions}`, hint: `${c.health.partitionsQuorum} com quórum` },
              { label: 'Fator de replicação', value: String(c.replicationFactor), hint: c.replicationFactor === 1 ? 'sem cópia redundante: mantenha backup' : 'cópias de cada objeto' },
              { label: 'Fila de resync', value: String(c.nodes.reduce((n, x) => n + x.resyncQueue, 0)), hint: 'blocos pendentes' },
            ].map((s) => (
              <div className="card" key={s.label}>
                <span className="muted">{s.label}</span><strong>{s.value}</strong><span className="muted small">{s.hint}</span>
              </div>
            ))}
          </div>
          {c.nodes.map((n) => {
            const used = n.diskTotal - n.diskFree
            return (
              <section className="card pad" key={n.id}>
                <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', gap: 8 }}>
                  <strong style={{ fontSize: 16 }}>{n.hostname || n.id.slice(0, 16)}{!n.up && ' (fora do ar)'}</strong>
                  <span className="muted">zona {n.zone || '–'} · Garage {n.version} · capacidade {bytes(n.capacity)}</span>
                </div>
                <div className="meter big"><i style={{ width: n.diskTotal ? Math.max(1, (used / n.diskTotal) * 100) + '%' : 0 }} /></div>
                <div className="muted">{bytes(used)} usados no disco · {bytes(n.diskFree)} livres</div>
              </section>
            )
          })}
          <section className="card pad">
            <h2>Endpoints</h2>
            {c.endpoints.map((e) => (
              <div className="line" key={e.label}><span style={{ fontWeight: 600 }}>{e.label}</span><span className="mono">{e.url}</span></div>
            ))}
          </section>
        </>
      )}
    </>
  )
}
