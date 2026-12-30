const site = 'https://gofibril.dev'
const siteHosts = ['gofibril.dev', 'www.gofibril.dev']
const builtInTargets = ['VPContent']
const code = /^```[\s\S]*?^```|`[^`\n]+`/gm
const readmeLinks = [
  /\]\(\s*<?([^)\s>]+)/g,
  /^\[[^\]]+\]:\s*<?([^\s>]+)/gm,
  /(https?:\/\/[^\s<>()[\]"']*[^\s<>()[\]"'.,;:!?*_~])/g,
  /\s(?:href|src)=["']([^"']+)["']/g,
]
const imageSets = /\ssrcset=["']([^"']+)["']/g

export function siteProblems(paths: string[], texts: Record<string, string>): string[] {
  const pages = pagesOf(texts)
  const published = publishedIn(pages)
  return [
    ...Object.entries(pages).flatMap(([link, html]) => brokenHeadings(link, html, pages)),
    ...published.filter((link) => !texts['llms.txt'].includes(`](${site}${link}):`)).map((link) => `llms.txt lacks ${link}`),
    ...published.filter((link) => !texts['llms-full.txt'].includes(`Source: ${site}${link}\n`)).map((link) => `llms-full.txt lacks ${link}`),
    ...paths.filter((path) => /^decisions\/.+/.test(path)).map((path) => `decisions are published: ${path}`),
    ...(paths.some((path) => path.includes('localSearchIndex')) ? [] : ['the search index is missing']),
    ...(paths.includes('CNAME') ? [] : ['CNAME is missing']),
  ]
}

export function readmeProblems(readme: string, files: string[], texts: Record<string, string>, exists: (path: string) => boolean): string[] {
  const pages = pagesOf(texts)
  return linksOf(readme)
    .map((link) => (isOnSite(link) ? siteLinkProblem(link, files, pages) : repositoryLinkProblem(link, exists)))
    .filter((problem) => problem !== '')
    .map((problem) => `README.md: ${problem}`)
}

function linksOf(markdown: string): string[] {
  const prose = markdown.replace(code, '')
  const sets = [...prose.matchAll(imageSets)].flatMap(([, set]) => set.split(',').map((image) => image.trim().split(/\s/)[0]))
  const links = readmeLinks.flatMap((pattern) => [...prose.matchAll(pattern)].map(([, link]) => link))
  return [...new Set([...links, ...sets])]
}

function isOnSite(link: string): boolean {
  return URL.canParse(link) && siteHosts.includes(new URL(link).host)
}

function siteLinkProblem(link: string, files: string[], pages: Record<string, string>): string {
  const { origin, pathname, hash } = new URL(link)
  if (origin !== site) return `start ${link} with ${site}`
  if (!publishedIn(pages).includes(pathname) && !files.includes(pathname.slice(1))) return `no page or file at ${link}`
  return hash && !hasHeading(pages[pathname], hash.slice(1)) ? `no heading for ${link}` : ''
}

function repositoryLinkProblem(link: string, exists: (path: string) => boolean): string {
  if (URL.canParse(link)) return ''
  if (link.startsWith('#')) return `link ${link} to its page on ${site} instead`
  return exists(link.replace(/[?#].*$/, '')) ? '' : `no file at ${link}`
}

function pagesOf(texts: Record<string, string>): Record<string, string> {
  return Object.fromEntries(
    Object.entries(texts)
      .filter(([path]) => path.endsWith('.html'))
      .map(([path, html]) => ['/' + path.replace(/(^|\/)index\.html$|\.html$/, '$1'), html]),
  )
}

function publishedIn(pages: Record<string, string>): string[] {
  return Object.keys(pages).filter((link) => link !== '/404')
}

function hasHeading(html: string | undefined, heading: string): boolean {
  return html?.includes(`id="${decodeURIComponent(heading)}"`) ?? false
}

function brokenHeadings(link: string, html: string, pages: Record<string, string>): string[] {
  return [...html.matchAll(/href="(\/[^"#]*)?#([^"]+)"/g)]
    .map(([, page = link, heading]) => ({ page, heading }))
    .filter(({ page, heading }) => !builtInTargets.includes(heading) && !hasHeading(pages[page], heading))
    .map(({ page, heading }) => `${link}: no heading for ${page}#${heading}`)
}
