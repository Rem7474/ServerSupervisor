import type { Component } from 'vue'
import type { RouteRecordRaw } from 'vue-router'
import type { Action } from './auth/actions'
import type { Feature } from './data/features'

/** Sections of the menu, in config/navigation.ts. */
export type NavSectionKey = 'control' | 'fleet' | 'observe' | 'security' | 'network' | 'automation' | 'admin'

type Lazy<T> = () => Promise<T>

/** Entries not supplied by a module are placed at 10, 20, 30…: `order` puts this one among them. */
interface Placed {
  order: number
}

export interface ModuleNavItem extends Placed {
  section: NavSectionKey
  /** Translation key. */
  label: string
  to: string
  icon: Component
  /** Right needed to see the entry: the one of its route. */
  action?: Action
  /** Sources of what the screen shows: left out of the menu while none is in use. */
  feature?: readonly Feature[]
}

/** A tab of the host page. Its component is loaded when the tab is opened, and receives `hostId`. */
export interface ModuleHostTab extends Placed {
  /** Value of `?tab=`: links written by the server and by users rely on it. */
  key: string
  /** Translation key. */
  label: string
  component: Lazy<{ default: Component }>
  /** Right needed on the host: without it, the tab is neither listed nor checked. */
  action?: Action
  /**
   * Whether the host has something to show there. Otherwise the tab is left out,
   * unless the address asks for it. Without this, the tab is always shown.
   */
  hasContent?: (hostId: string) => Promise<boolean>
  /** Row of the host's Capabilities tab, telling whether the module is in use there. */
  capability?: {
    /** Translation key. */
    descriptionKey: string
    /** Translation key: how to put it to use, shown while it is not. */
    hintKey?: string
    /** agent.yaml key that turns it on, when the agent collects for it. */
    configKey?: string
  }
}

/** A card of the Settings page, among those of its tab. Mounted while that tab is open. */
export interface ModuleSettingsSection extends Placed {
  tab: 'integrations'
  /** Right needed to see the card. */
  action?: Action
  component: Lazy<{ default: Component }>
}

/** A card of the account page, among those of its tab. Mounted when the tab is opened. */
export interface ModuleAccountSection extends Placed {
  tab: 'apiKeys'
  component: Lazy<{ default: Component }>
}

export interface SearchItem {
  /** Unique within the module. */
  key: string
  label: string
  sublabel: string
  icon: Component
  to: string
  /** Further texts the item is found by. */
  keywords?: readonly (string | undefined)[]
}

export interface ModuleSearch {
  /** Translation key of the heading above the results. */
  label: string
  /** Called each time the search opens: read through the query cache. */
  items: Lazy<SearchItem[]>
}

/** What a feature adds to the application. Everything but this description is loaded on demand. */
export interface ModuleManifest {
  /** Name of its folder in src/modules. */
  id: string
  routes?: RouteRecordRaw[]
  nav?: ModuleNavItem[]
  hostTabs?: ModuleHostTab[]
  settingsSections?: ModuleSettingsSection[]
  accountSections?: ModuleAccountSection[]
  search?: ModuleSearch
}

export const defineModule = (manifest: ModuleManifest): ModuleManifest => manifest
