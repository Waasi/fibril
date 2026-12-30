import assert from 'node:assert/strict'
import { test } from 'node:test'
import { siteProblems } from './output.mts'

const text = {
  'index.html': '<h1 id="fibril"></h1><a href="/guides/routes#access">Access</a><a href="#fibril">Top</a>',
  'guides/routes.html': '<h2 id="access"></h2>',
  '404.html': '',
  'llms.txt': '- [fibril](https://gofibril.dev/): A.\n- [Routes](https://gofibril.dev/guides/routes): B.\n',
  'llms-full.txt': 'Source: https://gofibril.dev/\n\nSource: https://gofibril.dev/guides/routes\n',
}
const others = ['CNAME', 'assets/chunks/@localSearchIndexroot.abc.js']
const problems = (changes: Record<string, string>, more = others) => {
  const files = { ...text, ...changes }
  return siteProblems([...Object.keys(files), ...more], files)
}

test('a complete site has no problems', () => {
  assert.deepEqual(problems({}), [])
})

test('a link to a heading that does not exist is a problem', () => {
  assert.deepEqual(problems({ 'guides/routes.html': '<h2 id="other"></h2>' }), ['/: no heading for /guides/routes#access'])
  assert.deepEqual(problems({ '404.html': '<a href="#gone">Top</a>' }), ['/404: no heading for /404#gone'])
})

test('a page that is missing in the text files is a problem', () => {
  assert.deepEqual(problems({ 'llms.txt': '- [fibril](https://gofibril.dev/): A.\n' }), ['llms.txt lacks /guides/routes'])
  assert.deepEqual(problems({ 'llms-full.txt': 'Source: https://gofibril.dev/\n' }), ['llms-full.txt lacks /guides/routes'])
})

test('published decisions, a missing search or a missing domain are problems', () => {
  assert.deepEqual(problems({}, ['decisions/0001-a.html']), ['decisions are published: decisions/0001-a.html', 'the search index is missing', 'CNAME is missing'])
})
