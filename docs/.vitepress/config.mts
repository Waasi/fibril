import { cpSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { defineConfig, type SiteConfig } from 'vitepress'
import { fullText, index, parsePage, problemsOf } from './pages.mts'
import { sidebar } from './sidebar.mts'

const site = 'https://gofibril.dev'
const repository = 'https://github.com/waasi/fibril'
const docs = join(import.meta.dirname, '..')
const logos = { light: 'fibril-lockup.svg', dark: 'fibril-lockup-dark.svg' }

for (const logo of Object.values(logos)) cpSync(join(docs, '../assets', logo), join(docs, 'public', logo))

function publishText({ pages, srcDir, outDir }: SiteConfig) {
  const readFile = (path: string) => readFileSync(join(srcDir, path), 'utf8')
  const sources = Object.fromEntries(pages.map((path) => [path, readFile(path)]))
  const problems = problemsOf(sources, sidebar)
  if (problems.length) throw new Error(`problems in the docs:\n${problems.join('\n')}`)
  const parsed = pages.map((path) => parsePage(path, sources[path], readFile))
  writeFileSync(join(outDir, 'llms.txt'), index(parsed, sidebar, site))
  writeFileSync(join(outDir, 'llms-full.txt'), fullText(parsed, sidebar, site))
}

export default defineConfig({
  title: 'fibril',
  description: 'The documentation of fibril, a Rails-style command line for Fiber v3 projects.',
  lang: 'en',
  cleanUrls: true,
  srcExclude: ['decisions/**'],
  sitemap: { hostname: site },
  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: '/fibril-mark.svg' }],
    ['meta', { name: 'theme-color', media: '(prefers-color-scheme: light)', content: '#FBF8F6' }],
    ['meta', { name: 'theme-color', media: '(prefers-color-scheme: dark)', content: '#171312' }],
  ],
  markdown: { languageAlias: { templ: 'go' } },
  buildEnd: publishText,
  themeConfig: {
    logo: { ...logos, light: `/${logos.light}`, dark: `/${logos.dark}`, alt: 'fibril' },
    siteTitle: false,
    nav: [
      { text: 'Get started', link: '/start/install' },
      { text: 'Commands', link: '/reference/commands' },
      { text: 'Upgrading', link: '/upgrading/' },
    ],
    sidebar,
    outline: [2, 3],
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: repository }],
    editLink: { pattern: `${repository}/edit/main/docs/:path`, text: 'Edit this page on GitHub' },
  },
})
