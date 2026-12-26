import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { downloadUrl, readText, request, upload, type Bucket, type FileEntry, type Listing } from '../api'
import { bytes, day, isImage, isMarkdown, isText, plural } from '../format'
import Markdown from '../Markdown'
import { Loading, Modal, useAction, useCopy, useToast } from '../ui'

const MAX_EDIT = 1_000_000
const EXPIRIES = [['1 hora', 3600], ['1 dia', 86400], ['7 dias', 604800]] as const

type Dialog =
  | { kind: 'folder'; name: string }
  | { kind: 'upload' }
  | { kind: 'view'; file: FileEntry; text?: string; saved?: string; editing?: boolean }
  | { kind: 'link'; file: FileEntry; seconds: number; url: string }
  | { kind: 'rename'; file: FileEntry; to: string }
  | { kind: 'delete'; keys: string[] }

function download(bucket: string, key: string) {
  const a = document.createElement('a')
  a.href = downloadUrl(bucket, key)
  a.download = ''
  document.body.append(a)
  a.click()
  a.remove()
}

// Like GitHub, a folder shows its README below the file list.
function Readme({ bucket, file }: { bucket: string; file: FileEntry }) {
  const text = useQuery({
    // Under 'objects' so that saving or uploading refreshes it with the listing.
    queryKey: ['objects', bucket, 'readme', file.key, file.modified, file.size],
    queryFn: () => readText(bucket, file.key),
  })
  return (
    <section className="card readme" aria-label={file.name}>
      <div className="toolbar"><strong>{file.name}</strong></div>
      {text.data === undefined ? <Loading error={text.error} /> : <Markdown text={text.data} />}
    </section>
  )
}

