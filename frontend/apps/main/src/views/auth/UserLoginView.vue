<template>
  <AuthLayout>
    <Card
      class="bg-card box"
      :class="{ 'animate-shake': shakeCard }"
      id="login-container"
      ref="cardRef"
    >
      <CardContent class="p-6 space-y-5">
        <img
          v-if="logoUrl && !logoFailed"
          :src="logoUrl"
          alt=""
          class="h-6 w-auto max-w-[110px] object-contain"
          @error="logoFailed = true"
        />

        <div class="space-y-3 text-center">
          <span v-if="siteName" class="block text-[20px] font-semibold tracking-tight text-ink">
            {{ siteName }}
          </span>
          <p class="text-sm text-muted-foreground">{{ t('auth.signIn') }}</p>
        </div>

        <Tabs
          v-if="!twoFactor"
          :model-value="audience"
          @update:model-value="switchAudience"
          class="w-full"
        >
          <TabsList :class="portalEnabled ? 'grid w-full grid-cols-2' : 'grid w-full grid-cols-1'">
            <TabsTrigger value="agent">{{ t('auth.agentTab') }}</TabsTrigger>
            <TabsTrigger v-if="portalEnabled" value="portal">{{ t('auth.customerTab') }}</TabsTrigger>
          </TabsList>
        </Tabs>

        <form v-if="twoFactor" @submit.prevent="verifyTwoFactorAction" class="space-y-3">
          <div class="space-y-2">
            <Label for="two-factor-code" class="text-muted-foreground">
              {{ t('account.twoFactorCode') }}
            </Label>
            <Input
              id="two-factor-code"
              ref="twoFactorInputRef"
              type="text"
              autofocus
              inputmode="numeric"
              autocomplete="one-time-code"
              maxlength="11"
              autocapitalize="none"
              spellcheck="false"
              v-model.trim="twoFactorCode"
            />
            <p class="text-xs text-muted-foreground">{{ t('account.twoFactorCodeHint') }}</p>
          </div>

          <Button class="w-full" :disabled="isLoading" type="submit">
            <span v-if="isLoading" class="flex items-center justify-center">
              <div
                class="w-5 h-5 border-2 border-primary-foreground/30 border-t-primary-foreground rounded-full animate-spin mr-3"
              ></div>
              {{ t('auth.loggingIn') }}
            </span>
            <span v-else>{{ t('auth.signInButton') }}</span>
          </Button>

          <button
            type="button"
            class="text-sm text-muted-foreground hover:text-foreground transition-colors"
            :disabled="isLoading"
            @click="cancelTwoFactorAction"
          >
            {{ t('globals.messages.back') }}
          </button>
        </form>

        <form
          v-else-if="localLoginEnabled && loginMode === 'password'"
          @submit.prevent="loginAction"
          class="space-y-3"
        >
          <div class="space-y-2">
            <Label for="email" class="text-muted-foreground">{{ t('globals.terms.username') }}</Label>
            <Input
              id="email"
              ref="emailInputRef"
              type="text"
              autofocus
              autocomplete="username"
              autocapitalize="none"
              spellcheck="false"
              :placeholder="t('auth.loginEmailPlaceholder')"
              :aria-invalid="emailHasError || undefined"
              v-model.trim="loginForm.email"
              :class="{ 'border-destructive': emailHasError }"
            />
          </div>

          <div class="space-y-2">
            <Label for="password" class="text-muted-foreground">
              {{ t('globals.terms.password') }}
            </Label>
            <div class="relative">
              <Input
                id="password"
                :type="showPassword ? 'text' : 'password'"
                autocomplete="current-password"
                :placeholder="t('globals.terms.password')"
                :aria-invalid="passwordHasError || undefined"
                v-model="loginForm.password"
                :class="{ 'border-destructive': passwordHasError }"
                class="pr-10"
              />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                :aria-label="showPassword ? t('auth.hidePassword') : t('auth.showPassword')"
                class="absolute right-0 top-0 text-muted-foreground"
                @click="showPassword = !showPassword"
              >
                <Eye v-if="!showPassword" class="w-5 h-5" aria-hidden="true" />
                <EyeOff v-else class="w-5 h-5" aria-hidden="true" />
              </Button>
            </div>
          </div>

          <div class="flex items-center justify-between">
            <router-link
              to="/reset-password"
              class="text-sm text-muted-foreground hover:text-foreground transition-colors"
            >
              {{ t('auth.forgotPassword') }}
            </router-link>
            <button
              v-if="portalEnabled && audience === 'portal'"
              type="button"
              class="text-sm text-muted-foreground hover:text-foreground transition-colors"
              @click="switchMode('code')"
            >
              {{ label('globals.terms.emailCode', 'Email code') }}
            </button>
          </div>

          <Button class="w-full" :disabled="isLoading" type="submit">
            <span v-if="isLoading" class="flex items-center justify-center">
              <div
                class="w-5 h-5 border-2 border-primary-foreground/30 border-t-primary-foreground rounded-full animate-spin mr-3"
              ></div>
              {{ t('auth.loggingIn') }}
            </span>
            <span v-else>{{ t('auth.signInButton') }}</span>
          </Button>
        </form>

        <form
          v-else-if="portalEnabled && audience === 'portal' && loginMode === 'code'"
          @submit.prevent="codeStep === 'email' ? sendCodeAction() : verifyCodeAction()"
          class="space-y-3"
        >
          <div class="space-y-2">
            <Label for="portal-email" class="text-muted-foreground">
              {{ t('globals.terms.email') }}
            </Label>
            <Input
              id="portal-email"
              ref="portalEmailInputRef"
              type="text"
              autofocus
              autocomplete="email"
              autocapitalize="none"
              spellcheck="false"
              v-model.trim="otpForm.email"
              :disabled="codeStep === 'code'"
            />
            <p
              v-if="codeStep === 'email'"
              class="w-full rounded-md border border-border bg-muted/50 p-3 text-sm text-muted-foreground"
            >
              {{ t('portal.emailCodeTwoFactorHint') }}
            </p>
          </div>

          <div v-if="codeStep === 'code'" class="space-y-2">
            <Label for="portal-code" class="text-muted-foreground">
              {{ label('globals.terms.emailCode', 'Email code') }}
            </Label>
            <Input
              id="portal-code"
              ref="portalCodeInputRef"
              type="text"
              inputmode="numeric"
              autocomplete="one-time-code"
              maxlength="6"
              v-model.trim="otpForm.code"
            />
          </div>

          <p v-if="infoMessage" class="text-sm text-muted-foreground">{{ infoMessage }}</p>

          <Button class="w-full" :disabled="isLoading" type="submit">
            <span v-if="isLoading" class="flex items-center justify-center">
              <div
                class="w-5 h-5 border-2 border-primary-foreground/30 border-t-primary-foreground rounded-full animate-spin mr-3"
              ></div>
              {{ t('auth.loggingIn') }}
            </span>
            <span v-else>{{ t('auth.signInButton') }}</span>
          </Button>

          <div class="flex items-center justify-between">
            <button
              v-if="localLoginEnabled"
              type="button"
              class="text-sm text-muted-foreground hover:text-foreground transition-colors"
              @click="switchMode('password')"
            >
              {{ label('globals.terms.password', 'Password') }}
            </button>
            <button
              v-if="codeStep === 'code'"
              type="button"
              class="text-sm text-muted-foreground hover:text-foreground transition-colors"
              :disabled="isLoading"
              @click="sendCodeAction"
            >
              {{ label('globals.messages.resend', 'Resend code') }}
            </button>
          </div>
        </form>

        <p
          v-if="noticeMessage"
          role="status"
          class="w-full rounded-md border border-border bg-muted/50 p-3 text-sm text-muted-foreground"
        >
          {{ noticeMessage }}
        </p>

        <Error
          v-if="errorMessage"
          :errorMessage="errorMessage"
          :border="true"
          class="w-full bg-destructive/10 text-destructive border-destructive/20 p-3 rounded-md text-sm"
        />

        <div v-if="visibleOIDCProviders.length && !twoFactor" class="space-y-3">
          <div v-if="localLoginEnabled" class="relative">
            <div class="absolute inset-0 flex items-center">
              <span class="w-full border-t border-border"></span>
            </div>
            <div class="relative flex justify-center text-xs uppercase">
              <span class="px-2 text-muted-foreground bg-card">{{ t('auth.orContinueWith') }}</span>
            </div>
          </div>

          <Button
            v-for="oidcProvider in visibleOIDCProviders"
            :key="oidcProvider.id"
            variant="outline"
            type="button"
            @click="redirectToOIDC(oidcProvider)"
            class="w-full"
          >
            <img
              :src="oidcProvider.logo_url"
              :alt="oidcProvider.name"
              width="20"
              v-if="oidcProvider.logo_url"
            />
            {{ audience === 'portal' ? t('auth.ssoButtonCustomer', { name: oidcProvider.name }) : t('auth.ssoButtonAgent', { name: oidcProvider.name }) }}
          </Button>
        </div>
      </CardContent>
    </Card>
  </AuthLayout>
