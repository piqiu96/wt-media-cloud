import { spawn } from 'node:child_process'
import { copyFile, mkdir, mkdtemp, readFile, readdir, rename, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { workFixtureOnly } from './lib/workWalkthrough.mjs'

const root = fileURLToPath(new URL('../', import.meta.url))
const targets = {
  work: ['scripts/test-work-metrics-browser.mjs'],
  replication: ['--test', 'src/modules/work/replication.browser.mjs'],
}
const requested = [...new Set(process.argv.slice(2))]
for (const name of requested) {
  if (!Object.hasOwn(targets, name)) throw new Error(`Unknown work walkthrough target: ${name}`)
}
const evidence = await mkdtemp(join(tmpdir(), 'wt-work-walkthrough-'))
const server = await createServer({
  root,
  cacheDir: join(evidence, '.vite'),
  server: { host: '127.0.0.1', port: 18772, strictPort: false, open: false, hmr: false },
  plugins: [workFixtureOnly()],
})

const failures = []
try {
  await server.listen()
  const base = new URL(server.resolvedUrls.local[0]).origin
  console.log(`Work walkthrough evidence: ${evidence}`)
  for (const name of requested.length ? requested : Object.keys(targets)) {
    const status = await new Promise((resolve, reject) => {
      const child = spawn(process.execPath, targets[name], {
        cwd: root,
        stdio: 'inherit',
        env: { ...process.env, WT_MEDIA_BROWSER_BASE_URL: base, WT_MEDIA_BROWSER_EVIDENCE: evidence },
      })
      child.once('error', reject)
      child.once('exit', (code, signal) => resolve(signal || code))
    })
    console.log(`Work ${name}: ${status}`)
    if (status !== 0) failures.push(name)
  }
} finally {
  await server.close()
}

if (failures.length) {
  process.exitCode = 1
  console.error(`Work walkthrough failed: ${failures.join(', ')}. Evidence: ${evidence}`)
}
if (!requested.length) {
  const destination = '/tmp/wt-walkthrough'
  const screenshots = (await readdir(evidence))
    .filter(name => /^(replication-|作品).+\.png$/.test(name))
    .sort()
  if (!screenshots.length) throw new Error(`No work screenshots in ${evidence}`)
  await mkdir(destination, { recursive: true })
  for (const name of screenshots) await copyFile(join(evidence, name), join(destination, name))
  const index = join(destination, 'index.md')
  const previous = await readFile(index, 'utf8').catch(error => {
    if (error.code !== 'ENOENT') throw error
    return '# 受控走查截图\n'
  })
  const date = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Shanghai' }).format()
  const result = failures.length ? `有未通过的目标（${failures.join('、')}）` : '通过'
  const section = [
    '## 作品管理', '',
    `${date} 第 2 批走查${result}。使用 Mock API，含 ${screenshots.length} 张截图。`, '',
    ...screenshots.map(name => `- [${name.slice(0, -4)}](${join(destination, name)})`), '', '',
  ].join('\n')
  const workSection = /^## 作品管理[ \t]*\n[\s\S]*?(?=^## |(?![\s\S]))/m
  const updated = workSection.test(previous)
    ? previous.replace(workSection, () => section)
    : `${previous.trimEnd()}\n\n${section}`
  const nextIndex = join(destination, `.work-index-${process.pid}.md`)
  await writeFile(nextIndex, updated)
  await rename(nextIndex, index)
  console.log(`Refreshed work group: ${screenshots.length} screenshots and ${index}`)
}
