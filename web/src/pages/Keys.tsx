import { useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { request, type AccessKey, type Me, type Perms } from '../api'
import { Loading, Modal, useAction, useCopy, useToast } from '../ui'

const words = (p: Perms) => [p.read && 'ler', p.write && 'escrever', p.owner && 'dono'].filter(Boolean).join(', ')

type Dialog =
  | { kind: 'new'; name: string }
  | { kind: 'secret'; id: string; secret: string }
  | { kind: 'config'; key: AccessKey }
  | { kind: 'revoke'; key: AccessKey }

export default function Keys() {
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const keys = useQuery({ queryKey: ['keys'], queryFn: () => request<AccessKey[]>('GET', '/keys') })
  const me = useQuery({ queryKey: ['me'], queryFn: () => request<Me>('GET', '/auth/me'), staleTime: Infinity })
  const client = useQueryClient()
  const say = useToast()
  const copy = useCopy()
  const run = useAction()
  const close = () => setDialog(null)
  const refresh = () => Promise.all(['keys', 'buckets', 'bucket'].map((k) => client.invalidateQueries({ queryKey: [k] })))

  const env = (id: string, secret = '<sua secret key>') =>
    `AWS_ENDPOINT_URL=${me.data?.s3Url}\nAWS_DEFAULT_REGION=${me.data?.region}\nAWS_ACCESS_KEY_ID=${id}\nAWS_SECRET_ACCESS_KEY=${secret}`

  return (
    <>
      <div className="head">
        <div>
          <h1>Chaves de acesso</h1>
          <div className="muted">Uma chave por aplicação facilita revogar sem quebrar as outras.</div>
        </div>
        <button className="btn primary" onClick={() => setDialog({ kind: 'new', name: '' })}>+ Criar chave</button>
      </div>
      {!keys.data ? <Loading error={keys.error} /> : (
        <div className="keys">
          {keys.data.map((k) => (
            <div className="card" key={k.id}>
              <div style={{ fontFamily: 'var(--display)', fontWeight: 600, fontSize: 18 }}>{k.name}</div>
              <div className="keyid">{k.id}</div>
              <div className="muted">
                {k.buckets.length ? k.buckets.map((b) => `${b.name} (${words(b)})`).join(' · ') : 'Sem acesso a nenhum bucket'}
              </div>
              <div className="actions">
                <button className="btn mini" onClick={() => copy(k.id)}>Copiar ID</button>
                <button className="btn mini" onClick={() => setDialog({ kind: 'config', key: k })}>Ver configuração</button>
                <button className="btn mini soft-danger" onClick={() => setDialog({ kind: 'revoke', key: k })}>Revogar</button>
              </div>
            </div>
          ))}
          {!keys.data.length && <div className="empty">Nenhuma chave ainda.</div>}
        </div>
      )}
      {dialog?.kind === 'new' && (
        <Modal title="Criar chave" ok="Criar chave" onClose={close} onOk={() => run(async () => {
          if (!dialog.name.trim()) return say('Dê um nome à chave.')
          const k = await request<{ id: string; secret: string }>('POST', '/keys', { name: dialog.name })
          setDialog({ kind: 'secret', id: k.id, secret: k.secret })
          await refresh()
        })}>
          <label className="field">Nome da chave (ex.: nome do app)<input value={dialog.name} onChange={(e) => setDialog({ ...dialog, name: e.target.value })} /></label>
        </Modal>
      )}
      {dialog?.kind === 'secret' && (
        <Modal title="Chave criada" cancel="Já guardei" ok="Copiar" onClose={close} onOk={() => copy(env(dialog.id, dialog.secret))}>
          <div className="muted">Guarde a secret key agora, em um lugar seguro: o console não a mostra de novo.</div>
          <pre className="code">{env(dialog.id, dialog.secret)}</pre>
        </Modal>
      )}
      {dialog?.kind === 'config' && (
        <Modal title={'Configuração · ' + dialog.key.name} cancel="Fechar" ok="Copiar" onClose={close} onOk={() => copy(env(dialog.key.id))}>
          <pre className="code">{env(dialog.key.id)}</pre>
        </Modal>
      )}
      {dialog?.kind === 'revoke' && (
        <Modal danger title={`Revogar ${dialog.key.name}?`} ok="Revogar chave" onClose={close} onOk={() => run(async () => {
          await request('DELETE', `/keys/${dialog.key.id}`)
          close()
          await refresh()
          say('Chave revogada.')
        })}>
          <div className="muted">As aplicações que usam essa chave perdem o acesso na hora.</div>
        </Modal>
      )}
    </>
  )
}
