import { List, Plus } from '@lucide/vue'
import type { Component } from 'vue'

import type { Route } from './routes.ts'

interface MenuItem {
  to: Route
  label: string
  icon: Component
}

interface MenuGroup {
  /** The first group needs none. */
  title?: string
  items: MenuItem[]
}

/** A new entry is one line here, and its section in routes.ts. */
export const menu: MenuGroup[] = [
  {
    items: [
      { to: { screen: 'compose' }, label: 'Yeni kampanya', icon: Plus },
      { to: { screen: 'campaigns' }, label: 'Kampanyalar', icon: List },
    ],
  },
]
