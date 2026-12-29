// Copies Claude Code sessions into this folder without private data.
//
//   node ai-sessions/export.mjs <session.jsonl>...
//
// Only known fields are copied, so new kinds of records cannot leak. Words
// that no pattern can know, one regular expression per line, belong into
// ai-sessions/private-words.txt, which git ignores.
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { basename, join } from 'node:path'

const folder = import.meta.dirname
const hidden = '[REDACTED]'

const email = /[\w.%+-]+@[\w-]+(?:\.[\w-]+)*\.[a-z]{2,}/gi
const harmlessEmail = /@(?:[\w-]+\.)*(?:example\.com|test)$|@v\d/i
const secrets = [
  /sk-ant-[\w-]{16,}/g,
  /gh[pousr]_\w{20,}/g,
  /eyJ[\w-]{20,}\.[\w-]{10,}/g,
  /Bearer [\w.-]{20,}/g,
]
// The separators can be escaped several times, in JSON inside JSON.
const personalFolders = [
  /(?:\b[a-z]:|\/mnt\/[a-z]|\/[a-z])?[\\/]*\bUsers[\\/]+[\w.-]+/gi,
  /(?:\b[a-z]:|\/mnt\/[a-z]|\/[a-z])[\\/]+Personal\b/gi,
  /\/home\/[\w-]+/g,
  /\b[a-z]--Personal\b/gi,
]

function readPrivateWords() {
  const path = join(folder, 'private-words.txt')
  const lines = existsSync(path) ? readFileSync(path, 'utf8').split(/\r?\n/) : []
  return lines.filter((line) => line.trim() !== '').map((line) => new RegExp(line.trim(), 'gi'))
}

/** The name in front of an address also appears alone, such as in commands. */
function findNames(text) {
  const names = new Set()
  for (const address of text.match(email) ?? []) {
    const name = address.split('@')[0].replace(/\d+$/, '')
    if (!harmlessEmail.test(address) && name.length >= 5) {
      names.add(name)
    }
  }
  return [...names].map((name) => new RegExp(`${RegExp.escape(name)}\\d*`, 'gi'))
}

function createMask(patterns, counts) {
  return (text) => {
    const count = (kind) => {
      counts[kind] = (counts[kind] ?? 0) + 1
      return hidden
    }
    let masked = text.replace(email, (address) => (harmlessEmail.test(address) ? address : count('email')))
    for (const [kind, list] of Object.entries(patterns)) {
      for (const pattern of list) {
        masked = masked.replace(pattern, () => count(kind))
      }
    }
    return masked
  }
}

/** Notes that Claude Code adds for the model. The user did not write them. */
function withoutReminders(text) {
  return text.replace(/<system-reminder>[\s\S]*?<\/system-reminder>\s*/g, '')
}

function mapText(value, mask) {
  if (typeof value === 'string') return mask(value)
  if (Array.isArray(value)) return value.map((item) => mapText(item, mask))
  if (value !== null && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([key, item]) => [mask(key), mapText(item, mask)]))
  }
  return value
}

/** Pictures cannot be searched for private data, so they are left out. */
function copyBlock(block) {
  switch (block.type) {
    case 'text':
      return { type: 'text', text: withoutReminders(block.text) }
    case 'thinking':
      return { type: 'thinking', thinking: block.thinking }
    case 'tool_use':
      return { type: 'tool_use', id: block.id, name: block.name, input: block.input }
    case 'tool_result':
      return { type: 'tool_result', tool_use_id: block.tool_use_id, is_error: block.is_error, content: copyContent(block.content) }
    default:
      return { type: block.type, removed: true }
  }
}

function copyContent(content) {
  if (typeof content === 'string') return withoutReminders(content)
  return (content ?? []).map(copyBlock).filter((block) => block.text !== '' && block.thinking !== '')
}

function copyRecord(record) {
  if ((record.type !== 'user' && record.type !== 'assistant') || !record.message || record.isMeta) {
    return undefined
  }
  const { role, model, content } = record.message
  const copied = copyContent(content)
  if (copied.length === 0) return undefined
  return {
    type: record.type,
    uuid: record.uuid,
    parentUuid: record.parentUuid,
    timestamp: record.timestamp,
    isCompactSummary: record.isCompactSummary,
    message: { role, model, content: copied },
  }
}

function exportSession(path) {
  const source = readFileSync(path, 'utf8')
  const counts = {}
  const patterns = { secret: secrets, name: findNames(source), folder: personalFolders, 'private word': readPrivateWords() }
  const mask = createMask(patterns, counts)

  const records = source.split('\n').filter((line) => line.trim() !== '').map((line) => copyRecord(JSON.parse(line)))
  const output = records
    .filter((record) => record !== undefined)
    .map((record) => JSON.stringify(mapText(record, mask)) + '\n')
    .join('')

  const left = Object.entries({ ...patterns, email: [email] }).flatMap(([kind, list]) =>
    list.flatMap((pattern) => output.match(pattern) ?? []).filter((found) => !harmlessEmail.test(found)).map(() => kind),
  )
  if (left.length > 0) {
    throw new Error(`nothing was written, still private: ${[...new Set(left)].join(', ')}`)
  }
  const target = join(folder, basename(path))
  writeFileSync(target, output)
  console.log(`${target}: ${output.split('\n').length - 1} records, ${(output.length / 1e6).toFixed(1)} MB, masked`, counts)
}

const sessions = process.argv.slice(2)
if (sessions.length === 0) {
  console.error('usage: node ai-sessions/export.mjs <session.jsonl>...')
  process.exit(2)
}
sessions.forEach(exportSession)
