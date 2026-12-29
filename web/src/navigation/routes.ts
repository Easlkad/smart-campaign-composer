/** Every place that has its own address. */
export type Route =
  | { screen: 'compose' }
  | { screen: 'campaign'; id: string }
  | { screen: 'not_found' }

export function readRoute(path: string): Route {
  const [section, id, ...rest] = path.split('/').filter((part) => part !== '')
  if (section === undefined) {
    return { screen: 'compose' }
  }
  if (section === 'campaigns' && id !== undefined && rest.length === 0) {
    return { screen: 'campaign', id }
  }
  return { screen: 'not_found' }
}

export function pathOf(route: Route): string {
  switch (route.screen) {
    case 'compose':
    case 'not_found':
      return '/'
    case 'campaign':
      return `/campaigns/${encodeURIComponent(route.id)}`
  }
}