</template>

<script>
export const oidcErrorKeys = {
  oidc_invalid_client: 'auth.oidcInvalidClient',
  oidc_access_denied: 'auth.oidcAccessDenied',
  oidc_session_expired: 'auth.oidcSessionExpired',
  oidc_no_account: 'auth.oidcNoAccount',
  oidc_account_disabled: 'user.accountDisabled',
  oidc_email_not_verified: 'auth.oidcEmailNotVerified',
  oidc_pending_approval: 'auth.oidcPendingApproval',
  oidc_request_rejected: 'auth.oidcRequestRejected',
  oidc_role_mismatch: 'auth.oidcRoleMismatch',
  oidc_login_failed: 'auth.oidcLoginFailed',
  agent_email: 'portal.agentEmail',
  disabled: 'portal.accountDisabled'
}

export const portalOIDCErrorKeys = {
  oidc: 'portal.oidcFailed',
  oidc_email_unverified: 'portal.oidcEmailUnverified',
  oidc_pending_approval: 'portal.oidcPendingApproval',
  oidc_request_rejected: 'portal.oidcRequestRejected'
}

export const oidcErrorKey = (error, audience = 'agent') => {
  const keys = audience === 'portal' ? { ...oidcErrorKeys, ...portalOIDCErrorKeys } : oidcErrorKeys
  return Object.hasOwn(keys, error) ? keys[error] : 'auth.oidcLoginFailed'
}

