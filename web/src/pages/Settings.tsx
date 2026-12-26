import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'
import { request, type Bucket } from '../api'
import { plural } from '../format'
import { Modal, useAction, useToast } from '../ui'

const digits = (s: string) => s.replace(/\D/g, '')

export default function Settings({ bucket }: { bucket: Bucket }) {
  const [alias, setAlias] = useState('')
  const [size, setSize] = useState(bucket.quotas.maxSize ? String(bucket.quotas.maxSize / 1e9) : '')
  const [objects, setObjects] = useState(bucket.quotas.maxObjects?.toString() ?? '')
  const [index, setIndex] = useState(bucket.indexDocument || 'index.html')
  const [errorDoc, setErrorDoc] = useState(bucket.errorDocument || 'error.html')
  const [cors, setCors] = useState(JSON.stringify(bucket.cors, null, 2))
  const [days, setDays] = useState(bucket.expireDays?.toString() ?? '')
  const [confirm, setConfirm] = useState(false)
  const client = useQueryClient()
  const navigate = useNavigate()
  const say = useToast()
  const run = useAction()

  const apply = async (promise: Promise<Bucket>, message: string) => {
    client.setQueryData(['bucket', bucket.id], await promise)
    await client.invalidateQueries({ queryKey: ['buckets'] })
    say(message)
  }
  const patch = (body: object, message: string) => run(() => apply(request<Bucket>('PATCH', `/buckets/${bucket.id}`, body), message))
  const website = (enabled: boolean, message: string) =>
    patch({ website: { enabled, indexDocument: index, errorDocument: errorDoc } }, message)

  const saveCors = () => {
    let rules: unknown
    try { rules = JSON.parse(cors || '[]') } catch { return say('JSON inválido: revise as regras.') }
    if (!Array.isArray(rules)) return say('As regras devem ser uma lista [ … ].')
    void patch({ cors: rules }, 'CORS salvo.')
  }

  return (
    <div className="sections">
      <section className="card pad">
        <h2>Aliases</h2>
        <div className="actions">
          {bucket.aliases.map((a) => (
            <span className="chip" key={a}>{a}
              <button aria-label={'Remover alias ' + a}
                onClick={() => run(() => apply(request<Bucket>('DELETE', `/buckets/${bucket.id}/aliases/${a}`), 'Alias removido.'))}>×</button>
            </span>
          ))}
        </div>
        <form style={{ display: 'flex', gap: 8 }} onSubmit={(e) => {
          e.preventDefault()
          void run(async () => {
            await apply(request<Bucket>('POST', `/buckets/${bucket.id}/aliases`, { name: alias.trim() }), 'Alias adicionado.')
            setAlias('')
          })
        }}>
          <input value={alias} onChange={(e) => setAlias(e.target.value)} placeholder="novo-alias" aria-label="Novo alias" style={{ flex: 1 }} />
          <button className="btn">Adicionar</button>
        </form>
      </section>

      <form className="card pad" onSubmit={(e) => {
        e.preventDefault()
        void patch({ quotas: {
          maxSize: Number(size.replace(',', '.')) > 0 ? Math.round(Number(size.replace(',', '.')) * 1e9) : null,
          maxObjects: Number(objects) > 0 ? Number(objects) : null,
        } }, 'Cotas salvas.')
      }}>
        <h2>Cotas</h2>
        <label className="field">Tamanho máximo (GB)
          <input value={size} onChange={(e) => setSize(e.target.value.replace(/[^\d.,]/g, ''))} placeholder="sem limite" inputMode="decimal" />
        </label>
        <label className="field">Máximo de objetos
          <input value={objects} onChange={(e) => setObjects(digits(e.target.value))} placeholder="sem limite" inputMode="numeric" />
        </label>
        <button className="btn light">Salvar cotas</button>
      </form>

      <form className="card pad" onSubmit={(e) => { e.preventDefault(); void website(true, 'Site salvo.') }}>
        <h2>Site estático</h2>
        <label className="check">
          <input type="checkbox" checked={bucket.web}
            onChange={() => website(!bucket.web, bucket.web ? 'Site desativado.' : 'Publicado como site.')} />
          Publicar como site (leitura pública)
        </label>
        {bucket.web && (
          <>
            <label className="field">Documento de índice<input value={index} onChange={(e) => setIndex(e.target.value)} /></label>
            <label className="field">Documento de erro<input value={errorDoc} onChange={(e) => setErrorDoc(e.target.value)} /></label>
            <button className="btn light">Salvar documentos</button>
            <div className="muted small">
              {bucket.siteUrl
                ? <>Servido em <a className="mono" href={bucket.siteUrl} target="_blank" rel="noreferrer">{bucket.siteUrl}</a></>
                : 'O Garage já publica o bucket, mas não há rota no gateway para ele ficar acessível.'}
            </div>
          </>
        )}
      </form>

      <section className="card pad">
        <h2>CORS</h2>
        <div className="muted">Para apps no navegador lerem ou enviarem arquivos direto.</div>
        <textarea value={cors} onChange={(e) => setCors(e.target.value)} aria-label="Regras CORS em JSON" rows={8}
          placeholder={'[\n  { "AllowedOrigins": ["https://app.exemplo"], "AllowedMethods": ["GET"] }\n]'} />
        <button className="btn light" onClick={saveCors}>Salvar CORS</button>
      </section>

      <section className="card pad">
        <h2>Ciclo de vida e limpeza</h2>
        <label className="field">Expirar objetos após (dias)
          <input value={days} onChange={(e) => setDays(digits(e.target.value))} placeholder="nunca" inputMode="numeric" />
        </label>
        <div className="actions">
          <button className="btn light" onClick={() => patch({ expireDays: Number(days) },
            Number(days) ? `Objetos expiram após ${days} dias.` : 'Sem expiração automática.')}>Salvar regra</button>
          <button className="btn" onClick={() => run(async () => {
            const { deleted } = await request<{ deleted: number }>('POST', `/buckets/${bucket.id}/cleanup`)
            say(plural(deleted, 'upload incompleto removido.', 'uploads incompletos removidos.'))
          })}>Limpar uploads incompletos</button>
        </div>
        <div className="muted small">Limpa envios parados há mais de 24 horas.</div>
      </section>

      <section className="card pad danger-zone">
        <h2 style={{ color: 'var(--danger)' }}>Zona de perigo</h2>
        <div>O Garage só exclui um bucket vazio.</div>
        <button className="btn danger" style={{ alignSelf: 'flex-start' }} onClick={() => {
          if (bucket.objects) say(`Esvazie o bucket antes: ele ainda tem ${plural(bucket.objects, 'objeto', 'objetos')}.`)
          else setConfirm(true)
        }}>Excluir bucket</button>
      </section>

      {confirm && (
        <Modal danger title={`Excluir ${bucket.name}?`} ok="Excluir bucket" onClose={() => setConfirm(false)} onOk={() => run(async () => {
          await request('DELETE', `/buckets/${bucket.id}`)
          await client.invalidateQueries({ queryKey: ['buckets'] })
          say('Bucket excluído.')
          navigate('/')
        })}>
          <div className="muted">O bucket e seus aliases serão removidos.</div>
        </Modal>
      )}
    </div>
  )
}
