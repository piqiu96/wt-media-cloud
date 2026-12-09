import {createOperationsMiddleware} from './operations-preview.mjs'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { mkdtemp, mkdir, readFile, writeFile, symlink, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import http from 'node:http'
import { createDocumentationMiddleware, documentHTML } from './preview.mjs'
import { localPreviewLink } from './preview-links.js'

test('floating references use local documents; immutable and unrelated references remain remote', () => {
  assert.equal(localPreviewLink('https://github.com/piqiu96/wt-media-workspace/blob/main/docs/product/publishing.md#目标'), '/__docs/workspace/docs/product/publishing.md#%E7%9B%AE%E6%A0%87')
  const pinned = 'https://github.com/piqiu96/wt-media-workspace/blob/abc123/docs/README.md'
  assert.equal(localPreviewLink(pinned), pinned)
  const feature = 'https://github.com/piqiu96/wt-media-workspace/blob/chg/CHG-20261109-127/docs/README.md'
  assert.equal(localPreviewLink(feature), feature)

  assert.equal(localPreviewLink('https://github.com/piqiu96/wt-media-cloud/blob/main/web/example/proto/content-mining/index.html?scene=P05#stage'), '/example/proto/content-mining/index.html?scene=P05#stage')
})

test('document links, anchors and images resolve; raw HTML and executable links cannot execute', () => {
  const html = documentHTML('# 业务规则\n\n[规范](../standards/frontend/README.md#规则)\n\n![示意](diagram.png)\n\n<script>alert(1)</script>\n\n[x](javascript:alert)\n\n# 业务规则', 'workspace', 'docs/product/publishing.md')
  assert.match(html, /id="业务规则"/); assert.match(html, /id="业务规则-1"/)
  assert.match(html, /href="\/__docs\/workspace\/docs\/standards\/frontend\/README.md#/)
  assert.match(html, /src="\/__docs\/workspace\/docs\/product\/diagram.png"/)
  assert.ok(!html.includes('<script>')); assert.ok(!html.includes('href="javascript:'))
})

test('HTTP reader reflects saved edits, blocks traversal/symlinks/non-documents and never proxies APIs', async t => {
  const root = await mkdtemp(path.join(tmpdir(), 'wt-example-docs-'))
  t.after(() => rm(root, { recursive: true, force: true }))
  await mkdir(path.join(root, 'docs/product'), { recursive: true })
  const file = path.join(root, 'docs/product/page.md')
  await writeFile(file, '# 本地初稿')
  await writeFile(path.join(root, 'secret.md'), 'must not leak')
  await symlink(path.join(root, 'secret.md'), path.join(root, 'docs/product/outside.md'))
  const middleware = createDocumentationMiddleware({ workspaceRoot: root, cloudRoot: root })
  const server = http.createServer((req, res) => middleware(req, res, () => { res.statusCode = 404; res.end() }))
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  t.after(() => new Promise(resolve => server.close(resolve)))
  const base = `http://127.0.0.1:${server.address().port}`
  for (const entry of ['/', '/index.html']) {
    const redirect = await fetch(base + entry, { redirect: 'manual' })
    assert.equal(redirect.status, 302); assert.equal(redirect.headers.get('location'), '/example/')
  }
  let response = await fetch(base + '/__docs/workspace/docs/product/page.md')
  assert.equal(response.status, 200); assert.match(await response.text(), /本地初稿/)
  assert.equal(response.headers.get('cache-control'), 'no-store')
  await writeFile(file, '# 未提交的新内容')
  assert.match(await (await fetch(base + '/__docs/workspace/docs/product/page.md')).text(), /未提交的新内容/)
  for (const suffix of ['docs/product/outside.md', 'docs/product/..%2F..%2Fsecret.md', 'config/credentials.md', 'docs/product/run.js']) {
    assert.equal((await fetch(base + '/__docs/workspace/' + suffix)).status, 404)
  }
  assert.equal((await fetch(base + '/api/files', { method: 'POST' })).status, 403)
  assert.equal((await fetch(base + '/__docs/workspace/docs/product/page.md', { method: 'PUT' })).status, 405)
})

test('missing Workspace is explicit rather than silently serving a remote revision', async t => {
  const middleware = createDocumentationMiddleware({ cloudRoot: tmpdir() })
  const server = http.createServer((req, res) => middleware(req, res, () => res.end()))
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  t.after(() => new Promise(resolve => server.close(resolve)))
  const response = await fetch(`http://127.0.0.1:${server.address().port}/__docs/workspace/docs/product/README.md`)
  assert.equal((await fetch(`http://127.0.0.1:${server.address().port}/__docs/workspace/docs/design/README.md`)).status, 404)
  assert.equal(response.status, 503)
  assert.match(await response.text(), /未挂载/)
})

test('公共组件画廊深层链接在开发和构建预览均使用 Vue 入口', () => {
  const run = createOperationsMiddleware()
  for (const method of ['GET', 'HEAD']) {
    for (const url of ['/example/common', '/example/common/?scene=detail&id=RES-001']) {
      const request = { method, url }
      run(request, {}, () => assert.equal(request.url, '/example/index.html'))
    }
  }
  for (const [method, url] of [
    ['GET', '/example/common/Gallery.vue'],
    ['GET', '/example/common/index.html'],
    ['POST', '/example/common/'],
  ]) {
    const request = { method, url }
    run(request, {}, () => assert.equal(request.url, url))
  }
})

test('原型和 Cloud Vue 入口按相同顺序加载正式样式', async () => {
  async function stylesFrom(entry) {
    const file = new URL(entry, import.meta.url)
    const source = await readFile(file, 'utf8')
    return Array.from(source.matchAll(/^import\s+['"]([^'"]+\.css)['"]/gm), ([, imported]) =>
      imported.startsWith('.') ? new URL(imported, file).href : imported,
    )
  }
  assert.deepEqual(await stylesFrom('./main.ts'), await stylesFrom('../src/apps/cloud/main.ts'))
})

test('工作台深层路径在开发和构建预览可解析，资源及API不被重写',()=>{
 const run=createOperationsMiddleware();
 for(const route of ['/example/operations/production/materials','/example/operations/publishing/tasks/1001','/example/operations/tools/templates/5/edit','/example/operations/works/replications/REP-1','/example/operations/interaction/comments?workId=W-1']){
  const req={method:'GET',url:route};let next=false;run(req,{},()=>next=true);assert.equal(req.url,'/example/index.html');assert.equal(next,true);
 }
 const plan={method:'GET',url:'/example/operations/publishing/plans/PL-1'};run(plan,{},()=>{});assert.equal(plan.url,'/example/index.html');
 const mining={method:'GET',url:'/example/operations/review/content-mining?scene=S01'};run(mining,{},()=>{});assert.equal(mining.url,'/example/index.html');
 for (const route of ['/example/?view=publishing#templates', '/example/index.html?view=publishing', '/example/operations/statistics', '/example/operations/settings/publishing']) {
  let ended=false;
  const response={setHeader(){},end(){ended=true}};
  run({method:'GET',url:route},response,()=>assert.fail(`unexpected fallback: ${route}`));
  assert.equal(response.statusCode,404);
  assert.equal(ended,true);
 }
 for(const route of ['/api/files','/__example/publishing/snapshot','/example/proto/publishing-design/routes.js','/example/proto/content-operations/index.html']){const req={method:'GET',url:route};run(req,{},()=>{});assert.equal(req.url,route);}
});
