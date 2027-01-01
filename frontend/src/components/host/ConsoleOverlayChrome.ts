import { computed, defineComponent, nextTick, onMounted, type PropType } from 'vue'
import { useModalChrome } from '../../composables/useModalChrome'

// Mounted only while the command output covers the screen: useModalChrome
// releases the scroll lock of another overlay when it is set up closed.
export default defineComponent({
  name: 'ConsoleOverlayChrome',
  props: { root: { type: Object as PropType<HTMLElement | null>, default: null } },
  emits: ['close'],
  setup(props, { emit }) {
    useModalChrome(computed(() => props.root), () => true, {
      onClose: () => emit('close'),
      autoFocus: 'none',
    })
    // After useModalChrome has recorded which element to give the focus back to.
    onMounted(async () => {
      await nextTick()
      props.root?.querySelector<HTMLElement>('[data-console-close]')?.focus()
    })
    return () => null
  },
})
