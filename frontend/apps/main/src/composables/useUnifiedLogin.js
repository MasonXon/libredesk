import { ref } from 'vue'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import { validateEmail } from '@shared-ui/utils/string'
import { useEmitter } from './useEmitter'
import { EMITTER_EVENTS } from '../constants/emitterEvents'

// Shared state for the one login page: every route starts on the username /
// password form, and portal-enabled deployments can switch to an emailed code instead.
export function useUnifiedLogin ({
  api,
  router,
  portalStore,
  userStore,
  appSettingsStore,
  t,
  passwordForm,
  onFailure
}) {
  const loginMode = ref('password')
  const codeStep = ref('email')
  const otpForm = ref({ email: '', code: '' })
  const isLoading = ref(false)
  const errorMessage = ref('')
  const infoMessage = ref('')
  // Set while the second factor is pending; holds the challenge token and the
  // login flow that produced it.
  const twoFactor = ref(null)
  const twoFactorCode = ref('')
  const emitter = useEmitter()

  // Plural messages make te() return false, so resolve with a count and fall back
  // only when the key is genuinely missing.
  const label = (key, fallback) => {
    const translated = t(key, 1)
    return translated && translated !== key ? translated : fallback
  }
  const routeReturn = () => router.currentRoute.value.query.next || ''
  // Only portal deep links may be restored after a customer signs in.
  const portalReturn = () => {
    const next = routeReturn()
    if (typeof next !== 'string') return ''
    return next === '/portal' || next.startsWith('/portal/') || next.startsWith('/portal?')
      ? next
      : ''
  }

  const loginFailure = (error) => {
    errorMessage.value = handleHTTPError(error).message
    onFailure?.()
  }

  const finishLogin = async (payload) => {
    const user = payload?.user || payload
    await portalStore.fetchSession(true).catch(() => {})
    if (user?.type === 'contact') {
      portalStore.resetTickets()
      const targetPath = payload?.redirect_to || portalReturn() || '/portal'
      try {
        await router.push(targetPath)
      } catch {
        window.location.assign(targetPath)
      }
      return
    }
    if (user) {
      userStore.setCurrentUser(user)
    }
    // Also fetch general setting as user's logged in.
    appSettingsStore.fetchSettings('general')

    const nextParam = router.currentRoute.value.query.next
    const targetPath = nextParam || '/inboxes/assigned'
    try {
      if (nextParam) {
        await router.push(nextParam)
      } else {
        await router.push({ name: 'inboxes' })
      }
    } catch {
      window.location.assign(targetPath)
    }
  }

  const startTwoFactor = (payload, mode) => {
    twoFactor.value = {
      challenge: payload.challenge,
      mode,
      userType: payload.user_type || payload.user?.type || 'contact'
    }
    twoFactorCode.value = ''
  }

  const resumeTwoFactorFromQuery = () => {
    const challenge = router.currentRoute.value.query.two_factor_challenge
    if (typeof challenge !== 'string' || challenge === '') return
    const isPortalLogin = router.currentRoute.value.path.startsWith('/portal')
    startTwoFactor(
      { challenge, user_type: isPortalLogin ? 'contact' : 'agent' },
      isPortalLogin ? 'code' : 'password'
    )
    const query = { ...router.currentRoute.value.query }
    delete query.two_factor_challenge
    router.replace({ query })
  }

  const startEnrollmentSetup = async (payload) => {
    const next = payload?.redirect_to || routeReturn()
    await portalStore.fetchSession(true).catch(() => {})
    const isContact = portalStore.isContact || portalStore.user?.type === 'contact' || payload?.user?.type === 'contact'
    const path = isContact ? '/portal/account/profile' : '/account/profile'
    const query = new URLSearchParams({ setup2fa: '1' })
    if (next) query.set('next', next)
    await router.push(`${path}?${query.toString()}`)
  }

  const showGraceNotice = (payload) => {
    if (!payload?.two_factor_grace) return
    portalStore.setTwoFactorDeadline(payload.deadline)
    const hours = Math.max(1, Math.ceil((Number(payload.deadline) - Date.now() / 1000) / 3600))
    const notice = t('account.twoFactorGraceNotice', { hours })
    infoMessage.value = notice
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, { description: notice })
  }

  const cancelTwoFactor = () => {
    twoFactor.value = null
    twoFactorCode.value = ''
    errorMessage.value = ''
  }

  const verifyTwoFactorAction = async () => {
    if (isLoading.value || !twoFactor.value) return
    if (!twoFactorCode.value) {
      errorMessage.value = t('account.twoFactorCodeRequired')
      onFailure?.()
      return
    }
    errorMessage.value = ''
    isLoading.value = true
    try {
      const data = { challenge: twoFactor.value.challenge, code: twoFactorCode.value }
      const useAgent2FA = twoFactor.value.mode !== 'code' || twoFactor.value.userType === 'agent'
      const response =
        useAgent2FA
          ? await api.verifyLogin2FA(data)
          : await api.verifyPortalLogin2FA(data)
      // Keep the code form up while the session is loaded and the route changes.
      // Clearing it first flashed the password form back on screen and invited a second submit.
      await finishLogin(response?.data?.data)
    } catch (error) {
      loginFailure(error)
    } finally {
      isLoading.value = false
    }
  }

  const loginWithPassword = async ({ email, password }) => {
    errorMessage.value = ''
    infoMessage.value = ''
    isLoading.value = true
    try {
      const response = await api.login({ email, password })
      const data = response?.data?.data
      if (data?.two_factor_required) {
        startTwoFactor(data, 'password')
        return
      }
      if (data?.two_factor_setup_required) {
        await startEnrollmentSetup(data)
        return
      }
      showGraceNotice(data)
      await finishLogin(data)
    } catch (error) {
      const isPortalLogin = router.currentRoute.value.path?.startsWith('/portal')
      if (isPortalLogin && error.response?.data?.error_type === 'InputException') {
        errorMessage.value = t('user.invalidEmailPassword')
        onFailure?.()
      } else {
        loginFailure(error)
      }
    } finally {
      isLoading.value = false
    }
  }

  const switchMode = (mode) => {
    loginMode.value = mode
    cancelTwoFactor()
    errorMessage.value = ''
    infoMessage.value = ''
    if (mode === 'code') {
      otpForm.value.email = passwordForm.value.email
      otpForm.value.code = ''
      codeStep.value = 'email'
    } else {
      passwordForm.value.email = otpForm.value.email || passwordForm.value.email
    }
  }

  const validateCodeEmail = () => {
    if (!validateEmail(otpForm.value.email)) {
      errorMessage.value = t('validation.invalidEmail')
      onFailure?.()
      return false
    }
    return true
  }

  const sendCodeAction = async () => {
    if (isLoading.value || !validateCodeEmail()) return
    errorMessage.value = ''
    infoMessage.value = ''
    isLoading.value = true
    try {
      await api.sendPortalCode({ email: otpForm.value.email, return: routeReturn() })
      codeStep.value = 'code'
      infoMessage.value = t('portal.codeSentTo', { email: otpForm.value.email })
    } catch (error) {
      loginFailure(error)
    } finally {
      isLoading.value = false
    }
  }

  const verifyCodeAction = async () => {
    if (isLoading.value || !validateCodeEmail()) return
    if (!otpForm.value.code) {
      errorMessage.value = t('portal.invalidCode')
      return
    }
    errorMessage.value = ''
    infoMessage.value = ''
    isLoading.value = true
    try {
      const response = await api.verifyPortalCode({
        email: otpForm.value.email,
        code: otpForm.value.code,
        return: routeReturn()
      })
      const data = response?.data?.data
      if (data?.two_factor_required) {
        startTwoFactor(data, 'code')
        return
      }
      if (data?.two_factor_setup_required) {
        await startEnrollmentSetup(data)
        return
      }
      showGraceNotice(data)
      await finishLogin(data)
    } catch (error) {
      loginFailure(error)
    } finally {
      isLoading.value = false
    }
  }

  return {
    loginMode,
    codeStep,
    otpForm,
    isLoading,
    errorMessage,
    infoMessage,
    label,
    twoFactor,
    twoFactorCode,
    loginWithPassword,
    switchMode,
    sendCodeAction,
    verifyCodeAction,
    verifyTwoFactorAction,
    resumeTwoFactorFromQuery,
    cancelTwoFactor
  }
}
