import { ref } from 'vue'
import { ApiError, apiRequest } from '../lib/api'
import type { VerificationRequest, VerificationStatus } from '../types/verification'

function toStatus(value: unknown): VerificationStatus | null {
  return value === 'pending' || value === 'approved' || value === 'rejected'
    ? value
    : null
}

export function parseVerificationRequest(value: unknown): VerificationRequest | null {
  if (typeof value !== 'object' || value === null) return null

  const record = value as Record<string, unknown>
  const status = toStatus(record.status)
  if (typeof record.id !== 'string' || !record.id || !status) return null

  return {
    id: record.id,
    user_id: typeof record.user_id === 'string' ? record.user_id : '',
    status,
    created_at: typeof record.created_at === 'string' ? record.created_at : '',
    updated_at: typeof record.updated_at === 'string' ? record.updated_at : '',
    decided_at:
      typeof record.decided_at === 'string' ? record.decided_at : null,
    decided_by:
      typeof record.decided_by === 'string' ? record.decided_by : null,
  }
}

function getVerificationErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    if (error.status === 409) {
      if (error.code === 'already_verified') {
        return 'Аккаунт уже подтверждён.'
      }
      if (error.code === 'request_exists') {
        return 'У вас уже есть заявка на рассмотрении.'
      }
      if (error.code === 'already_decided') {
        return 'Эта заявка уже рассмотрена.'
      }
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

export function useVerification() {
  const request = ref<VerificationRequest | null>(null)
  const isLoading = ref(false)
  const isSubmitting = ref(false)
  const errorMessage = ref('')
  const successMessage = ref('')

  async function loadRequest(): Promise<boolean> {
    isLoading.value = true
    errorMessage.value = ''

    try {
      const data = await apiRequest<{ request?: unknown }>(
        '/api/me/verification',
      )
      request.value = parseVerificationRequest(data.request)
      return true
    } catch (error) {
      errorMessage.value = getVerificationErrorMessage(
        error,
        'Не удалось загрузить статус заявки.',
      )
      return false
    } finally {
      isLoading.value = false
    }
  }

  async function submitRequest(): Promise<boolean> {
    if (isSubmitting.value) return false

    isSubmitting.value = true
    errorMessage.value = ''
    successMessage.value = ''

    try {
      const data = await apiRequest<{ request?: unknown }>(
        '/api/me/verification',
        {
          method: 'POST',
          body: {},
        },
      )

      const next = parseVerificationRequest(data.request)
      if (!next) {
        errorMessage.value = 'Сервер вернул некорректные данные заявки.'
        return false
      }

      request.value = next
      successMessage.value = 'Заявка отправлена. Её рассмотрит администратор.'
      return true
    } catch (error) {
      errorMessage.value = getVerificationErrorMessage(
        error,
        'Не удалось отправить заявку.',
      )
      return false
    } finally {
      isSubmitting.value = false
    }
  }

  async function cancelRequest(): Promise<boolean> {
    if (isSubmitting.value) return false

    isSubmitting.value = true
    errorMessage.value = ''
    successMessage.value = ''

    try {
      await apiRequest<{ ok?: boolean }>('/api/me/verification', {
        method: 'DELETE',
      })
      request.value = null
      successMessage.value = 'Заявка отозвана.'
      return true
    } catch (error) {
      errorMessage.value = getVerificationErrorMessage(
        error,
        'Не удалось отозвать заявку.',
      )
      return false
    } finally {
      isSubmitting.value = false
    }
  }

  return {
    request,
    isLoading,
    isSubmitting,
    errorMessage,
    successMessage,
    loadRequest,
    submitRequest,
    cancelRequest,
  }
}
