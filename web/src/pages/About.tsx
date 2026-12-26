import { Link } from 'react-router-dom'
import { useCopy } from '../ui'

// Filled in by the release build (see web/Dockerfile); a local build shows "dev".
const VERSION = import.meta.env.VITE_VERSION
const COMMIT = import.meta.env.VITE_COMMIT
const BUILD_DATE = import.meta.env.VITE_BUILD_DATE

const version = VERSION ? `v${VERSION}` : 'dev'
const commit = COMMIT?.slice(0, 7)
const published = BUILD_DATE
  ? new Intl.DateTimeFormat('pt-BR', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
    .format(new Date(BUILD_DATE)).replace(/ de /g, ' ').replace('.', '')
  : undefined

const TOUR = [
  { title: 'Cuidar dos arquivos', text: 'Criar buckets, enviar, editar e publicar como site.', link: 'Buckets', to: '/' },
  { title: 'Controlar o acesso', text: 'Uma chave por aplicação, com permissão em cada bucket.', link: 'Chaves', to: '/keys' },
  { title: 'Acompanhar o cluster', text: 'Ver a saúde dos nós e o espaço em disco.', link: 'Cluster', to: '/cluster' },
]

export default function About() {
  const copy = useCopy()
  return (
    <div className="about">
      <div className="release">
        <div className="logo"><img src="/logo.webp" alt="Logo do Garage" /></div>
        <div>
          <div className="muted">Release atual</div>
          <div className="version">{version}</div>
        </div>
        {(commit || published) && (
          <div className="meta">
            {commit && <span>Commit <code>{commit}</code></span>}
            {published && <span>Publicada em <b>{published}</b></span>}
          </div>
        )}
        <button className="btn" onClick={() => copy(`Garage Console ${version}${commit ? ` (${commit})` : ''}`)}>Copiar versão</button>
      </div>
      <div className="intro">
        <h1>Oi, eu sou o Garage Console.</h1>
        <p>O Garage guarda os arquivos das suas aplicações no seu próprio servidor e conversa com elas pela API S3. Eu sou o painel dele: em vez de decorar comandos, você abre o navegador e resolve por aqui.</p>
        <h2>O que dá para fazer aqui</h2>
        <div className="tour">
          {TOUR.map((i) => (
            <Link key={i.to} to={i.to}>
              <span><b>{i.title}</b><span className="muted">{i.text}</span></span>
              <span className="go">{i.link} →</span>
            </Link>
          ))}
        </div>
      </div>
    </div>
  )
}
