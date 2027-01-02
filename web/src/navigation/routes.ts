/** Every place that has its own address. */
export type Route =
  | { screen: 'compose' }
  /** The search is what follows the "?". Only the screen knows what it means. */
  | { screen: 'campaigns'; search?: string }
  | { screen: 'campaign'; id: string }
  | { screen: 'not_found' }

export function readRoute({ pathname, search }: { pathname: string; search: string }): Route {
  const [section, id, ...rest] = pathname.split('/').filter((part) => part !== '')
  if (section === undefined) {
    return { screen: 'compose' }
  }
  if (section === 'campaigns' && rest.length === 0) {
    return id === undefined ? campaignsRoute(search.replace(/^\?/, '')) : { screen: 'campaign', id }
  }
  return { screen: 'not_found' }
}

export function campaignsRoute(search: string): Route {
  return search === '' ? { screen: 'campaigns' } : { screen: 'campaigns', search }
}

export function pathOf(route: Route): string {
  switch (route.screen) {
    case 'compose':
    case 'not_found':
      return '/'
    case 'campaigns':
      return route.search ? `/campaigns?${route.search}` : '/campaigns'
    case 'campaign':
      return `/campaigns/${encodeURIComponent(route.id)}`
  }
}

/** Whether the open screen only has to show something else, instead of being opened again. */
export function onlySearchDiffers(one: Route, other: Route): boolean {
  return one.screen === 'campaigns' && other.screen === 'campaigns' && one.search !== other.search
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
