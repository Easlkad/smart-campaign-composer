import { ApiError } from './http.ts'

const messages: Record<string, string> = {
  invalid_brief: 'Brief 1 ile 2.000 karakter arasında olmalı.',
  brief_refused: 'Yapay zekâ bu brief’i işlemeyi reddetti. Brief’i değiştirip yeniden deneyin.',
  unusable_answer: 'Yapay zekâ geçerli bir sonuç üretemedi. Yeniden deneyin veya brief’i sadeleştirin.',
  llm_limit_reached: 'Bu saat için yapay zekâ kullanım sınırı doldu. Bir sonraki saatte yeniden deneyin.',
  llm_unavailable: 'Yapay zekâ servisine ulaşılamıyor. Biraz sonra yeniden deneyin.',
  campaign_not_found: 'Bu kampanya bulunamadı.',
  revision_not_found: 'Bu sürüm saklanmamış.',
  approval_request_changed: 'Siz düzenlerken kampanya onaya gönderildi. Son değişikliğinizi kaydederseniz bu talep düşer.',
  version_conflict: 'Bu kampanya başka bir yerde değiştirildi. Ekrandaki hali güncel değil.',
  already_approved: 'Bu kampanya başka bir yerde onaylandı. Ekrandaki hali güncel değil.',
  approval_not_requested: 'Bu kampanya onay beklemiyor: onaya gönderilmemiş veya sonradan değiştirilmiş. Ekrandaki hali güncel değil.',
  other_schedule: 'Bu kampanya başka bir yerde, başka bir saat için onaylandı. Ekrandaki hali güncel değil.',
  invalid_filter: 'Filtrelerden biri geçersiz. Filtreleri değiştirin veya temizleyin.',
  invalid_schedule: 'Başlama saati ileride ve en fazla 30 gün sonra olmalı. Başka bir saat seçin.',
  invalid_content: 'Metinlerde hata var. Düzeltip yeniden deneyin.',
  missing_texts: 'Kitlede, dilinde metin olmayan kişiler var. Eksik metni yazdırın veya ana dildeki metnin gitmesini kabul edin.',
  missing_variant: 'B metni bazı dillerde eksik. Eksik metni yazdırın veya B’yi kaldırın.',
  outdated_texts: 'Yeniden kontrol edilmesi gereken metin var. Kontrol edip uygun olduğunu belirtin veya yeniden yazdırın.',
  invalid_language: 'Brief’in dili anlaşılamadı. Hedef kitleyi yeniden bulun.',
  no_readers: 'Bu kitlede bu metni alacak, SMS veya email izni olan kimse yok. Bu yüzden yazdırılmadı.',
  no_recipients: 'Bu kitlede SMS veya email izni olan kimse yok.',
  gaps_not_accepted: 'Onaylamadan önce brief’in karşılanamayan kısımlarını kabul etmelisiniz.',
  everyone_not_accepted: 'Bu kampanya bütün müşterilere gidecek. Onaylamadan önce bunu kabul etmelisiniz.',
  groups_not_accepted: 'Onaylamadan önce hedef kitledeki “veya”nın doğru anlaşıldığını belirtmelisiniz.',
  invalid_rule: 'Hedef kitle kuralında hata var. Koşulları kontrol edip yeniden deneyin.',
  unclear_segment: 'Hedef kitle anlaşılamadığı için kampanya onaylanamaz.',
  not_signed_in: 'Oturumunuz sona erdiği için bu işlem yapılmadı. Yeniden deneyin.',
  not_allowed: 'Bu işlem için yetkiniz yok. Kampanyayı bir onaylayıcı onaylayabilir.',
  wrong_credentials: 'Kullanıcı adı veya parola yanlış.',
  sign_in_busy: 'Şu anda çok fazla kişi giriş yapıyor. Biraz sonra yeniden deneyin.',
  unreachable: 'Sunucuya ulaşılamıyor. Bağlantınızı kontrol edip yeniden deneyin.',
  interrupted: 'Bağlantı yarıda kesildi. Yeniden deneyin.',
}

/** The reasons of compose.DeclineReason. */
const declineReasons: Record<string, string> = {
  fraud: 'Brief, müşteriden bilgi veya para almak için başka bir kurum gibi davranıyor ya da onu kandırıyor görünüyor.',
  deception: 'Brief, gerçek olmayan bir vaat üzerine kurulu görünüyor.',
  illegal: 'Brief, bu şekilde satılması yasal olmayan bir ürünü tanıtıyor görünüyor.',
  hate_or_threat: 'Brief, hakaret, tehdit veya nefret içeriyor görünüyor.',
  personal_data: 'Brief, bir kişinin özel bilgisini açığa çıkarıyor görünüyor.',
}

