<!-- Bottom of a long list. From 768 px: numbered pages. On a phone: the next rows
     arrive when the end of the list comes near, or from a button (`manual`).
     A list that only grows (`append`) has that button at every width. -->
<template>
  <div
    v-if="appends ? hasMore || shown > pageSize || note : totalPages > 1 || note"
    ref="root"
    class="card-footer d-flex flex-wrap align-items-center gap-2"
    data-test="list-footer"
  >
    <span
      v-if="appends ? hasMore || shown > pageSize : totalPages > 1"
      class="text-secondary small"
      aria-live="polite"
    >{{ summary }}</span>
    <span
      v-if="note && !hasMore"
      class="text-secondary small"
      data-test="list-note"
    >{{ note }}</span>
    <button
      v-if="appends && hasMore"
      type="button"
      class="btn ms-auto"
      :disabled="loading"
      data-test="list-more"
      @click="emit('more')"
    >
      <span
        v-if="loading"
        class="spinner-border spinner-border-sm me-2"
      />
      {{ t('common.listMore') }}
    </button>
    <PaginationNav
      v-if="!appends"
      class="ms-auto"
      :current-page="currentPage"
      :total-pages="totalPages"
      @select="emit('select', $event)"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import PaginationNav from '../../components/PaginationNav.vue'
import { useMediaQuery } from '../../composables/useMediaQuery'

const props = withDefaults(defineProps<{
  currentPage?: number
  totalPages?: number
  pageSize?: number
  /** Rows on screen. */
  shown: number
  /** Rows of the whole list, when known. */
  total?: number
  hasMore: boolean
  /** The next rows are on their way. */
  loading?: boolean
  /** On a phone, wait for the button: something else comes below the list. */
  manual?: boolean
  /** Where the list stops, when the server caps it. */
  note?: string
  /** No pages at any width: the list grows. Loading on scroll stays a phone thing. */
  append?: boolean
}>(), { currentPage: 1, totalPages: 1, pageSize: 25, total: undefined, note: undefined })
const emit = defineEmits<{ select: [page: number]; more: [] }>()

const { t } = useI18n()
const isPhone = useMediaQuery('(max-width: 767.98px)')
const appends = computed(() => props.append || isPhone.value)

const summary = computed(() => {
  if (props.total === undefined) return t('common.listShownUnknown', { shown: props.shown })
  if (appends.value) return t('common.listShown', { shown: props.shown, total: props.total })
  const from = (props.currentPage - 1) * props.pageSize + 1
  return t('common.listRange', { from, to: Math.min(from + props.pageSize - 1, props.total), total: props.total })
})

const root = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | undefined

// Observed anew after each batch: an end still in view must load the next one.
watch([root, isPhone, () => props.shown, () => props.hasMore, () => props.loading, () => props.manual], () => {
  observer?.disconnect()
  if (!root.value || !isPhone.value || props.manual || !props.hasMore || props.loading) return
  if (typeof IntersectionObserver === 'undefined') return
  observer = new IntersectionObserver((entries) => {
    if (entries.some((entry) => entry.isIntersecting)) emit('more')
  }, { rootMargin: '0px 0px 400px 0px' })
  observer.observe(root.value)
}, { flush: 'post' })

onBeforeUnmount(() => observer?.disconnect())
</script>
