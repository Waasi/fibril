const site = 'https://gofibril.dev'
const builtInTargets = ['VPContent']

export function siteProblems(paths: string[], texts: Record<string, string>): string[] {
  const pages = Object.fromEntries(
    Object.entries(texts)
      .filter(([path]) => path.endsWith('.html'))
      .map(([path, html]) => ['/' + path.replace(/(^|\/)index\.html$|\.html$/, '$1'), html]),
  )
  const published = Object.keys(pages).filter((link) => link !== '/404')
  return [
    ...Object.entries(pages).flatMap(([link, html]) => brokenHeadings(link, html, pages)),
    ...published.filter((link) => !texts['llms.txt'].includes(`](${site}${link}):`)).map((link) => `llms.txt lacks ${link}`),
    ...published.filter((link) => !texts['llms-full.txt'].includes(`Source: ${site}${link}\n`)).map((link) => `llms-full.txt lacks ${link}`),
    ...paths.filter((path) => /^decisions\/.+/.test(path)).map((path) => `decisions are published: ${path}`),
    ...(paths.some((path) => path.includes('localSearchIndex')) ? [] : ['the search index is missing']),
    ...(paths.includes('CNAME') ? [] : ['CNAME is missing']),
  ]
}

function brokenHeadings(link: string, html: string, pages: Record<string, string>): string[] {
  return [...html.matchAll(/href="(\/[^"#]*)?#([^"]+)"/g)]
    .map(([, page = link, heading]) => ({ page, heading: decodeURIComponent(heading) }))
    .filter(({ page, heading }) => !builtInTargets.includes(heading) && !pages[page]?.includes(`id="${heading}"`))
    .map(({ page, heading }) => `${link}: no heading for ${page}#${heading}`)
}
