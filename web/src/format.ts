export function bytes(n: number): string {
  for (const [size, unit] of [[1e12, 'TB'], [1e9, 'GB'], [1e6, 'MB'], [1e3, 'KB']] as const) {
    if (n >= size) return (n / size).toFixed(1).replace('.', ',') + ' ' + unit
  }
  return n + ' B'
}

export function day(iso: string): string {
  const d = new Date(iso)
  const year = d.getFullYear() === new Date().getFullYear() ? undefined : 'numeric'
  return d.toLocaleDateString('pt-BR', { day: '2-digit', month: 'short', year }).replaceAll('.', '').replaceAll(' de ', ' ')
}

export const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

export const isImage = (name: string) => /\.(png|jpe?g|webp|gif|svg|avif)$/i.test(name)
export const isMarkdown = (name: string) => /\.(md|markdown)$/i.test(name)
export const isText = (name: string) => /\.(html?|json|css|m?js|ts|md|markdown|txt|ya?ml|csv|xml|toml|svg|conf|sh)$/i.test(name)
