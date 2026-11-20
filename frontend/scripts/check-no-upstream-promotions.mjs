import { existsSync, readFileSync, readdirSync } from 'node:fs'
import { dirname, extname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')

// Production code and assets only: audit docs and negative test fixtures may
// name removed promotions. Instance-owned affiliate/payment features are valid.
const promotionMarkers = [
  'ProxyAdBanner', 'admin.proxies.ad.inline', 'sub2api.io/proxyip',
  'assets/partners/', 'trendshift.io/', 'star-history.dera.page/',
  'wandapi.com/', 'cctk.ai/', 'openmodel.ai', 'etok.ai', 'apikey.fan/',
  'api.aigocode.dev/', 'codex-everywhere.com', 'bestproxy.com/', 'pateway.ai/',
  'api.pptoken.cc/', 'veilx.io/', 'roxybrowser.com/', 'nagora.ai/',
  's.qiniu.com/u6rQrq', 'api.fenno.ai/', 'rapidproxy.io/', 'hao.ai',
  'swiftproxy.net/', 'axisnow.io/', 'pp.dog/', 'colaproxy.com/',
  'modelflare.dev/', 'x.com/chenju_ai', 't.me/AACC8888888', 'niuproxy.com/',
  'soleapi.com/', 'api.muteki.site/', 'massivetokens.com/', 't.me/massivetokens',
  'dataeyes.vip/',
]

export function findPromotions(text) {
  const normalized = text.replaceAll('\\/', '/').replaceAll('\\u002f', '/').toLowerCase()
  return promotionMarkers.filter(marker => normalized.includes(marker.toLowerCase()))
}

function filesIn(path) {
  return readdirSync(path, { withFileTypes: true }).flatMap(entry => {
    if (entry.isSymbolicLink() || entry.name === '__tests__' || entry.name === 'dist') return []
    const child = join(path, entry.name)
    return entry.isDirectory() ? filesIn(child) : [child]
  })
}

export function checkPromotions({ built = false, rootDir = root } = {}) {
  const scanRoot = resolve(rootDir)
  const sources = ['frontend/src', 'frontend/public', 'backend/internal', 'backend/cmd', 'backend/resources', 'backend/migrations', 'assets']
    .filter(path => existsSync(join(scanRoot, path)))
    .flatMap(path => filesIn(join(scanRoot, path)))
  const readmes = ['README.md', 'README_CN.md', 'README_JA.md'].map(path => join(scanRoot, path))
  // Docker's frontend stage copies frontend/ and docs/legal/, not repository
  // READMEs or backend sources. CI checks those in the complete source tree.
  if (!built && readmes.some(path => !existsSync(path))) throw new Error('Source check requires repository READMEs')
  sources.push(...readmes.filter(path => existsSync(path)))
  if (built) {
    const output = join(scanRoot, 'backend/internal/web/dist')
    if (!existsSync(join(output, 'index.html'))) throw new Error('Build frontend before scanning its output')
    sources.push(...filesIn(output))
  }
  const errors = []
  const textTypes = new Set(['.go', '.vue', '.ts', '.js', '.mjs', '.cjs', '.json', '.html', '.css', '.svg', '.md', '.txt', '.sql'])
  for (const file of sources) {
    if (!textTypes.has(extname(file)) || /(?:_test\.go|\.(?:test|spec)\.[^.]+)$/.test(file)) continue
    for (const marker of findPromotions(readFileSync(file, 'utf8'))) {
      errors.push(`${relative(scanRoot, file)}: ${marker}`)
    }
  }
  if (existsSync(join(scanRoot, 'assets/partners'))) errors.push('assets/partners: removed sponsor assets reintroduced')
  return errors
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const errors = checkPromotions({ built: process.argv.includes('--built') })
  if (errors.length) {
    console.error(errors.join('\n'))
    process.exitCode = 1
  } else {
    console.log('No upstream promotions found in production sources' + (process.argv.includes('--built') ? ' or frontend build.' : '.'))
  }
}