/** The kinds of compose.PersonalDataKind. */
const personalData: Record<string, string> = {
  phone_number: 'cep telefonu numarası',
  email_address: 'kişisel email adresi',
  national_id: 'TC kimlik numarası',
  bank_account: 'IBAN',
  card_number: 'kart numarası',
}

export function errorMessage(error: unknown): string {
  const known = error instanceof ApiError ? describe(error) : undefined
  return known ?? 'Beklenmeyen bir hata oluştu. Yeniden deneyin.'
}

/** The same codes mean something else for a version that was saved long ago. */
export function restoreErrorMessage(error: unknown): string {
  switch (error instanceof ApiError && error.code) {
    case 'invalid_rule':
      return 'Bu sürümün hedef kitlesi artık geçerli değil. Örneğin bir şehir veya kategori kaldırılmış olabilir.'
    case 'invalid_content':
      return 'Bu sürümün metinleri bugünkü kurallara uymuyor.'
    case 'approval_request_changed':
      return 'Kampanya bu sırada onaya gönderildi. Geri getirirseniz bu talep düşer.'
    default:
      return errorMessage(error)
  }
}

/** The same codes mean something else for an instruction. Whatever goes wrong, the campaign is as it was. */
export function editErrorMessage(error: unknown): string {
  const parts = error instanceof ApiError && Array.isArray(error.details) ? error.details : []
  switch (error instanceof ApiError && error.code) {
    case 'invalid_instruction':
      return 'Talimat 1 ile 500 karakter arasında olmalı.'
    case 'instruction_refused':
      return 'Yapay zekâ bu talimatı uygulamayı reddetti. Kampanya değişmedi. Talimatı değiştirip yeniden deneyin.'
    case 'too_many_instructions':
      return 'Bu kampanyada saklanabilecek en fazla talimat var. Yeni istek için önce “Talimatlar” bölümünden birini silin.'
    case 'personal_data':
      return `Talimatta kişisel veri var: ${namePersonalData(parts)}. Yapay zekâya gönderilmedi. Silip yeniden deneyin.`
    case 'personal_data_in_text':
      return `Kampanyanın bir metninde kişisel veri var: ${namePersonalData(parts)}. Bu yüzden yapay zekâya gönderilmedi.`
    case 'unusable_answer':
      return 'Yapay zekâ geçerli bir öneri hazırlayamadı. Yeniden deneyin veya daha az şey isteyin.'
    case 'invalid_scope':
      return 'Seçtiğiniz metinler bu kampanyaya uymuyor. Seçimi değiştirip yeniden deneyin.'
    case 'alternatives_need_one_text':
      return 'Alternatifler tek bir metin için yazılır. Hangi dildeki metni istediğinizi belirtin.'
    case 'proposal_not_found':
      return 'Bu önerinin süresi doldu. Vazgeçip yeniden isteyin.'
    case 'approval_request_changed':
      return 'Kampanya bu sırada onaya gönderildi. Kabul ederseniz bu talep düşer.'
    case 'invalid_rule':
    case 'invalid_content':
    case 'invalid_language':
      return 'Bu öneri artık geçerli değil: izin verilen şehirler, diller veya sınırlar değişmiş. Vazgeçip yeniden isteyin.'
    default:
      return errorMessage(error)
  }
}

function describe({ code, details }: ApiError): string | undefined {
  const parts = Array.isArray(details) ? details : []
  switch (code) {
    case 'brief_refused':
      return describeRefusal(parts[0])
    case 'personal_data':
      return `Brief’te kişisel veri var: ${namePersonalData(parts)}. Brief yapay zekâya gönderilmedi. Kişiye ait bütün bilgileri, adı ve adresi de silip yeniden deneyin.`
    case 'personal_data_in_text':
      return `A metninde kişisel veri var: ${namePersonalData(parts)}. Bu yüzden yapay zekâya gönderilmedi ve B metni yazılamadı.`
    default:
      return messages[code]
  }
}

/** Explains a compose.DeclineReason. */
export function describeRefusal(reason: string): string {
  const known = declineReasons[reason]
  return known ? `Yapay zekâ bu kampanyanın metnini yazmayı reddetti. ${known} Brief’i değiştirip yeniden deneyin.` : messages.brief_refused
}

function namePersonalData(kinds: string[]): string {
  return kinds.map((kind) => personalData[kind] ?? 'kişisel bilgi').join(', ')
}
