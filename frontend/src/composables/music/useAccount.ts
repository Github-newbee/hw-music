import { computed, onMounted, onUnmounted, ref, type Ref, watch } from 'vue'
import { desktop, SessionExpiredError, type Status } from '../../api/desktop'
import { requestMessage } from './requestMessage'

export function useAccount(
  error: Ref<string>,
  onStatusChanged: (previous: Status, next: Status, logout: boolean) => void,
) {
  const status = ref<Status>({
    configured: false,
    loggedIn: false,
    sessionVersion: 0,
    reauthorize: false,
    pending: false,
    restore: '',
    message: '',
  })
  const accountBusy = ref(false)
  const accountNotice = ref('')
  const canReauthorize = computed(() => status.value.reauthorize && !status.value.pending)
  // Polling returns a new status object even when the dismissed message is unchanged.
  watch(
    [() => status.value.message, () => status.value.sessionVersion, canReauthorize],
    ([message, , reauthorize]) => {
      accountNotice.value =
        message || (reauthorize ? '华为音乐连续拒绝请求。用原帐号重新扫码可保留播放队列。' : '')
    },
  )
  let disposed = false
  let accountChange = 0
  let poll: number | undefined

  function applyStatus(next: Status, logout = false) {
    const previous = status.value
    status.value = next
    onStatusChanged(previous, next, logout)
  }

  function handleSessionError(cause: unknown) {
    if (!(cause instanceof SessionExpiredError)) return false
    const next = cause.status
    if (
      !disposed &&
      status.value.loggedIn &&
      !next.loggedIn &&
      next.sessionVersion === status.value.sessionVersion
    ) {
      applyStatus(next)
    }
    return true
  }

  async function refresh() {
    const version = accountChange
    const previous = status.value
    try {
      const next = await desktop.status()
      if (disposed || accountChange !== version || previous !== status.value) return
      applyStatus(next)
    } catch (e) {
      if (disposed || accountChange !== version || previous !== status.value) return
      error.value = requestMessage(e)
    }
    clearTimeout(poll)
    if (!disposed && status.value.pending) poll = window.setTimeout(refresh, 950)
  }

  async function account(logout = status.value.loggedIn, reauthorize = false) {
    if (accountBusy.value || status.value.pending) return
    accountBusy.value = true
    ++accountChange
    clearTimeout(poll)
    error.value = ''
    try {
      const next = logout ? await desktop.logout() : await desktop.login(reauthorize)
      if (!disposed) applyStatus(next, logout)
    } catch (e) {
      if (!disposed) error.value = requestMessage(e)
    } finally {
      if (!disposed) await refresh()
      accountBusy.value = false
    }
  }

  function syncSession(version: number) {
    if (!disposed && status.value.loggedIn && version === status.value.sessionVersion)
      void refresh()
  }
  const offSessionExpired = desktop.onSessionExpired(syncSession)
  const offReauthorize = desktop.onReauthorize(syncSession)
  onMounted(refresh)
  onUnmounted(() => {
    disposed = true
    offSessionExpired?.()
    offReauthorize?.()
    clearTimeout(poll)
  })
  return { status, accountBusy, accountNotice, canReauthorize, account, handleSessionError }
}
