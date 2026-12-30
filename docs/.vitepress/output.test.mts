import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readmeProblems, siteProblems } from './output.mts'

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

const readmeWith = (markdown: string) => {
  const files = ['index.html', 'guides/routes.html', 'upgrading/index.html', '404.html', 'llms.txt']
  return readmeProblems(markdown, files, { ...text, 'upgrading/index.html': '' }, (path) => ['assets/logo.svg', 'docs/'].includes(path))
}

test('a README with working links has no problems', () => {
  const links = ['https://gofibril.dev', 'https://gofibril.dev/', 'https://gofibril.dev/guides/routes', 'https://gofibril.dev/guides/routes?a=1#access', 'https://gofibril.dev/upgrading/', 'https://gofibril.dev/llms.txt', 'assets/logo.svg', 'docs/']
  assert.deepEqual(readmeWith(links.map((link) => `[a](${link})`).join('\n')), [])
})

test('links to other sites are not checked', () => {
  assert.deepEqual(readmeWith('[a](https://gofiber.io/gone) [b](mailto:a@example.com) <https://example.com/gone>'), [])
})

test('links in code are not checked', () => {
  assert.deepEqual(readmeWith('```md\n[a](gone.md)\n```\n\n`[a](gone.md)`'), [])
})

test('an address that the site does not have is a problem', () => {
  for (const path of ['/gone', '/guides', '/guides/', '/guides/routes/', '/upgrading', '/404', '/gone.txt']) {
    assert.deepEqual(readmeWith(`[a](https://gofibril.dev${path})`), [`README.md: no page or file at https://gofibril.dev${path}`])
  }
})

test('a heading that the page does not have is a problem', () => {
  assert.deepEqual(readmeWith('[a](https://gofibril.dev/guides/routes#gone)'), ['README.md: no heading for https://gofibril.dev/guides/routes#gone'])
})

test('another address of the site is a problem', () => {
  for (const site of ['http://gofibril.dev', 'https://www.gofibril.dev']) {
    assert.deepEqual(readmeWith(`[a](${site}/guides/routes)`), [`README.md: start ${site}/guides/routes with https://gofibril.dev`])
  }
})

test('every kind of link is checked', () => {
  const gone = ['README.md: no file at gone.svg']
  for (const markdown of ['[a](gone.svg)', '![a](gone.svg "Title")', '[a][b]\n\n[b]: gone.svg', '<a href="gone.svg">a</a>', '<img src="gone.svg">', "<img src='gone.svg'>", '<source srcset="assets/logo.svg 1x, gone.svg 2x">']) {
    assert.deepEqual(readmeWith(markdown), gone, markdown)
  }
  for (const markdown of ['<https://gofibril.dev/gone>', 'See https://gofibril.dev/gone.', '**https://gofibril.dev/gone**, a', '(https://gofibril.dev/gone)', '[https://gofibril.dev/gone](https://gofibril.dev/gone)']) {
    assert.deepEqual(readmeWith(markdown), ['README.md: no page or file at https://gofibril.dev/gone'], markdown)
  }
})

test('a link to a heading of the README is a problem', () => {
  assert.deepEqual(readmeWith('[a](#install)'), ['README.md: link #install to its page on https://gofibril.dev instead'])
})
