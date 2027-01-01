// Would comparing the word "or" in a brief with the rule find wrong rules?
// Judges the saved answers of the second round, without asking Claude.
// Usage: node docs/claude-api/scripts/or-word-check.js
const fs = require('fs')
const path = require('path')

const root = path.join(__dirname, '../../..')
const readCases = (name) => JSON.parse(fs.readFileSync(path.join(root, 'backend/experiments/ruleshape', name), 'utf8'))
const briefs = new Map(
  ['existing_cases.json', 'compound_cases.json', 'second_round_cases.json']
    .flatMap(readCases)
    .map((testCase) => [`${testCase.group}/${testCase.name}`, testCase.brief]),
)
const answers = fs
  .readFileSync(path.join(root, 'docs/claude-api/64-rule-shapes-second-round-answers.jsonl'), 'utf8')
  .trim().split('\n').map((line) => JSON.parse(line))

const orWord = /(?<!\p{L})(veya|veyahut|yahut|ya\s*da|or|oder|ou|o)(?!\p{L})/iu
const warnings = new Map()
let withOr = 0
let withShared = 0
for (const { case: name, answers: tries } of answers) {
  const { rule } = JSON.parse(tries.at(-1))
  const brief = briefs.get(name)
  const hasGroups = rule.any_of.length > 1
  const listsCities = rule.conditions.some((condition) => condition.cities?.length > 1)
  withOr += hasGroups
  withShared += hasGroups && rule.conditions.length > 0
  const suspicious = orWord.test(brief) ? !hasGroups && !listsCities : hasGroups
  if (suspicious) {
    const key = `${hasGroups ? 'or only in the rule ' : 'or only in the brief'}  ${name}: ${brief}`
    warnings.set(key, (warnings.get(key) ?? 0) + 1)
  }
}
console.log(`${answers.length} answers, ${withOr} rules with groups, ${withShared} of them with shared conditions`)
console.log(`${[...warnings.values()].reduce((sum, count) => sum + count, 0)} warnings:`)
for (const [key, count] of warnings) console.log(`${count}x ${key}`)
console.log('The 3 silently wrong answers (compound/three-different) are', [...warnings.keys()].some((key) => key.includes('compound/three-different')) ? 'found' : 'not found')