const isPortalNext = (next) =>
  next === '/portal' || next.startsWith('/portal/') || next.startsWith('/portal?')

export const loginRouteForAudience = (audience, query = {}) => {
  const next = typeof query.next === 'string' ? query.next : ''
  const nextIsPortal = isPortalNext(next)
  if (audience === 'portal') {
    return { path: '/portal/login', query: nextIsPortal ? { next } : {} }
  }
  return { path: '/', query: next && !nextIsPortal ? { next } : {} }
}

export const oidcLoginURL = (audience, providerId, query = {}) => {
  const next = typeof query.next === 'string' ? query.next : ''
  if (audience === 'portal') {
    const returnTo = isPortalNext(next) ? next : '/portal'
    return `/portal/oidc/${providerId}/login?return=${encodeURIComponent(returnTo)}`
  }
  return next
    ? `/api/v1/oidc/${providerId}/login?next=${encodeURIComponent(next)}`
    : `/api/v1/oidc/${providerId}/login`
}
</script>

<script setup>
import { ref, onMounted, computed, watch, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { handleHTTPError } from '@shared-ui/utils/http.js'
import api from '@main/api'
import { validateEmail } from '@shared-ui/utils/string'
import { applyTemporaryClass } from '@/utils/temporary-class'
import { Button } from '@shared-ui/components/ui/button'
import { Error } from '@shared-ui/components/ui/error'
import { Card, CardContent } from '@shared-ui/components/ui/card'
import { Input } from '@shared-ui/components/ui/input'
import { Label } from '@shared-ui/components/ui/label'
import { Tabs, TabsList, TabsTrigger } from '@shared-ui/components/ui/tabs'
import { useEmitter } from '@main/composables/useEmitter'
import { useUnifiedLogin } from '@main/composables/useUnifiedLogin'
import { useUserStore } from '@main/stores/user'
import { usePortalStore } from '@main/stores/portal'
import { useI18n } from 'vue-i18n'
import { EMITTER_EVENTS } from '@main/constants/emitterEvents.js'
import { useAppSettingsStore } from '@main/stores/appSettings'
import AuthLayout from '@/layouts/auth/AuthLayout.vue'
import { Eye, EyeOff } from 'lucide-vue-next'
import { resolveBrandName } from '@shared-ui/utils/brand'

const props = defineProps({
  audience: { type: String, default: 'agent' }
})

const emitter = useEmitter()
const { t } = useI18n()
const router = useRouter()
const userStore = useUserStore()
const portalStore = usePortalStore()
const shakeCard = ref(false)
const submitted = ref(false)
const showPassword = ref(false)
const noticeMessage = ref('')
const loginForm = ref({
  email: '',
  password: ''
})
const appSettingsStore = useAppSettingsStore()
const onLoginFailure = () => applyTemporaryClass('login-container', 'animate-shake')
const {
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
  switchMode: switchLoginMode,
  sendCodeAction,
  verifyCodeAction,
  verifyTwoFactorAction,
  resumeTwoFactorFromQuery,
  cancelTwoFactor
} = useUnifiedLogin({
  audience: props.audience,
  api,
  router,
  portalStore,
  userStore,
  appSettingsStore,
  t,
  passwordForm: loginForm,
  onFailure: onLoginFailure
})
const twoFactorInputRef = ref(null)
const portalCodeInputRef = ref(null)
const portalEmailInputRef = ref(null)
const emailInputRef = ref(null)
// autofocus only applies on initial page load, so SPA steps that swap the form
// in after an async response have to move focus themselves.
const focusInput = async (inputRef) => {
  await nextTick()
  inputRef.value?.$el?.focus?.()
}
watch(twoFactor, (value) => {
  if (value) focusInput(twoFactorInputRef)
}, { flush: 'post' })
watch(codeStep, (step) => {
  if (step === 'code') focusInput(portalCodeInputRef)
}, { flush: 'post' })
watch(loginMode, (mode) => {
  if (mode === 'code') focusInput(portalEmailInputRef)
}, { flush: 'post' })
watch(errorMessage, (message) => {
  if (message && twoFactor.value) focusInput(twoFactorInputRef)
}, { flush: 'post' })

const switchMode = (mode) => {
  submitted.value = false
  switchLoginMode(mode)
}
const cancelTwoFactorAction = () => {
  cancelTwoFactor()
  const target = loginMode.value === 'code'
    ? (codeStep.value === 'code' ? portalCodeInputRef : portalEmailInputRef)
    : emailInputRef
  focusInput(target)
}
const switchAudience = (audience) => {
  if (audience === props.audience) return
  router.push(loginRouteForAudience(audience, router.currentRoute.value.query))
}
const oidcProviders = ref([])
const brandName = computed(() => resolveBrandName(appSettingsStore.public_config))
// The login title shows the site name so it stays distinct from the logo,
// which usually already carries the brand name.
const siteName = computed(
  () => appSettingsStore.public_config?.['app.site_name'] || brandName.value
)
const logoUrl = computed(() => appSettingsStore.public_config?.['app.logo_url'] || '')
// Hide the logo instead of showing the browser's broken-image icon.
const logoFailed = ref(false)
watch(logoUrl, () => {
  logoFailed.value = false
})

// Demo build has the credentials prefilled.
const isDemoBuild = import.meta.env.VITE_DEMO_BUILD === 'true'

const demoCredentials = {
  email: 'demo@libredesk.io',
  password: 'demo@libredesk.io'
}

onMounted(async () => {
  // Prefill the login form with demo credentials if it's a demo build
  if (isDemoBuild) {
    loginForm.value.email = demoCredentials.email
    loginForm.value.password = demoCredentials.password
  }
  resumeTwoFactorFromQuery()
  fetchOIDCProviders()
  showOIDCError()
})

const showOIDCError = () => {
  const { error, ...query } = router.currentRoute.value.query
  if (!error) return
  const key = oidcErrorKey(error, props.audience)
  if (error === 'oidc_pending_approval') {
    noticeMessage.value = t(key)
  } else {
    errorMessage.value = t(key)
    applyTemporaryClass('login-container', 'animate-shake')
  }
  router.replace({ query })
}

const fetchOIDCProviders = async () => {
  try {
    const config = appSettingsStore.public_config
    if (config && config['app.sso_providers']) {
      oidcProviders.value = config['app.sso_providers'] || []
    }
  } catch (error) {
    emitter.emit(EMITTER_EVENTS.SHOW_TOAST, {
      variant: 'destructive',
      description: handleHTTPError(error).message
    })
  }
}

const redirectToOIDC = (provider) => {
  window.location.href = oidcLoginURL(
    props.audience,
    provider.id,
    router.currentRoute.value.query
  )
}

const validateForm = () => {
  if (!validateEmail(loginForm.value.email) && loginForm.value.email !== 'System') {
    errorMessage.value = t('validation.invalidEmail')
    applyTemporaryClass('login-container', 'animate-shake')
    return false
  }
  if (!loginForm.value.password) {
    errorMessage.value = t('validation.passwordCannotBeEmpty')
    applyTemporaryClass('login-container', 'animate-shake')
    return false
  }
  return true
}

const loginAction = () => {
  submitted.value = true
  if (!validateForm()) return
  loginWithPassword({
    email: loginForm.value.email,
    password: loginForm.value.password
  })
}

const agentOIDCProviders = computed(() =>
  oidcProviders.value.filter((provider) => !provider.disabled)
)

const portalOIDCProviders = computed(() =>
  oidcProviders.value.filter(
    (provider) => !provider.disabled && provider.enabled_for_portal
  )
)

const visibleOIDCProviders = computed(() =>
  props.audience === 'portal' ? portalOIDCProviders.value : agentOIDCProviders.value
)

const localLoginEnabled = computed(
  () => appSettingsStore.public_config?.['auth.local_login_enabled'] !== false
)

const portalEnabled = computed(
  () => appSettingsStore.public_config?.['app.customer_portal_enabled'] === true
)

// SSO-only deployments still let customers use the email-code form.
watch(
  [localLoginEnabled, portalEnabled, () => props.audience],
  ([local, portal, audience]) => {
    if (!local && portal && audience === 'portal') {
      switchLoginMode('code')
    } else if (audience !== 'portal' && loginMode.value === 'code') {
      switchLoginMode('password')
    }
  },
  { immediate: true }
)

const emailHasError = computed(() => {
  if (!submitted.value) return false
  const email = loginForm.value.email
  return email !== 'System' && !validateEmail(email)
})

const passwordHasError = computed(() => submitted.value && !loginForm.value.password)
</script>
