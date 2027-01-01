import { h, type Component, type FunctionalComponent } from 'vue'

/** The icon of a row action: drawn from 768 px as given here, in the phone menu as the menu asks. */
export function rowIcon(icon: Component, desktop: { size: number; class?: string }): Component {
  const draw: FunctionalComponent = (_, { attrs }) =>
    h(icon, String(attrs.class).includes('dropdown-item-icon') ? attrs : desktop)
  draw.inheritAttrs = false
  return draw
}
