import type { Component } from 'vue'

import CampaignsScreen from '../screens/CampaignsScreen.vue'
import ComposeScreen from '../screens/ComposeScreen.vue'
import NotFoundScreen from '../screens/NotFoundScreen.vue'
import type { Route } from './routes.ts'

interface Screen {
  title: string
  component: Component
}

/** A new screen needs an address in routes.ts and one line here. */
export const screens: Record<Route['screen'], Screen> = {
  compose: { title: 'Yeni kampanya', component: ComposeScreen },
  campaigns: { title: 'Kampanyalar', component: CampaignsScreen },
  campaign: { title: 'Kampanya', component: ComposeScreen },
  not_found: { title: 'Sayfa bulunamadı', component: NotFoundScreen },
}
