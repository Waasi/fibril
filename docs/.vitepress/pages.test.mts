import assert from 'node:assert/strict'
import { test } from 'node:test'
import { expandIncludes, fullText, index, parsePage, problemsOf } from './pages.mts'

const site = 'https://gofibril.dev'
const source = (body: string, description = 'What it is.') => `---\ndescription: ${description}\n---\n\n# Fields\n\n${body}\n`
const read = (files: Record<string, string>) => (path: string) => {
  if (!(path in files)) throw new Error(`no file ${path}`)
  return files[path]
}

test('a page has the address, title and summary that its file says', () => {
  const page = parsePage('reference/fields.md', source('Text.'), read({}))
  assert.deepEqual([page.link, page.title, page.description, page.body], ['/reference/fields', 'Fields', 'What it is.', 'Text.'])
})

test('index pages have the address of their folder', () => {
  assert.equal(parsePage('index.md', source('Text.'), read({})).link, '/')
  assert.equal(parsePage('upgrading/index.md', source('Text.'), read({})).link, '/upgrading/')
})

test('included files become code blocks', () => {
  const files = { 'snippets/shop/handlers/new.go': 'package handlers\n' }
  assert.equal(expandIncludes('<<< @/snippets/shop/handlers/new.go', read(files)), '```go\npackage handlers\n```')
  assert.equal(expandIncludes('<<< @/snippets/shop/handlers/new.go{2} [new.go]', read(files)), '```go\npackage handlers\n```')
})

test('an included region has no markers and no indent', () => {
  const files = { 'snippets/a.go': 'package a\n\nfunc f() {\n\t// #region call\n\tg()\n\tif x {\n\t\th()\n\t}\n\t// #endregion call\n}\n' }
  assert.equal(expandIncludes('<<< @/snippets/a.go#call', read(files)), '```go\ng()\nif x {\n\th()\n}\n```')
  assert.throws(() => expandIncludes('<<< @/snippets/a.go#gone', read(files)), /no region gone/)
})

test('an include that this script cannot read stops the build', () => {
  assert.throws(() => expandIncludes('<<< ../a.go', read({})), /<<< @\/snippets\//)
})

test('includes in a code block stay as they are', () => {
  const block = '```md\n<<< @/snippets/a.go\n```'
  assert.equal(expandIncludes(block, read({})), block)
})

test('the index has a line for every page, in the order of the sidebar', () => {
  const pages = [
    parsePage('reference/fields.md', source('Text.'), read({})),
    parsePage('index.md', source('Text.', 'A [start].').replace('# Fields', '# fibril'), read({})),
  ]
  assert.equal(
    index(pages, [{ text: 'Reference', items: [{ text: 'Fields', link: '/reference/fields' }] }], site),
    '# fibril\n\n> A [start].\n\n- [All pages as one file](https://gofibril.dev/llms-full.txt)\n\n## Start\n\n- [fibril](https://gofibril.dev/): A [start].\n\n## Reference\n\n- [Fields](https://gofibril.dev/reference/fields): What it is.\n',
  )
})

test('the full text has whole links', () => {
  const page = parsePage('reference/fields.md', source('See [routes](/guide/routes#access) and [Go](https://go.dev).'), read({}))
  const text = fullText([page], [{ text: 'Reference', items: [{ text: 'Fields', link: '/reference/fields' }] }], site)
  assert.equal(text, '# Fields\n\nSource: https://gofibril.dev/reference/fields\n\nSee [routes](https://gofibril.dev/guide/routes#access) and [Go](https://go.dev).\n')
})

test('problems with pages are listed', () => {
  const sidebar = [{ text: 'Reference', items: [{ text: 'Fields', link: '/reference/fields' }, { text: 'Gone', link: '/reference/gone' }] }]
  const sources = {
    'index.md': source('Text.'),
    'reference/fields.md': source('```go\npackage a\n```\n\n```js\na()\n```\n\n```sh\nls\n```'),
    'reference/hidden.md': '# Hidden\n\nText.\n',
    'decisions/0001-a.md': source('Text.'),
  }
  assert.deepEqual(problemsOf(sources, sidebar), [
    'reference/fields.md: move the go block to docs/snippets/ and include it, so that a test covers it',
    'reference/fields.md: move the js block to docs/snippets/ and include it, so that a test covers it',
    'reference/hidden.md: add a description to the frontmatter',
    'reference/hidden.md: add the page to docs/.vitepress/sidebar.mts',
    'decisions/0001-a.md: decisions are not published, so exclude the page',
    'docs/.vitepress/sidebar.mts: no page for /reference/gone',
  ])
})

test('an indented code block or one with more backticks is checked too', () => {
  const sources = { 'index.md': source('- a\n\n  ````json {1}\n  {}\n  ````') }
  assert.deepEqual(problemsOf(sources, []), ['index.md: move the json block to docs/snippets/ and include it, so that a test covers it'])
})

test('a page without a title or text is a problem', () => {
  assert.deepEqual(problemsOf({ 'index.md': '---\ndescription: A.\n---\n' }, []), ['index.md: start with a # title', 'index.md: the page has no text'])
})

test('looking for problems does not read included files', () => {
  assert.deepEqual(problemsOf({ 'index.md': source('<<< @/snippets/a.go#call') }, []), [])
})

test('an include in a list keeps the indent of the list', () => {
  const files = { 'snippets/a.go': 'package a\n\nfunc f() {\n\tg()\n}\n' }
  assert.equal(expandIncludes('1. Do:\n\n   <<< @/snippets/a.go', read(files)), '1. Do:\n\n   ```go\n   package a\n\n   func f() {\n   \tg()\n   }\n   ```')
})
