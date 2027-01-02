import { formatDateTime } from '../format.ts'
import { nameLanguage } from '../segment/languages.ts'
import type { Changes, HistoryEvent, TextChange } from './history.ts'

/** A sentence about an event. With a subject it begins with the name of the person. */
export interface EventDescription {
  subject: string
  text: string
  detail: string
}

const list = new Intl.ListFormat('tr')

/** With an A/B test the texts are told apart by their letter. */
export function describeEvent(event: HistoryEvent, testing: boolean): EventDescription {
  const { kind, version, by, details } = event
  const person = by?.name ?? 'Bilinmeyen kişi'
  const did = (text: string, ...more: string[]) => ({ subject: person, text, detail: [`Sürüm ${version}`, ...more].join(' · ') })
  const happened = (text: string, detail: string) => ({ subject: '', text, detail })

  switch (kind) {
    case 'created':
      return did('kampanyayı oluşturdu')
    case 'edited':
      return { subject: person, text: describeChanges(event.changes, testing, 'saklanan talimatları'), detail: describeSaves(event) }
    case 'instructed':
      return did(`talimatla ${describeChanges(event.changes, testing)}`, ...describeInstruction(details))
    case 'restored':
      return did('eski bir sürüme döndü', `Dönülen: sürüm ${details.from_version}`)
    case 'approval_requested':
      return did('onaya gönderdi')
    case 'request_ended':
      return happened('Kampanya değiştiği için onay talebi düştü', `Değiştiren: ${person}`)
    case 'approved':
      return did('onayladı', ...describeAccepted(details))
    case 'scheduled':
      return did('gönderimi zamanladı', ...(details.scheduled_at ? [`Başlangıç: ${formatDateTime(details.scheduled_at)}`] : []))
    case 'cancelled':
      return did('kampanyayı başlamadan iptal etti')
    case 'stopped':
      return did('gönderimi durdurdu')
    case 'declined':
      return happened('Yapay zekâ metni yazmayı reddetti', `Metni isteyen: ${person}`)
    case 'tracking_started':
      return happened('Geçmiş tutulmaya başladı', 'Önceki değişiklikler kayıtlı değil')
    default:
      return happened('Kampanyada bir işlem yapıldı', by ? `Yapan: ${by.name}` : '')
  }
}

function describeInstruction({ instruction, unfulfilled = [] }: HistoryEvent['details']): string[] {
  return [
    ...(instruction ? [`Talimat: “${instruction}”`] : []),
    ...(unfulfilled.length > 0 ? [`Yapılamayan: ${unfulfilled.map((quote) => `“${quote}”`).join(', ')}`] : []),
  ]
}

function describeSaves({ version, saves }: HistoryEvent): string {
  return saves > 1 ? `${saves} kayıt · sürüm ${version - saves + 1}–${version}` : `Sürüm ${version}`
}

const verbs: Record<TextChange['change'], string> = {
  edited: 'değiştirdi',
  added: 'ekledi',
  removed: 'kaldırdı',
  checked: 'yeniden değerlendirdi',
}

/** An instruction that was accepted is quoted anyway, so only other changes name the stored ones. */
function describeChanges(changes: Changes | null, testing: boolean, storedInstructions?: string): string {
  if (changes === null) return 'kampanyayı değiştirdi'
  const named = testing || changes.texts.some(({ variant }) => variant === 'b')
  const objects: Record<TextChange['change'], string[]> = { edited: [], added: [], removed: [], checked: [] }
  if (changes.rule) objects.edited.push('hedef kitleyi')
  if (changes.languages) objects.edited.push('mesaj dillerini')
  if (changes.instructions && storedInstructions) objects.edited.push(storedInstructions)
  if (changes.angle_b) objects.edited.push('B metninin yaklaşımını')
  for (const { language, variant, change } of changes.texts) {
    objects[change].push(nameLanguage(language) + (named ? ` ${variant.toUpperCase()} metnini` : ' metni'))
  }
  const clauses = (Object.keys(verbs) as TextChange['change'][])
    .filter((change) => objects[change].length > 0)
    .map((change) => `${list.format(objects[change])} ${verbs[change]}`)
  return clauses.join(', ') || 'değişiklik yapıp geri aldı'
}

/** What the approver has accepted although something was missing. */
function describeAccepted({ gaps_accepted, everyone_accepted, groups_accepted, fallbacks_accepted = [] }: HistoryEvent['details']): string[] {
  const accepted = [
    gaps_accepted && 'brief’in karşılanamayan kısımları',
    everyone_accepted && 'bütün müşterilere gönderim',
    groups_accepted && 'hedef kitledeki “veya”',
    fallbacks_accepted.length > 0 && `ana dildeki metni alacak diller (${fallbacks_accepted.map(nameLanguage).join(', ')})`,
  ].filter((text) => typeof text === 'string')
  return accepted.length > 0 ? [`Kabul edilen: ${list.format(accepted)}`] : []
}
