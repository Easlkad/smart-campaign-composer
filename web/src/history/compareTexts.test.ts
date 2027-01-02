import assert from 'node:assert/strict'
import { test } from 'node:test'

import { compareTexts, type Piece } from './compareTexts.ts'

/** Shows both texts with brackets around what is changed. */
function compare(before: string, after: string): [string, string] {
  const comparison = compareTexts(before, after)
  const show = (pieces: Piece[]) => pieces.map(({ text, changed }) => (changed ? `[${text}]` : text)).join('')
  return [show(comparison.before), show(comparison.after)]
}

function read(pieces: Piece[]): string {
  return pieces.map(({ text }) => text).join('')
}

test('changed, added and removed words', () => {
  assert.deepEqual(compare('Hemen tamamla, indirim kazan.', 'Bugün tamamla, indirim kazan.'), ['[Hemen] tamamla, indirim kazan.', '[Bugün] tamamla, indirim kazan.'])
  assert.deepEqual(compare('Sepetin bekliyor', 'Sepetin seni bekliyor'), ['Sepetin bekliyor', 'Sepetin [seni ]bekliyor'])
  assert.deepEqual(compare('Sepetin seni bekliyor', 'Sepetin bekliyor'), ['Sepetin [seni ]bekliyor', 'Sepetin bekliyor'])
})

test('equal and empty texts', () => {
  assert.deepEqual(compare('Aynı metin', 'Aynı metin'), ['Aynı metin', 'Aynı metin'])
  assert.deepEqual(compareTexts('', ''), { before: [], after: [] })
  assert.deepEqual(compare('', 'Yeni'), ['', '[Yeni]'])
  assert.deepEqual(compare('Eski', ''), ['[Eski]', ''])
})

test('a new sentence is one change, but paragraphs stay apart', () => {
  assert.deepEqual(compare('Merhaba, hemen gel!', 'Merhaba, yarın bekleriz!'), ['Merhaba, [hemen gel]!', 'Merhaba, [yarın bekleriz]!'])
  assert.deepEqual(compare('bir\n\niki', 'üç\n\ndört'), ['[bir]\n\n[iki]', '[üç]\n\n[dört]'])
})

test('Turkish letters', () => {
  assert.deepEqual(compare('Ilık çay', 'İlik çay'), ['[Ilık] çay', '[İlik] çay'])
  assert.deepEqual(compare('kış ÜRÜNLERİ', 'kiş ürünleri'), ['[kış ÜRÜNLERİ]', '[kiş ürünleri]'])
  assert.deepEqual(compare('Ankara’daki mağaza', 'İzmir’deki mağaza'), ['[Ankara’daki] mağaza', '[İzmir’deki] mağaza'])
})

test('a letter in two characters is the same letter, and keeps its spelling', () => {
  const split = 'şığ güneş İyi'.normalize('NFD')
  assert.notEqual(split, 'şığ güneş İyi')
  assert.deepEqual(compareTexts(split, 'şığ güneş İyi'), { before: [{ text: split, changed: false }], after: [{ text: 'şığ güneş İyi', changed: false }] })
})

test('an emoji is never cut', () => {
  assert.deepEqual(compare('Hazır 👩‍👩‍👧 mı?', 'Hazır 👩‍👩‍👦 mı?'), ['Hazır [👩‍👩‍👧] mı?', 'Hazır [👩‍👩‍👦] mı?'])
  assert.deepEqual(compare('Harika 👍🏻', 'Harika 👍🏿'), ['Harika [👍🏻]', 'Harika [👍🏿]'])
  assert.deepEqual(compare('Kargo 🇹🇷', 'Kargo 🇹🇲'), ['Kargo [🇹🇷]', 'Kargo [🇹🇲]'])
  assert.deepEqual(compare('Bitti🎉', 'Bitti🎉🎉'), ['Bitti🎉', 'Bitti🎉[🎉]'])
  assert.deepEqual(compare('1️⃣ Seç', '2️⃣ Seç'), ['[1️⃣] Seç', '[2️⃣] Seç'])
  // It is no space, so it does not disappear in the change around it.
  assert.deepEqual(compare('eski 🎁 kutu', 'yeni 🎁 paket'), ['[eski] 🎁 [kutu]', '[yeni] 🎁 [paket]'])
})

