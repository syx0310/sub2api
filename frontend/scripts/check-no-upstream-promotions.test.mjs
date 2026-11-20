import assert from 'node:assert/strict'
import test from 'node:test'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { checkPromotions, findPromotions } from './check-no-upstream-promotions.mjs'

test('detects removed UI, sponsor assets and escaped promotional URLs', () => {
  for (const text of ['<ProxyAdBanner />', 'assets/partners/logos/old.png', 'https:\\/\\/sub2api.io\\/proxyip', 'https://CCTK.AI/register?aff=SUB2API']) {
    assert.notEqual(findPromotions(text).length, 0, text)
  }
})

test('does not remove instance business features or functional links', () => {
  assert.deepEqual(findPromotions('/register?aff=user-code /register?promo=site-code https://api.openai.com https://tls.sub2api.org https://www.iplocation.net https://www.tcptest.cn'), [])
})

test('production tree contains no removed promotions', () => {
  assert.deepEqual(checkPromotions(), [])
})

test('build check supports the Docker frontend-only stage and inspects its output', t => {
  const rootDir = mkdtempSync(join(tmpdir(), 'sub2api-promotion-build-'))
  t.after(() => rmSync(rootDir, { recursive: true, force: true }))
  const output = join(rootDir, 'backend/internal/web/dist')
  mkdirSync(output, { recursive: true })
  writeFileSync(join(output, 'index.html'), '<html>app</html>')
  assert.deepEqual(checkPromotions({ built: true, rootDir }), [])
  writeFileSync(join(output, 'lazy-proxies.js'), 'const link = "https://sub2api.io/proxyip"')
  assert.equal(checkPromotions({ built: true, rootDir }).length, 1)
  assert.throws(() => checkPromotions({ rootDir }), /READMEs/)
})
