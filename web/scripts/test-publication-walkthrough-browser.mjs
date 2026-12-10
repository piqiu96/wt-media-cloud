import { spawn } from 'node:child_process'
import { copyFile, mkdir, mkdtemp, readdir, readFile, writeFile, rename } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { publicationFixtureOnly } from './lib/publicationBrowser.mjs'

const root = fileURLToPath(new URL('../', import.meta.url))
const targets = ['plan-editor', 'list-geometry', 'batch-detail', 'batch-wizard', 'batch', 'visual', 'cover', 'supplement']
const requested = new Set(process.argv.slice(2))
for (const name of requested) {
  if (!targets.includes(name)) throw new Error(`Unknown publication target: ${name}`)
}
const evidence = await mkdtemp(join(tmpdir(), 'wt-publication-walkthrough-'))
const server = await createServer({
  root,
  cacheDir: join(evidence, '.vite'),
  server: { host: '127.0.0.1', port: 18770, strictPort: false, open: false, hmr: false },
  plugins: [publicationFixtureOnly()],
})

const failures = []
try {
  await server.listen()
  const base = server.resolvedUrls.local[0]
  console.log(`Publication walkthrough evidence: ${evidence}`)
  for (const name of requested.size ? requested : targets) {
    const script = name === 'cover'
      ? 'src/modules/publication/publicationCover.browser.mjs'
      : `scripts/test-publication-${name}-browser.mjs`
    const status = await new Promise((resolve, reject) => {
      const child = spawn(process.execPath, [script], {
        cwd: root,
        stdio: 'inherit',
        env: {
          ...process.env,
          WT_MEDIA_BROWSER_BASE_URL: new URL(base).origin,
          WT_MEDIA_BROWSER_EVIDENCE: evidence,
          WT_MEDIA_BROWSER_WIDTH: '',
          WT_MEDIA_VIEWPORT_WIDTH: '',
          WT_MEDIA_CHECK_PROTOTYPE: '0',
        },
      })
      child.once('error', reject)
      child.once('exit', (code, signal) => resolve(signal || code))
    })
    console.log(`Publication ${name}: ${status}`)
    if (status !== 0) failures.push(name)
  }
} finally {
  await server.close()
}

if (failures.length) {
  process.exitCode = 1
  console.error(`Publication walkthrough failed: ${failures.join(', ')}. Evidence: ${evidence}`)
}
if (!requested.size) {
  await refreshPublicationIndex(evidence, failures)
}

async function refreshPublicationIndex(source, failedTargets) {
  const destination = '/tmp/wt-walkthrough'
  const screenshots = (await readdir(source))
    .filter(name => /^(publication-|发布计划-).+\.png$/.test(name))
    .sort()
  if (!screenshots.length) throw new Error(`No publication screenshots in ${source}`)
  await mkdir(destination, { recursive: true })
  for (const name of screenshots) await copyFile(join(source, name), join(destination, name))

  const index = join(destination, 'index.md')
  const previous = await readFile(index, 'utf8').catch(error => {
    if (error.code !== 'ENOENT') throw error
    return '# 受控走查截图\n'
  })
  const date = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format()
  const status = failedTargets.length
    ? `第 1 批走查有未通过的目标（${failedTargets.join('、')}）。`
    : '第 1 批走查通过。'
  const section = [
    '## 发布管理',
    '',
    `${date} ${status}使用 Mock API，含 ${screenshots.length} 张截图。`,
    '',
    ...screenshots.map(name => `- [${name.slice(0, -4)}](${join(destination, name)})`),
    '',
    '',
  ].join('\n')
  const publication = /^## 发布管理[ \t]*\n[\s\S]*?(?=^## |(?![\s\S]))/m
  const updated = publication.test(previous)
    ? previous.replace(publication, () => section)
    : `${previous.trimEnd()}\n\n${section}`
  const nextIndex = join(destination, `.publication-index-${process.pid}.md`)
  await writeFile(nextIndex, updated)
  await rename(nextIndex, index)
  console.log(`Refreshed publication group: ${screenshots.length} screenshots and ${index}`)
}
