import { ref } from 'vue'
import { supabase } from '../lib/supabase'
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
    if (!supabase) {
      errorMessage.value = 'Supabase не настроен. Проверьте frontend/.env.'
      return
    }

    isLoading.value = true
    errorMessage.value = ''

    try {
      const { data, error } = await supabase
        .from('profiles')
        .select('avatar')
        .eq('id', userId)
        .maybeSingle()

      if (error) {
        errorMessage.value = 'Не удалось загрузить аватар.'
        return
      }

      avatar.value = data?.avatar ?? DEFAULT_AVATAR
    } catch {
      errorMessage.value = 'Не удалось связаться с сервером. Проверьте подключение.'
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
