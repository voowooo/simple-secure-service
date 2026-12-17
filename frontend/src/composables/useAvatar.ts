import { ref } from 'vue'
import { ApiError, apiRequest } from '../lib/api'
import { AVATAR_OPTIONS, DEFAULT_AVATAR } from '../lib/avatar'

export function useAvatar() {
  const avatar = ref(DEFAULT_AVATAR)
  const avatars = ref<string[]>([...AVATAR_OPTIONS])
  const isLoading = ref(false)
  const isSaving = ref(false)
  const errorMessage = ref('')
  const successMessage = ref('')

  async function loadAvatars() {
    try {
      const data = await apiRequest<{ avatars?: unknown }>('/api/avatars', {
        auth: false,
      })

      if (Array.isArray(data.avatars) && data.avatars.length > 0) {
        const allowed = data.avatars.filter(
          (value): value is string => typeof value === 'string',
        )
        if (allowed.length > 0) {
          avatars.value = allowed
        }
      }
    } catch {
      // Keep the local fallback so the picker still renders when the API is
      // temporarily unavailable. The server remains the authority on save.
    }
  }

  async function loadAvatar(userId: string) {
    isLoading.value = true
    errorMessage.value = ''

    try {
      // The Go API resolves the avatar through a security-definer RPC. The
      // browser never reads public.profiles directly, so the publishable key
      // cannot be used to enumerate users.
      const data = await apiRequest<{ profile?: { avatar?: unknown } }>(
        `/api/profiles/${encodeURIComponent(userId)}`,
        { auth: false },
      )

      if (typeof data.profile?.avatar === 'string' && data.profile.avatar) {
        avatar.value = data.profile.avatar
      } else {
        avatar.value = DEFAULT_AVATAR
      }
    } catch {
      // A missing profile or a transient API failure must not break the
      // header; the user keeps the default avatar.
      avatar.value = DEFAULT_AVATAR
    } finally {
      isLoading.value = false
    }
  }

  async function saveAvatar(nextAvatar: string): Promise<boolean> {
    isSaving.value = true
    errorMessage.value = ''
    successMessage.value = ''

    // Early UI check only. The Go server checks the value against its own
    // whitelist and rejects anything else, so bypassing this is harmless.
    if (!avatars.value.includes(nextAvatar)) {
      errorMessage.value = 'Не удалось сохранить аватар.'
      isSaving.value = false
      return false
    }

    try {
      const data = await apiRequest<{ avatar?: string }>('/api/me/avatar', {
        method: 'PUT',
        body: { avatar: nextAvatar },
      })

      if (!data.avatar) {
        errorMessage.value = 'Не удалось сохранить аватар.'
        return false
      }

      avatar.value = data.avatar
      successMessage.value = 'Аватар обновлён.'
      return true
    } catch (error) {
      // The server deliberately does not explain why a value was rejected.
      // Keep the same generic message on the client.
      errorMessage.value =
        error instanceof ApiError && error.status === 401
          ? 'Сессия недействительна. Войдите в аккаунт снова.'
          : 'Не удалось сохранить аватар.'
      return false
    } finally {
      isSaving.value = false
    }
  }

  return {
    avatar,
    avatars,
    isLoading,
    isSaving,
    errorMessage,
    successMessage,
    loadAvatar,
    loadAvatars,
    saveAvatar,
  }
}
