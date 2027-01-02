/** A part of a text, in its original spelling. */
export interface Piece {
  text: string
  changed: boolean
}

/** Both texts in full. What is not changed is the same in both. */
export interface Comparison {
  before: Piece[]
  after: Piece[]
}

/** What stands at the same place in both texts. Same and changed blocks take turns. */
interface Block {
  same: boolean
  before: string
  after: string
}

/** Positions of a token that both texts have. */
type Pair = [before: number, after: number]

/** Enough for normal emails of the greatest length. Above it the browser would stop for too long. */
const maxCells = 10_000_000

/** What the segmenter would take apart: variables, links, and numbers with their percent sign. */
const unbroken = /\{\{[^{}]*\}\}|https?:\/\/\S+|%?\p{N}+(?:[.,:]\p{N}+)*%?(?![\p{L}\p{N}\p{M}])/gu
/** A number after it belongs to a name, such as "iphone15". Safari before 16.4 cannot even load a pattern that looks behind. */
const endsInWord = /[\p{L}\p{N}]$/u
/** Spaces and punctuation within a line. */
const separator = /^[^\p{L}\p{N}\p{Extended_Pictographic}\p{Regional_Indicator}\n]*$/u

/** Finds the words that are different. */
export function compareTexts(before: string, after: string): Comparison {
  const blocks = joinChanges(findBlocks(splitText(before), splitText(after)))
  const collect = (side: 'before' | 'after') =>
    blocks.filter((block) => block[side] !== '').map((block) => ({ text: block[side], changed: !block.same }))
  return { before: collect('before'), after: collect('after') }
}

function splitText(text: string): string[] {
  const splitWords = chooseSplitter()
  const tokens: string[] = []
  let done = 0
  for (const match of text.matchAll(unbroken)) {
    if (/^[%\p{N}]/u.test(match[0]) && endsInWord.test(text.slice(Math.max(0, match.index - 2), match.index))) continue
    tokens.push(...splitWords(text.slice(done, match.index)), match[0])
    done = match.index + match[0].length
  }
  return [...tokens, ...splitWords(text.slice(done))]
}

/** Firefox before 125 has no segmenter. There, punctuation and emojis stay with their word. */
function chooseSplitter(): (text: string) => string[] {
  if (!('Segmenter' in Intl)) return (text) => text.split(/(\s+)/).filter((part) => part !== '')
  const words = new Intl.Segmenter('tr', { granularity: 'word' })
  return (text) => Array.from(words.segment(text), ({ segment }) => segment)
}

function findBlocks(before: string[], after: string[]): Block[] {
  const blocks: Block[] = []
  function add(same: boolean, old: string, now: string) {
    const last = blocks.at(-1)
    if (last?.same === same) {
      last.before += old
      last.after += now
    } else if (old !== '' || now !== '') {
      blocks.push({ same, before: old, after: now })
    }
  }

  let [i, j] = [0, 0]
  for (const [nextI, nextJ] of findPairs(before, after)) {
    add(false, before.slice(i, nextI).join(''), after.slice(j, nextJ).join(''))
    add(true, before[nextI]!, after[nextJ]!)
    i = nextI + 1
    j = nextJ + 1
  }
  add(false, before.slice(i).join(''), after.slice(j).join(''))
  return blocks
}

/** A space between two changed words belongs to the change. Otherwise a new sentence would look like many small changes. */
function joinChanges(blocks: Block[]): Block[] {
  const joined: Block[] = []
  blocks.forEach((block, index) => {
    const last = joined.at(-1)
    const inside = index > 0 && index < blocks.length - 1
    const same = block.same && !(inside && separator.test(block.before))
    if (last && !last.same && !same) {
      last.before += block.before
      last.after += block.after
    } else {
      joined.push({ ...block, same })
    }
  })
  return joined
}

function findPairs(before: string[], after: string[]): Pair[] {
  // The same letter can be written as one or as two characters, which nobody sees.
  const old = before.map((token) => token.normalize())
  const now = after.map((token) => token.normalize())
  const shorter = Math.min(old.length, now.length)

  // Most edits are small, so only the middle has to be searched.
  let start = 0
  while (start < shorter && old[start] === now[start]) start++
  let end = 0
  while (end < shorter - start && old.at(-1 - end) === now.at(-1 - end)) end++

  const middle = findLongestRow(old.slice(start, old.length - end), now.slice(start, now.length - end))
  return [
    ...Array.from({ length: start }, (_, index): Pair => [index, index]),
    ...middle.map(([i, j]): Pair => [start + i, start + j]),
    ...Array.from({ length: end }, (_, index): Pair => [old.length - end + index, now.length - end + index]),
  ]
}

/** The longest row of tokens that both lists have in the same order. Empty when the lists are too long to search. */
function findLongestRow(old: string[], now: string[]): Pair[] {
  const width = now.length + 1
  if ((old.length + 1) * width > maxCells) return []

  // How long the row can still get from two positions on.
  const lengths = new Uint16Array((old.length + 1) * width)
  for (let i = old.length - 1; i >= 0; i--) {
    for (let j = now.length - 1; j >= 0; j--) {
      const cell = i * width + j
      lengths[cell] = old[i] === now[j] ? lengths[cell + width + 1]! + 1 : Math.max(lengths[cell + width]!, lengths[cell + 1]!)
    }
  }

  const row: Pair[] = []
  let [i, j] = [0, 0]
  while (i < old.length && j < now.length) {
    const cell = i * width + j
    if (old[i] === now[j]) row.push([i++, j++])
    else if (lengths[cell + width]! >= lengths[cell + 1]!) i++
    else j++
  }
  return row
}
