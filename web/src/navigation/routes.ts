/** Every place that has its own address. */
export type Route =
  | { screen: 'compose' }
  | { screen: 'campaigns' }
  | { screen: 'campaign'; id: string }
  | { screen: 'not_found' }

export function readRoute(path: string): Route {
  const [section, id, ...rest] = path.split('/').filter((part) => part !== '')
  if (section === undefined) {
    return { screen: 'compose' }
  }
  if (section === 'campaigns' && rest.length === 0) {
    return id === undefined ? { screen: 'campaigns' } : { screen: 'campaign', id }
  }
  return { screen: 'not_found' }
}

export function pathOf(route: Route): string {
  switch (route.screen) {
    case 'compose':
    case 'not_found':
      return '/'
    case 'campaigns':
      return '/campaigns'
    case 'campaign':
      return `/campaigns/${encodeURIComponent(route.id)}`
  }
}

/** The entry of the menu that a place belongs to. */
export function sectionOf(route: Route): 'compose' | 'campaigns' | undefined {
  switch (route.screen) {
    case 'compose':
      return 'compose'
    case 'campaigns':
    case 'campaign':
      return 'campaigns'
    case 'not_found':
      return undefined
  }
}
