import { ref } from 'vue'
import { ApiError, apiRequest } from '../lib/api'
import { DEFAULT_AVATAR } from '../lib/avatar'
import type { Profile } from '../types/profile'

export const MAX_BIO_LENGTH = 100
export const MAX_DISPLAY_NAME_LENGTH = 40

export interface ProfileDetailsInput {
  displayName: string
  bio: string
  spotifyTrackUrl: string
}

function toProfile(value: unknown): Profile | null {
  if (typeof value !== 'object' || value === null) return null

  const record = value as Record<string, unknown>
  if (typeof record.id !== 'string' || !record.id) return null

  return {
    id: record.id,
    display_name:
      typeof record.display_name === 'string' ? record.display_name : '',
    avatar:
      typeof record.avatar === 'string' && record.avatar
        ? record.avatar
        : DEFAULT_AVATAR,
    bio: typeof record.bio === 'string' ? record.bio : '',
    spotify_track_url:
      typeof record.spotify_track_url === 'string' && record.spotify_track_url
        ? record.spotify_track_url
        : null,
    verified: record.verified === true,
    created_at: typeof record.created_at === 'string' ? record.created_at : '',
  }
}

function getProfileErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    if (error.status === 400) {
      if (error.code === 'invalid_bio') {
        return `Описание не может быть длиннее ${MAX_BIO_LENGTH} символов.`
      }
      if (error.code === 'invalid_display_name') {
        return `Имя не может быть длиннее ${MAX_DISPLAY_NAME_LENGTH} символов.`
      }
      if (error.code === 'invalid_spotify_url') {
        return 'Ссылка должна вести на один трек Spotify.'
      }
      return 'Сервер отклонил данные профиля.'
    }

    switch (error.status) {
      case 0:
        return 'Не удалось связаться с сервером. Проверьте подключение.'
      case 401:
        return 'Сессия недействительна. Войдите в аккаунт снова.'
      case 403:
        return 'Недостаточно прав для этого действия.'
      case 502:
      case 503:
        return 'Сервер временно недоступен. Попробуйте позже.'
    }
  }

  return fallback
}

export function useProfile() {
  const profile = ref<Profile | null>(null)
  const isLoading = ref(false)
  const isSaving = ref(false)
  const errorMessage = ref('')
  const successMessage = ref('')

  async function loadProfile(userId: string): Promise<boolean> {
    isLoading.value = true
    errorMessage.value = ''

    try {
      const data = await apiRequest<{ profile?: unknown }>(
        `/api/profiles/${encodeURIComponent(userId)}`,
        { auth: false },
      )

      const next = toProfile(data.profile)
      if (!next) {
        errorMessage.value = 'Не удалось загрузить профиль.'
        return false
      }

      profile.value = next
      return true
    } catch (error) {
      errorMessage.value = getProfileErrorMessage(
        error,
        'Не удалось загрузить профиль.',
      )
      return false
    } finally {
      isLoading.value = false
    }
  }

  async function saveProfile(input: ProfileDetailsInput): Promise<boolean> {
    isSaving.value = true
    errorMessage.value = ''
    successMessage.value = ''

    try {
      const data = await apiRequest<{ profile?: unknown }>('/api/me/profile', {
        method: 'PUT',
        body: {
          display_name: input.displayName,
          bio: input.bio,
          spotify_track_url: input.spotifyTrackUrl,
        },
      })

      const next = toProfile(data.profile)
      if (!next) {
        errorMessage.value = 'Сервер вернул некорректные данные профиля.'
        return false
      }

      profile.value = next
      successMessage.value = 'Профиль обновлён.'
      return true
    } catch (error) {
      errorMessage.value = getProfileErrorMessage(
        error,
        'Не удалось сохранить профиль.',
      )
      return false
    } finally {
      isSaving.value = false
    }
  }

  return {
    profile,
    isLoading,
    isSaving,
    errorMessage,
    successMessage,
    loadProfile,
    saveProfile,
  }
}
