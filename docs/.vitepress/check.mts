import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { readmeProblems, siteProblems } from './output.mts'

const output = join(import.meta.dirname, 'dist')
const repository = join(import.meta.dirname, '../..')
const files = readdirSync(output, { recursive: true, withFileTypes: true })
  .filter((entry) => entry.isFile())
  .map((entry) => relative(output, join(entry.parentPath, entry.name)))
const texts = Object.fromEntries(files.filter((path) => /\.(html|txt)$/.test(path)).map((path) => [path, readFileSync(join(output, path), 'utf8')]))
const readme = readFileSync(join(repository, 'README.md'), 'utf8')
const problems = [...siteProblems(files, texts), ...readmeProblems(readme, files, texts, (path) => existsSync(join(repository, path)))]

if (problems.length) {
  console.error(`problems in the built site or the README:\n${problems.join('\n')}`)
  process.exit(1)
}
console.log(`checked ${Object.keys(texts).length} files of the built site and the README`)
