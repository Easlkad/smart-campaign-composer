/**
 * Names a notice by everything that it is about, such as the text that it
 * warns of. When any of that changes it is another notice and shows up again.
 */
export function noticeId(kind: string, ...about: string[]): string {
  return `${kind}.${hash(JSON.stringify(about))}`
}

/** FNV-1a. Short enough to store, and no secret depends on it. */
function hash(text: string): string {
  let value = 0x811c9dc5
  for (let index = 0; index < text.length; index++) {
    value = Math.imul(value ^ text.charCodeAt(index), 0x01000193)
  }
  return (value >>> 0).toString(36)
}
