export interface Section {
  text: string
  items: { text: string; link: string }[]
}

export interface Page {
  link: string
  title: string
  description: string
  body: string
}

type ReadFile = (path: string) => string

const testedLanguages = ['go', 'templ', 'json', 'js']
const sidebarFile = 'docs/.vitepress/sidebar.mts'
const frontmatter = /^---\n([\s\S]*?)\n---\n/
const titleLine = /^# (.+)$/m
const fence = /^\s*(`{3,}|~{3,})\s*([\w-]*)/
const include = /^(\s*)<<< @\/(snippets\/[^#{\s]+)(?:#([\w-]+))?(?:\{[^}]*\})?(?:\s*\[[^\]]*\])?\s*$/

export function linkOf(path: string): string {
  return '/' + path.replace(/\.md$/, '').replace(/(^|\/)index$/, '$1')
}

export function parsePage(path: string, source: string, readFile: ReadFile): Page {
  const page = describePage(path, source)
  return { ...page, body: expandIncludes(page.body, readFile) }
}

function describePage(path: string, source: string): Page {
  const content = source.replace(frontmatter, '')
  const body = content.replace(titleLine, '').trim()
  return {
    link: linkOf(path),
    title: content.match(titleLine)?.[1] ?? '',
    description: source.match(frontmatter)?.[1].match(/^description: (.+)$/m)?.[1] ?? '',
    body,
  }
}

export function expandIncludes(body: string, readFile: ReadFile): string {
  return mapProse(body, (line) => {
    if (!line.trimStart().startsWith('<<<')) return line
    const [, indent, path, region] = line.match(include) ?? []
    if (!path) throw new Error(`write "${line.trim()}" as <<< @/snippets/<file>`)
    const content = region ? regionOf(readFile(path), region, path) : withoutMarkers(readFile(path).trimEnd().split('\n'))
    const block = ['```' + path.split('.').at(-1), content, '```'].join('\n')
    return block.replace(/^(?=.)/gm, indent)
  })
}

export function index(pages: Page[], sidebar: Section[], site: string): string {
  const home = pageAt(pages, '/')
  const line = (page: Page) => `- [${page.title}](${site}${page.link}): ${page.description}`
  return [
    `# ${home.title}`,
    `> ${home.description}`,
    `- [All pages as one file](${site}/llms-full.txt)`,
    '## Start',
    line(home),
    ...sidebar.flatMap(({ text, items }) => [`## ${text}`, items.map(({ link }) => line(pageAt(pages, link))).join('\n')]),
  ].join('\n\n') + '\n'
}

export function fullText(pages: Page[], sidebar: Section[], site: string): string {
  const links = sidebar.flatMap(({ items }) => items.map(({ link }) => link))
  const ordered = [...pages].sort((a, b) => links.indexOf(a.link) - links.indexOf(b.link))
  return ordered.map(({ link, title, body }) => `# ${title}\n\nSource: ${site}${link}\n\n${withWholeLinks(body, site)}\n`).join('\n')
}

export function problemsOf(sources: Record<string, string>, sidebar: Section[]): string[] {
  const links = sidebar.flatMap(({ items }) => items.map(({ link }) => link))
  const paths = Object.keys(sources)
  const published = paths.map(linkOf)
  return [
    ...paths.flatMap((path) => problemsOfPage(path, sources[path], links)),
    ...links.filter((link) => !published.includes(link)).map((link) => `${sidebarFile}: no page for ${link}`),
  ]
}

function problemsOfPage(path: string, source: string, links: string[]): string[] {
  if (path.startsWith('decisions/')) return [`${path}: decisions are not published, so exclude the page`]
  const page = describePage(path, source)
  const problems = languagesOf(source)
    .filter((language) => testedLanguages.includes(language))
    .map((language) => `move the ${language} block to docs/snippets/ and include it, so that a test covers it`)
  if (!page.title) problems.push('start with a # title')
  if (!page.body) problems.push('the page has no text')
  if (!page.description) problems.push('add a description to the frontmatter')
  if (path !== 'index.md' && !links.includes(page.link)) problems.push(`add the page to ${sidebarFile}`)
  return problems.map((problem) => `${path}: ${problem}`)
}

function languagesOf(source: string): string[] {
  const languages: string[] = []
  walk(source, (line, isCode) => {
    if (!isCode) languages.push(line.match(fence)?.[2] ?? '')
    return line
  })
  return languages
}

function mapProse(source: string, change: (line: string) => string): string {
  return walk(source, (line, isCode) => (isCode ? line : change(line)))
}

function walk(source: string, change: (line: string, isCode: boolean) => string): string {
  let open = ''
  return source
    .split('\n')
    .map((line) => {
      const marker = line.match(fence)?.[1] ?? ''
      const isCode = open !== ''
      if (!isCode) open = marker
      else if (marker.startsWith(open)) open = ''
      return change(line, isCode)
    })
    .join('\n')
}

function regionOf(content: string, name: string, path: string): string {
  const lines = content.split('\n')
  const start = lines.findIndex((line) => line.trim() === `// #region ${name}`)
  const end = lines.findIndex((line) => line.trim() === `// #endregion ${name}`)
  if (start < 0 || end < start) throw new Error(`${path} has no region ${name}`)
  const region = lines.slice(start + 1, end)
  const indent = Math.min(...region.filter((line) => line.trim()).map((line) => line.length - line.trimStart().length))
  return withoutMarkers(region.map((line) => line.slice(indent)))
}

function withoutMarkers(lines: string[]): string {
  return lines.filter((line) => !/^\s*\/\/ #(end)?region\b/.test(line)).join('\n')
}

function withWholeLinks(body: string, site: string): string {
  return mapProse(body, (line) => line.replaceAll('](/', `](${site}/`))
}

function pageAt(pages: Page[], link: string): Page {
  const page = pages.find((candidate) => candidate.link === link)
  if (!page) throw new Error(`no page for ${link}`)
  return page
}