export default function Files({ bucket }: { bucket: Bucket }) {
  const [params, setParams] = useSearchParams()
  const prefix = params.get('p') ?? ''
  const [filter, setFilter] = useState('')
  const [selected, setSelected] = useState<string[]>([])
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const [progress, setProgress] = useState('')
  const [over, setOver] = useState(false)
  const client = useQueryClient()
  const say = useToast()
  const copy = useCopy()
  const run = useAction()

  const listing = useQuery({
    queryKey: ['objects', bucket.id, prefix],
    queryFn: () => request<Listing>('GET', `/buckets/${bucket.id}/objects?prefix=${encodeURIComponent(prefix)}`),
  })

  const go = (p: string) => {
    setSelected([])
    setFilter('')
    setParams(p ? { p } : {})
  }
  const refresh = () => Promise.all([
    client.invalidateQueries({ queryKey: ['objects', bucket.id] }),
    client.invalidateQueries({ queryKey: ['bucket', bucket.id] }),
    client.invalidateQueries({ queryKey: ['buckets'] }),
  ])
  const close = () => setDialog(null)

  const match = (name: string) => name.toLowerCase().includes(filter.toLowerCase())
  const folders = (listing.data?.folders ?? []).filter((f) => match(f.name))
  const files = (listing.data?.files ?? []).filter((f) => match(f.name))
  const parts = prefix.split('/').filter(Boolean)
  const readme = listing.data?.files.find((f) => /^readme\.(md|markdown)$/i.test(f.name) && f.size <= MAX_EDIT)

  async function send(list: FileList | File[]) {
    const items = Array.from(list)
    if (!items.length) return
    await run(async () => {
      try {
        for (const [i, file] of items.entries()) {
          await upload(bucket.id, prefix + file.name, file, (sent) =>
            setProgress(`Enviando ${i + 1}/${items.length}: ${file.name} · ${bytes(sent)} de ${bytes(file.size)}`))
        }
        close()
        say(plural(items.length, 'arquivo enviado.', 'arquivos enviados.'))
      } finally {
        setProgress('')
        await refresh()
      }
    })
  }

  const view = (file: FileEntry) => run(async () => {
    const text = isText(file.name) && !isImage(file.name) && file.size <= MAX_EDIT ? await readText(bucket.id, file.key) : undefined
    setDialog({ kind: 'view', file, text, saved: text, editing: !isMarkdown(file.name) })
  })

  const link = (file: FileEntry, seconds: number) => run(async () => {
    const { url } = await request<{ url: string }>('POST', `/buckets/${bucket.id}/link`, { key: file.key, seconds })
    setDialog({ kind: 'link', file, seconds, url })
  })

  const remove = (keys: string[]) => run(async () => {
    const { deleted } = await request<{ deleted: number }>('POST', `/buckets/${bucket.id}/delete`, { keys })
    close()
    setSelected([])
    await refresh()
    say(plural(deleted, 'objeto excluído.', 'objetos excluídos.'))
  })

  return (
    <>
    <div className="card" style={{ overflow: 'hidden' }}
      onDragOver={(e) => e.preventDefault()} onDrop={(e) => { e.preventDefault(); void send(e.dataTransfer.files) }}>
      <div className="toolbar">
        <div className="crumbs">
          <button onClick={() => go('')}>{bucket.name} /</button>
          {parts.map((p, i) => <button key={i} onClick={() => go(parts.slice(0, i + 1).join('/') + '/')}>{p} /</button>)}
        </div>
        <div className="actions">
          <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="Filtrar nesta pasta…" aria-label="Filtrar arquivos" style={{ width: 200 }} />
          <button className="btn" onClick={() => setDialog({ kind: 'folder', name: '' })}>Nova pasta</button>
          <button className="btn primary" style={{ minHeight: 40 }} onClick={() => setDialog({ kind: 'upload' })}>↑ Enviar arquivos</button>
        </div>
      </div>
      {progress && !dialog && <div className="selection" role="status">{progress}</div>}
      {selected.length > 0 && (
        <div className="selection">
          <strong>{plural(selected.length, 'selecionado', 'selecionados')}</strong>
          <button className="btn mini" onClick={() => selected.forEach((k, i) => window.setTimeout(() => download(bucket.id, k), i * 400))}>Baixar</button>
          <button className="btn mini soft-danger" onClick={() => setDialog({ kind: 'delete', keys: selected })}>Excluir</button>
        </div>
      )}
      {!listing.data ? <Loading error={listing.error} /> : (
        <div className="scroll">
          <div className="files">
            {folders.map((d) => (
              <div className="row folder" key={d.prefix}>
                <span />
                <button className="open" onClick={() => go(d.prefix)}>
                  <svg width="28" height="24" viewBox="0 0 28 24" aria-hidden="true">
                    <path d="M2 4a2 2 0 012-2h7l3 4h10a2 2 0 012 2v12a2 2 0 01-2 2H4a2 2 0 01-2-2z" fill="#FFB365" />
                  </svg>
                  <span style={{ fontWeight: 600 }}>{d.name}/</span>
                </button>
                <button className="btn mini soft-danger" onClick={() => setDialog({ kind: 'delete', keys: [d.prefix] })}>Excluir</button>
              </div>
            ))}
            {files.map((f) => (
              <div className="row" key={f.key}>
                <input type="checkbox" checked={selected.includes(f.key)} aria-label={'Selecionar ' + f.name}
                  onChange={() => setSelected((s) => (s.includes(f.key) ? s.filter((k) => k !== f.key) : [...s, f.key]))} />
                <button className="open" onClick={() => view(f)}>
                  <span className={'badge ext' + (isImage(f.name) ? ' image' : isText(f.name) ? ' text' : '')}>
                    {(f.name.split('.').pop() ?? '').toUpperCase().slice(0, 4)}
                  </span>
                  <span className="ellipsis" style={{ fontWeight: 500 }}>{f.name}</span>
                </button>
                <span className="muted">{bytes(f.size)}</span>
                <span className="muted">{day(f.modified)}</span>
                <span style={{ display: 'flex', gap: 4, justifyContent: 'flex-end' }}>
                  <button className="btn mini" onClick={() => download(bucket.id, f.key)}>Baixar</button>
                  <button className="btn mini" onClick={() => link(f, 3600)}>Link</button>
                  <button className="btn mini" onClick={() => setDialog({ kind: 'rename', file: f, to: f.key })}>Renomear</button>
                  <button className="btn mini soft-danger" onClick={() => setDialog({ kind: 'delete', keys: [f.key] })}>Excluir</button>
                </span>
              </div>
            ))}
            {!folders.length && !files.length && (
              <div className="empty">{filter ? 'Nada com esse nome nesta pasta.' : 'Nada por aqui ainda. Envie o primeiro arquivo.'}</div>
            )}
            {listing.data.truncated && <div className="empty">Pasta muito grande: só os primeiros 5000 itens aparecem.</div>}
          </div>
        </div>
      )}

      {dialog?.kind === 'folder' && (
        <Modal title="Nova pasta" ok="Criar" onClose={close} onOk={() => run(async () => {
          const name = dialog.name.trim().replaceAll('/', '')
          if (!name) return say('Dê um nome à pasta.')
          await upload(bucket.id, prefix + name + '/', new Blob([]))
          close()
          await refresh()
          go(prefix + name + '/')
        })}>
          <div className="muted">Pastas no S3 são só prefixos no nome dos objetos.</div>
          <label className="field">Nome da pasta<input value={dialog.name} onChange={(e) => setDialog({ ...dialog, name: e.target.value })} /></label>
        </Modal>
      )}
      {dialog?.kind === 'upload' && (
        <Modal title="Enviar arquivos" onClose={close}>
          <label className={'drop' + (over ? ' over' : '')} onDragEnter={() => setOver(true)} onDragLeave={() => setOver(false)} onDrop={() => setOver(false)}>
            Escolha ou arraste um ou mais arquivos
            <input type="file" multiple disabled={!!progress} onChange={(e) => e.target.files && void send(e.target.files)} />
          </label>
          <div className="muted">Destino: <span className="mono">{bucket.name}/{prefix}</span></div>
          {progress && <div role="status">{progress}</div>}
        </Modal>
      )}
      {dialog?.kind === 'view' && (
        <Modal title={dialog.file.name} onClose={close} wide={dialog.text !== undefined && isMarkdown(dialog.file.name)}
          cancel={!dialog.editing && dialog.text === dialog.saved ? 'Fechar' : 'Cancelar'}
          ok={dialog.text === undefined ? 'Baixar' : dialog.editing || dialog.text !== dialog.saved ? 'Salvar alterações' : undefined}
          onOk={() => run(async () => {
            if (dialog.text === undefined) download(bucket.id, dialog.file.key)
            else {
              await upload(bucket.id, dialog.file.key, new Blob([dialog.text]))
              await refresh()
              say('Arquivo salvo.')
            }
            close()
          })}>
          <div className="muted">{dialog.file.key} · {bytes(dialog.file.size)} · modificado em {day(dialog.file.modified)}</div>
          {dialog.text !== undefined && isMarkdown(dialog.file.name) && (
            <div className="actions">
              {([['Visualizar', false], ['Editar', true]] as const).map(([label, editing]) => (
                <button type="button" className="pick" key={label} aria-pressed={dialog.editing === editing}
                  onClick={() => setDialog({ ...dialog, editing })}>{label}</button>
              ))}
            </div>
          )}
          {dialog.text !== undefined && !dialog.editing ? <Markdown text={dialog.text} /> : dialog.text !== undefined ? (
            <textarea rows={14} value={dialog.text} aria-label="Conteúdo do arquivo" onChange={(e) => setDialog({ ...dialog, text: e.target.value })} />
          ) : isImage(dialog.file.name) ? (
            <img className="preview" src={downloadUrl(bucket.id, dialog.file.key, true)} alt={dialog.file.name} />
          ) : <div className="muted">Sem prévia para este arquivo.</div>}
        </Modal>
      )}
      {dialog?.kind === 'link' && (
        <Modal title="Link temporário" cancel="Fechar" ok="Copiar link" onClose={close} onOk={() => { copy(dialog.url); close() }}>
          <div className="actions">
            {EXPIRIES.map(([label, seconds]) => (
              <button type="button" className="pick" key={seconds} aria-pressed={dialog.seconds === seconds} onClick={() => link(dialog.file, seconds)}>{label}</button>
            ))}
          </div>
          <pre className="code">{dialog.url}</pre>
        </Modal>
      )}
      {dialog?.kind === 'rename' && (
        <Modal title="Renomear ou mover" ok="Renomear" onClose={close} onOk={() => run(async () => {
          const to = dialog.to.trim()
          if (to && to !== dialog.file.key) {
            await request('POST', `/buckets/${bucket.id}/move`, { from: dialog.file.key, to })
            setSelected([])
            await refresh()
            say('Objeto renomeado.')
          }
          close()
        })}>
          <div className="muted">No S3 isso é uma cópia seguida da exclusão do original.</div>
          <label className="field">Novo caminho (chave do objeto)<input value={dialog.to} onChange={(e) => setDialog({ ...dialog, to: e.target.value })} /></label>
        </Modal>
      )}
      {dialog?.kind === 'delete' && (
        <Modal danger ok="Excluir" onClose={close} onOk={() => remove(dialog.keys)}
          title={dialog.keys.length > 1 ? `Excluir ${dialog.keys.length} arquivos?` : dialog.keys[0].endsWith('/') ? 'Excluir pasta?' : 'Excluir arquivo?'}>
          <div className="muted" style={{ overflowWrap: 'anywhere' }}>
            {dialog.keys.join(', ')}{dialog.keys[0].endsWith('/') && ' e tudo o que há dentro'}. O Garage não tem versionamento: não dá para desfazer.
          </div>
        </Modal>
      )}
    </div>
    {readme && <Readme key={readme.key} bucket={bucket.id} file={readme} />}
    </>
  )
}
