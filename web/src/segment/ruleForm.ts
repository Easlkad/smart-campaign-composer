import { groupsOf, type Condition, type Range, type Rule } from './rule.ts'

// The limits of backend/internal/segment/validate.go. The backend checks them
// again; here they explain a mistake next to its field.
/** Of the whole rule, with the conditions of its groups. */
export const maxConditions = 20
const maxDays = 3650
const limits: Record<Exclude<Condition['type'], 'city'>, number> = {
  carts: 1000,
  orders: 1000,
  total_spent: 10_000_000,
  membership: maxDays,
}

/** How the bounds of a range are written. "none" is a count of zero. */
export type Comparison = 'at_least' | 'at_most' | 'between' | 'none'

/** An empty number field holds an empty string. */
export type NumberInput = number | ''

/** The fields of any condition. Each type uses only some of them. */
export interface ConditionForm {
  /** Tells the conditions of a form apart, also when one is removed. */
  id: number
  type: Condition['type']
  cities: string[]
  comparison: Comparison
  min: NumberInput
  max: NumberInput
  withinDays: NumberInput
  /** Empty for every category. */
  category: string
}

/** One side of an "or". */
export interface GroupForm {
  id: number
  conditions: ConditionForm[]
}

/** Never has exactly one group: one side alone is no "or". */
export interface RuleForm {
  conditions: ConditionForm[]
  groups: GroupForm[]
}

let lastID = 0

export function newCondition(type: Condition['type']): ConditionForm {
  return { id: ++lastID, type, cities: [], comparison: 'at_least', min: 1, max: '', withinDays: 30, category: '' }
}

function newGroup(conditions: ConditionForm[] = []): GroupForm {
  return { id: ++lastID, conditions }
}

export function toForm(rule: Rule): RuleForm {
  return {
    conditions: rule.conditions.map(conditionToForm),
    groups: groupsOf(rule).map((group) => newGroup(group.conditions.map(conditionToForm))),
  }
}

/** Expects a form without problems. */
export function toRule({ conditions, groups }: RuleForm): Rule {
  const any_of = groups.map((group) => ({ conditions: group.conditions.map(formToCondition) }))
  return { conditions: conditions.map(formToCondition), ...(any_of.length > 0 && { any_of }) }
}

/** Adds another way to belong to the audience. The first time, what was there becomes the first way. */
export function addAlternative(form: RuleForm): RuleForm {
  if (form.groups.length > 0) {
    return { ...form, groups: [...form.groups, newGroup()] }
  }
  return { conditions: [], groups: [newGroup(form.conditions), newGroup()] }
}

/** Without another side, the conditions of the last one apply to everybody. */
export function removeGroup(form: RuleForm, id: number): RuleForm {
  const groups = form.groups.filter((group) => group.id !== id)
  if (groups.length > 1) {
    return { ...form, groups }
  }
  return { conditions: [...form.conditions, ...groups.flatMap((group) => group.conditions)], groups: [] }
}

export function countConditions({ conditions, groups }: RuleForm): number {
  return conditions.length + groups.reduce((count, group) => count + group.conditions.length, 0)
}

export function isValid({ conditions, groups }: RuleForm): boolean {
  const all = [...conditions, ...groups.flatMap((group) => group.conditions)]
  return groups.every((group) => group.conditions.length > 0) && all.every((condition) => findProblem(condition) === undefined)
}

/** Says what must be corrected in a condition, or nothing. */
export function findProblem(form: ConditionForm): string | undefined {
  if (form.type === 'city') {
    return form.cities.length === 0 ? 'En az bir şehir seçin.' : undefined
  }
  const limit = limits[form.type]
  const { min, max } = toRange(form)
  const bounds = [usesMin(form) ? min : 0, usesMax(form) ? max : 0]
  if (!bounds.every((bound) => isWholeNumber(bound, 0, limit))) {
    return `Değer 0 ile ${limit.toLocaleString('tr-TR')} arasında bir tam sayı olmalı.`
  }
  if (min !== undefined && max !== undefined && min > max) {
    return 'Alt sınır üst sınırdan büyük olamaz.'
  }
  if (hasPeriod(form) && !isWholeNumber(form.withinDays, 1, maxDays)) {
    return `Gün sayısı 1 ile ${maxDays.toLocaleString('tr-TR')} arasında bir tam sayı olmalı.`
  }
  return undefined
}

export function hasPeriod(form: ConditionForm): boolean {
  return form.type !== 'city' && form.type !== 'membership'
}

export function hasCategory(form: ConditionForm): boolean {
  return form.type === 'carts' || form.type === 'orders'
}

export function usesMin({ comparison }: ConditionForm): boolean {
  return comparison === 'at_least' || comparison === 'between'
}

export function usesMax({ comparison }: ConditionForm): boolean {
  return comparison === 'at_most' || comparison === 'between'
}

function conditionToForm(condition: Condition): ConditionForm {
  const form = newCondition(condition.type)
  switch (condition.type) {
    case 'city':
      return { ...form, cities: [...condition.cities] }
    case 'carts':
    case 'orders': {
      const { count, within_days, category = '' } = condition
      const bounds = readRange(count)
      const comparison = count.max === 0 ? 'none' : bounds.comparison
      return { ...form, ...bounds, comparison, withinDays: within_days, category }
    }
    case 'total_spent':
      return { ...form, ...readRange(condition.amount_try), withinDays: condition.within_days }
    case 'membership':
      return { ...form, ...readRange(condition.days) }
  }
}

/** Expects a form without problems. */
export function formToCondition(form: ConditionForm): Condition {
  const range = toRange(form)
  const within_days = Number(form.withinDays)
  switch (form.type) {
    case 'city':
      return { type: 'city', cities: [...form.cities] }
    case 'carts':
    case 'orders':
      return { type: form.type, count: range, within_days, ...(form.category && { category: form.category }) }
    case 'total_spent':
      return { type: 'total_spent', amount_try: range, within_days }
    case 'membership':
      return { type: 'membership', days: range }
  }
}

function readRange({ min, max }: Range): Pick<ConditionForm, 'comparison' | 'min' | 'max'> {
  if (max === undefined) {
    return { comparison: 'at_least', min: min ?? '', max: '' }
  }
  return { comparison: min === undefined ? 'at_most' : 'between', min: min ?? '', max }
}

function toRange(form: ConditionForm): Range {
  if (form.comparison === 'none') {
    return { max: 0 }
  }
  return {
    ...(usesMin(form) && form.min !== '' && { min: form.min }),
    ...(usesMax(form) && form.max !== '' && { max: form.max }),
  }
}

function isWholeNumber(value: NumberInput | undefined, min: number, max: number): boolean {
  return typeof value === 'number' && Number.isInteger(value) && value >= min && value <= max
}
