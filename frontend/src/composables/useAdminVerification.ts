import { ref } from 'vue'
import { ApiError, apiRequest } from '../lib/api'
import { parseVerificationRequest } from './useVerification'
import type { VerificationRequest } from '../types/verification'

function getAdminErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    switch (error.status) {
      case 0:
        return 'Не удалось связаться с сервером. Проверьте подключение.'
      case 401:
        return 'Сессия недействительна. Войдите в аккаунт снова.'
      case 403:
        return 'Недостаточно прав. Раздел доступен только администраторам.'
      case 404:
        return 'Заявка не найдена.'
      case 409:
        return 'Эта заявка уже рассмотрена.'
      case 502:
      case 503:
        return 'Сервер временно недоступен. Попробуйте позже.'
    }
  }

  return fallback
}

export function useAdminVerification() {
  const requests = ref<VerificationRequest[]>([])
  const isLoading = ref(false)
  const decidingId = ref('')
  const errorMessage = ref('')
  const successMessage = ref('')

  async function loadRequests(): Promise<boolean> {
    isLoading.value = true
    errorMessage.value = ''

    try {
      const data = await apiRequest<{ requests?: unknown }>(
        '/api/admin/verification-requests',
      )

      const list = Array.isArray(data.requests) ? data.requests : []
      requests.value = list
        .map((item) => parseVerificationRequest(item))
        .filter((item): item is VerificationRequest => item !== null)
      return true
    } catch (error) {
      errorMessage.value = getAdminErrorMessage(
        error,
        'Не удалось загрузить заявки.',
      )
      return false
    } finally {
      isLoading.value = false
    }
  }

  async function decide(
    requestId: string,
    approve: boolean,
  ): Promise<boolean> {
    if (decidingId.value) return false

    decidingId.value = requestId
    errorMessage.value = ''
    successMessage.value = ''

    try {
      await apiRequest(
        `/api/admin/verification-requests/${encodeURIComponent(requestId)}/${
          approve ? 'approve' : 'reject'
        }`,
        {
          method: 'POST',
          body: {},
        },
      )

      requests.value = requests.value.filter(
        (request) => request.id !== requestId,
      )
      successMessage.value = approve
        ? 'Заявка одобрена. Пользователь получил галочку.'
        : 'Заявка отклонена.'
      return true
    } catch (error) {
      errorMessage.value = getAdminErrorMessage(
        error,
        'Не удалось обработать заявку.',
      )
      return false
    } finally {
      decidingId.value = ''
    }
  }

  return {
    requests,
    isLoading,
    decidingId,
    errorMessage,
    successMessage,
    loadRequests,
    decide,
  }
}
