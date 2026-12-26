import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '../stores/auth'
import { useConfirmDialog } from './useConfirmDialog'
import apiClient from '../api'
import dayjs from '../utils/dayjs'
import { getApiErrorMessage, isApiAbort } from '../api/client'
import { useAbortSignal } from './useAbortSignal'
import { useAutoRefresh } from './useAutoRefresh'

interface User {
  id: string
  username: string
  role: string
  auth_provider?: string
  oidc_sub?: string
  email?: string
  created_at?: string
  mfa_enabled?: boolean
  can_authorize_mcp?: boolean
}

const USERS_REFRESH_SEC = 60

export function useUsers() {
  const { t } = useI18n()
  const auth = useAuthStore()
  const signal = useAbortSignal()
  const dialog = useConfirmDialog()
  const users = ref<User[]>([])
  const loading = ref(false)
  const saving = ref(false)
  const creatingUser = ref(false)
  // A tick is skipped while a role change/delete is in flight: saveRole and
  // deleteUser refetch themselves once the confirm dialog + request settle.
  const { autoRefresh, lastUpdatedAt } = useAutoRefresh(() => fetchUsers(), { intervalSec: USERS_REFRESH_SEC, skip: () => saving.value })

  const newUserForm = ref({
    username: '',
    password: '',
    role: 'viewer',
  })

  const createMessage = ref('')
  const createSuccess = ref(false)

  const actionMessage = ref('')
  const actionSuccess = ref(false)

  function formatDate(date: string | undefined): string {
    if (!date) return '-'
    return dayjs.utc(date).local().format('YYYY-MM-DD HH:mm')
  }

  const adminCount = computed(() => users.value.filter((u) => u.role === 'admin').length)

  function isLastAdmin(userId: string): boolean {
    const user = users.value.find((u) => u.id === userId)
    return !!user && user.role === 'admin' && adminCount.value === 1
  }

  function getDeleteButtonTitle(user: User): string {
    if (user.username === auth.username) return t('account.cannotDeleteOwnAccountTooltip')
    if (isLastAdmin(user.id)) return t('account.cannotDeleteLastAdminTooltip')
    return t('account.deleteThisUserTooltip')
  }

  async function fetchUsers(): Promise<void> {
    loading.value = true
    try {
      const res = await apiClient.getUsers(signal)
      users.value = res.data || []
      lastUpdatedAt.value = new Date()
    } catch (e) {
      if (isApiAbort(e)) return
      console.error('Erreur lors du chargement des utilisateurs:', getApiErrorMessage(e))
      users.value = []
    } finally {
      loading.value = false
    }
  }

  async function createUser(): Promise<void> {
    if (!newUserForm.value.username || !newUserForm.value.password) {
      createMessage.value = t('account.createFieldsRequiredError')
      createSuccess.value = false
      return
    }

    if (users.value.find((u) => u.username === newUserForm.value.username)) {
      createMessage.value = t('account.usernameAlreadyExistsError')
      createSuccess.value = false
      return
    }

    creatingUser.value = true
    createMessage.value = ''
    try {
      await apiClient.createUser(
        newUserForm.value.username,
        newUserForm.value.password,
        newUserForm.value.role
      )
      createSuccess.value = true
      createMessage.value = t('account.userCreatedSuccessMessage')
      newUserForm.value = { username: '', password: '', role: 'viewer' }
      await fetchUsers()
    } catch (e: unknown) {
      createSuccess.value = false
      createMessage.value = getApiErrorMessage(e, t('account.createUserError'))
    } finally {
      creatingUser.value = false
    }
  }

  async function saveRole(user: User): Promise<void> {
    const confirmed = await dialog.confirm({
      title: t('account.editRoleConfirmTitle'),
      message: t('account.assignRoleConfirmMessage', { role: user.role, username: user.username }),
      variant: 'warning',
    })
    if (!confirmed) {
      await fetchUsers()
      return
    }
    saving.value = true
    try {
      await apiClient.updateUserRole(user.id, user.role)
      actionSuccess.value = true
      actionMessage.value = t('account.roleUpdatedMessage', { username: user.username })
    } catch (e) {
      actionSuccess.value = false
      actionMessage.value = getApiErrorMessage(e, t('account.roleUpdateFailedError', { username: user.username }))
      await fetchUsers()
    } finally {
      saving.value = false
    }
  }

  async function toggleClaudeAccess(user: User): Promise<void> {
    const allowed = !user.can_authorize_mcp
    if (!allowed && !await dialog.confirm({
      title: t('account.claudeRemoveTitle'),
      message: t('account.claudeRemoveMessage', { username: user.username }),
      variant: 'warning',
    })) return
    saving.value = true
    try {
      await apiClient.setUserClaudeAccess(user.id, allowed)
      actionSuccess.value = true
      actionMessage.value = t(allowed ? 'account.claudeAllowedMessage' : 'account.claudeRemovedMessage', { username: user.username })
    } catch (e) {
      actionSuccess.value = false
      actionMessage.value = getApiErrorMessage(e, t('account.claudeSaveError', { username: user.username }))
    } finally {
      saving.value = false
      await fetchUsers()
    }
  }

  async function deleteUser(user: User): Promise<void> {
    const confirmed = await dialog.confirm({
      title: t('account.deleteUserConfirmTitle'),
      message: t('account.irreversibleActionMessage'),
      variant: 'danger',
      requiredText: user.username,
    })
    if (!confirmed) return

    saving.value = true
    try {
      await apiClient.deleteUser(user.id)
      actionSuccess.value = true
      actionMessage.value = t('account.userDeletedMessage', { username: user.username })
      await fetchUsers()
    } catch (e) {
      actionSuccess.value = false
      actionMessage.value = getApiErrorMessage(e, t('account.deleteUserFailedError', { username: user.username }))
    } finally {
      saving.value = false
    }
  }

  onMounted(() => { void fetchUsers() })

  return {
    auth,
    users,
    loading,
    saving,
    creatingUser,
    newUserForm,
    createMessage,
    createSuccess,
    actionMessage,
    actionSuccess,
    autoRefresh,
    lastUpdatedAt,
    USERS_REFRESH_SEC,
    formatDate,
    isLastAdmin,
    getDeleteButtonTitle,
    fetchUsers,
    createUser,
    saveRole,
    toggleClaudeAccess,
    deleteUser,
  }
}
