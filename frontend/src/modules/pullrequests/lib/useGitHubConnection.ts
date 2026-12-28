import { computed, onMounted, ref, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { errorText } from './pullrequests'
import type { GitManifestStart } from '../../../types/generated'
import { pullRequestsApi } from '../api'
import { invalidateConnections } from '../queries'

/** Posts the manifest to GitHub: it only takes it from a form of the browser. */
export function submitManifest(start: GitManifestStart): void {
  const form = document.createElement('form')
  form.method = 'post'
  form.action = start.action_url
  const input = document.createElement('input')
  input.type = 'hidden'
  input.name = 'manifest'
  input.value = start.manifest
  form.append(input)
  document.body.append(form)
  form.submit()
  form.remove()
}

/**
 * The way to GitHub and back. GitHub returns the browser to the card, first
 * with the code of the new application, then with its installation.
 */
export function useGitHubConnection(publicURL: Readonly<Ref<string | undefined>>, onInstalled: (accountId: string) => void) {
  const route = useRoute()
  const router = useRouter()
  const busy = ref(false)
  const error = ref('')

  /** The address to open instead, when GitHub could not come back to this one. */
  const otherAddress = computed(() => {
    if (!publicURL.value) return ''
    return new URL(publicURL.value).origin === window.location.origin ? '' : publicURL.value
  })

  async function run(action: () => Promise<void>): Promise<void> {
    busy.value = true
    error.value = ''
    try {
      await action()
    } catch (e: unknown) {
      error.value = errorText(e, 'connect')
    } finally {
      busy.value = false
    }
  }

  const connect = (): Promise<void> => run(async () => {
    submitManifest((await pullRequestsApi.startConnection()).data)
  })

  onMounted(async () => {
    const { code, state, installation_id: installation, setup_action: action, ...rest } = route.query
    if (code === undefined && installation === undefined && action === undefined) return
    // Out of the address first: a reload must not send them again.
    await router.replace({ query: { ...rest, tab: 'integrations' } })
    await run(async () => {
      if (typeof code === 'string' && typeof state === 'string') {
        const { data } = await pullRequestsApi.completeConnection(code, state)
        await invalidateConnections()
        window.location.assign(data.install_url)
      } else if (typeof installation === 'string') {
        const { data } = await pullRequestsApi.completeInstallation(Number(installation))
        await invalidateConnections()
        onInstalled(data.account_id)
      }
    })
    void invalidateConnections()
  })

  return { busy, error, otherAddress, connect }
}
