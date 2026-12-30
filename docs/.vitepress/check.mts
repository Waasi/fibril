import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { siteProblems } from './output.mts'

const output = join(import.meta.dirname, 'dist')
const paths = readdirSync(output, { recursive: true, encoding: 'utf8' })
const texts = paths.filter((path) => /\.(html|txt)$/.test(path)).map((path) => [path, readFileSync(join(output, path), 'utf8')])
const problems = siteProblems(paths, Object.fromEntries(texts))

if (problems.length) {
  console.error(`problems in the built site:\n${problems.join('\n')}`)
  process.exit(1)
}
console.log(`checked ${texts.length} files of the built site`)
