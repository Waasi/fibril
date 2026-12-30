import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const docs = join(import.meta.dirname, '..')

test('VitePress is the only direct dependency', () => {
  const { dependencies = {}, devDependencies } = JSON.parse(readFileSync(join(docs, 'package.json'), 'utf8'))
  assert.deepEqual(Object.keys({ ...dependencies, ...devDependencies }), ['vitepress'])
})

test('the repository has no Node.js files outside docs', () => {
  assert.equal(existsSync(join(docs, '../package.json')), false)
})
