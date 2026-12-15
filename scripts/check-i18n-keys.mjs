import fs from 'node:fs'
import path from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const locales = ['zh-CN', 'en-US']
const messages = Object.fromEntries(
  locales.map((locale) => [
    locale,
    JSON.parse(fs.readFileSync(path.join(root, 'i18n', `${locale}.json`), 'utf8'))
  ])
)

const failures = []
const zhKeys = new Set(Object.keys(messages['zh-CN']))
const enKeys = new Set(Object.keys(messages['en-US']))

for (const key of [...zhKeys].filter((key) => !enKeys.has(key))) {
  failures.push(`en-US is missing ${key}`)
}
for (const key of [...enKeys].filter((key) => !zhKeys.has(key))) {
  failures.push(`zh-CN is missing ${key}`)
}

const walk = (dir) => {
  if (!fs.existsSync(dir)) return []
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const file = path.join(dir, entry.name)
    return entry.isDirectory() ? walk(file) : [file]
  })
}

const portalSourceFiles = [
  ...walk(path.join(root, 'frontend/apps/main/src/features/portal')),
  ...walk(path.join(root, 'frontend/apps/main/src/views/portal')),
  ...walk(path.join(root, 'frontend/apps/main/src/layouts/portal')),
  ...walk(path.join(root, 'frontend/apps/main/src/features/command/providers')).filter((file) =>
    path.basename(file).startsWith('usePortal')
  ),
  path.join(root, 'frontend/apps/main/src/views/account/profile/ProfileEditView.vue'),
  path.join(root, 'frontend/apps/main/src/views/auth/UserLoginView.vue'),
  path.join(root, 'frontend/apps/main/src/composables/useUnifiedLogin.js'),
  ...walk(path.join(root, 'cmd')).filter((file) => /^portal.*\.go$/.test(path.basename(file)))
].filter((file) => /\.(vue|js|go)$/.test(file))

const keyPattern =
  /(?:\$t|\bt(?:c|e)?|\blcl\.T[cCs]?|\blabel)\(\s*["']([A-Za-z0-9_.{}-]+)["']/g
const referencedKeys = new Map()

for (const file of portalSourceFiles) {
  const source = fs.readFileSync(file, 'utf8')
  for (const match of source.matchAll(keyPattern)) {
    const key = match[1]
    if (!referencedKeys.has(key)) referencedKeys.set(key, [])
    referencedKeys.get(key).push(path.relative(root, file))
  }
}

for (const [key, files] of referencedKeys) {
  for (const locale of locales) {
    if (!messages[locale][key]) {
      failures.push(`${locale} is missing ${key} referenced by ${files.join(', ')}`)
    }
  }
}

const portalTemplateFiles = [
  ...walk(path.join(root, 'frontend/apps/main/src/features/portal')),
  ...walk(path.join(root, 'frontend/apps/main/src/views/portal')),
  ...walk(path.join(root, 'frontend/apps/main/src/layouts/portal')),
  path.join(root, 'frontend/apps/main/src/views/account/profile/ProfileEditView.vue'),
  path.join(root, 'frontend/apps/main/src/views/auth/UserLoginView.vue')
].filter((file) => file.endsWith('.vue'))

const allowedEnglish = new Set(['Ctrl'])

const templateText = (html) => {
  const nodes = []
  let index = 0
  while (index < html.length) {
    const start = html.indexOf('<', index)
    if (start === -1) {
      nodes.push(html.slice(index))
      break
    }
    nodes.push(html.slice(index, start))
    let cursor = start + 1
    let quote = ''
    while (cursor < html.length) {
      const char = html[cursor]
      if (quote) {
        if (char === quote) quote = ''
      } else if (char === '"' || char === "'") {
        quote = char
      } else if (char === '>') {
        break
      }
      cursor++
    }
    index = cursor + 1
  }
  return nodes.join(' ')
}

const staticAttributeText = (html) => {
  const values = []
  for (const tag of html.matchAll(/<[^>]*>/g)) {
    for (const attribute of tag[0].matchAll(/([:@\w-]+)(?:="([^"]*)")?/g)) {
      if (attribute[1].startsWith(':') || attribute[1].startsWith('v-') || attribute[1].startsWith('@')) {
        continue
      }
      if (!['placeholder', 'title', 'aria-label', 'alt'].includes(attribute[1])) continue
      values.push(attribute[2] || '')
    }
  }
  return values.join(' ')
}

for (const file of portalTemplateFiles) {
  const source = fs
    .readFileSync(file, 'utf8')
    .replace(/<script[\s\S]*?<\/script>/g, '')
    .replace(/<style[\s\S]*?<\/style>/g, '')
    .replace(/<!--[\s\S]*?-->/g, '')

  const snippets = [templateText(source), staticAttributeText(source)].map((snippet) =>
    snippet.replace(/\{\{[\s\S]*?\}\}/g, ' ')
  )
  for (const snippet of snippets) {
    const words = snippet.match(/[A-Za-z]{2,}/g) || []
    const unexpected = words.filter((word) => !allowedEnglish.has(word))
    if (unexpected.length) {
      failures.push(
        `${path.relative(root, file)} has hardcoded English: ${unexpected.join(', ')}`
      )
    }
  }
}

if (failures.length) {
  console.error(failures.join('\n'))
  process.exit(1)
}

console.log(
  `i18n ok: ${zhKeys.size} keys, ${referencedKeys.size} portal keys, ${portalTemplateFiles.length} portal templates`
)