test('variables, numbers and links are changed as a whole', () => {
  assert.deepEqual(compare('Merhaba {{first_name}}, gel', 'Merhaba {{last_name}}, gel'), ['Merhaba [{{first_name}}], gel', 'Merhaba [{{last_name}}], gel'])
  assert.deepEqual(compare('{{first_name}}, %20 indirim', '{{first_name}}, %30 indirim'), ['{{first_name}}, [%20] indirim', '{{first_name}}, [%30] indirim'])
  assert.deepEqual(compare('1.250,50 TL, saat 10:30', '1.350,50 TL, saat 10:45'), ['[1.250,50] TL, saat [10:30]', '[1.350,50] TL, saat [10:45]'])
  assert.deepEqual(compare('Bak: https://ornek.com/a?x=1 hemen', 'Bak: https://ornek.com/b?x=1 hemen'), ['Bak: [https://ornek.com/a?x=1] hemen', 'Bak: [https://ornek.com/b?x=1] hemen'])
  assert.deepEqual(compare('Merhaba {{first_name', 'Merhaba {{first_name}}'), ['Merhaba [{{first_name]', 'Merhaba [{{first_name}}]'])
})

test('a number within a name stays with it', () => {
  assert.deepEqual(compare('iphone15 kılıfı', 'iphone16 kılıfı'), ['[iphone15] kılıfı', '[iphone16] kılıfı'])
})

test('a browser without a segmenter compares whole words with their punctuation', () => {
  const segmenter = Object.getOwnPropertyDescriptor(Intl, 'Segmenter')!
  Reflect.deleteProperty(Intl, 'Segmenter')
  try {
    assert.deepEqual(compare('Merhaba {{first_name}}, hemen gel! 👩‍👩‍👧', 'Merhaba {{first_name}}, yarın gel! 👩‍👩‍👦'), ['Merhaba {{first_name}}, [hemen] gel! [👩‍👩‍👧]', 'Merhaba {{first_name}}, [yarın] gel! [👩‍👩‍👦]'])
  } finally {
    Object.defineProperty(Intl, 'Segmenter', segmenter)
  }
})

/** The greatest length of an email, see backend/internal/content/content.go. */
const longest = 5000
const sentence = 'Merhaba {{first_name}}, İstanbul’daki mağazamızda %30 indirim seni bekliyor 🎉\n'
const long = sentence.repeat(Math.ceil(longest / sentence.length)).slice(0, longest)

test('a small change in a long text stays small', () => {
  const words = long.split(' ')
  const changed = words.map((word, index) => (index === 3 || index === words.length - 4 ? 'DEĞİŞTİ' : word)).join(' ')
  const { before, after } = compareTexts(long, changed)
  assert.equal(after.filter((piece) => piece.changed).length, 2)
  assert.deepEqual(after.filter((piece) => piece.changed).map(({ text }) => text), ['DEĞİŞTİ', 'DEĞİŞTİ'])
  assert.equal(read(before), long)
  assert.equal(read(after), changed)
})

test('texts that are too long to search are still shown in full', () => {
  const [dots, dashes] = [`a${'.!'.repeat(2500)}z`, `a${'-?'.repeat(2500)}z`]
  const { before, after } = compareTexts(dots, dashes)
  assert.deepEqual(before.map(({ text, changed }) => [text.length, changed]), [[1, false], [5000, true], [1, false]])
  assert.equal(read(after), dashes)
})

test('nothing is lost, and what is unchanged is the same in both', () => {
  const parts = ['ışık', 'İZMİR', ' ', '  ', '\n', ', ', '{{first_name}}', '{{', '}}', '%20', '👩‍👩‍👧', '🇹🇷', '❤️', 'ş'.normalize('NFD'), 'https://a.com/x', '’']
  let seed = 7
  const next = (limit: number) => (seed = (seed * 48271) % 2147483647) % limit
  const write = () => Array.from({ length: next(25) }, () => parts[next(parts.length)]).join('')
  for (let round = 0; round < 500; round++) {
    const [old, now] = [write(), write()]
    const { before, after } = compareTexts(old, now)
    assert.equal(read(before), old)
    assert.equal(read(after), now)
    const unchanged = (pieces: Piece[]) => read(pieces.filter(({ changed }) => !changed)).normalize()
    assert.equal(unchanged(before), unchanged(after))
  }
})
