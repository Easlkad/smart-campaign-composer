import type { Role, User } from './user.ts'

export const roleNames: Record<Role, string> = { marketer: 'Pazarlamacı', approver: 'Onaylayıcı' }

/** Stands for the user where the name has no room: the first and the last name. */
export function initialsOf({ name }: User): string {
  const words = name.trim().split(/\s+/)
  const chosen = words.length > 1 ? [words[0]!, words.at(-1)!] : words
  return chosen.map((word) => [...word][0] ?? '').join('').toLocaleUpperCase('tr')
}
