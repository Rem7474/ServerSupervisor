import { onScopeDispose, ref, type Ref } from 'vue'

// A soft keyboard takes well over this; the address bar coming and going does not.
const KEYBOARD_MIN_HEIGHT = 150

/** True while the on-screen keyboard covers the bottom of the window. */
export function useKeyboardOpen(): Ref<boolean> {
  const open = ref(false)
  const viewport = window.visualViewport
  if (!viewport) return open
  // The layout viewport keeps its height when the keyboard shows: only the
  // visual one shrinks. The scale factor keeps a pinch zoom out of it.
  const update = () => { open.value = window.innerHeight - viewport.height * (viewport.scale || 1) > KEYBOARD_MIN_HEIGHT }
  viewport.addEventListener('resize', update)
  onScopeDispose(() => viewport.removeEventListener('resize', update))
  update()
  return open
}
