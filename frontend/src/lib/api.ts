import { supabase } from './supabase'

const rawBaseURL = import.meta.env.VITE_API_URL || 'http://localhost:8080'

export const API_BASE_URL = rawBaseURL.replace(/\/+$/, '')

/** Resolve a server-relative path (for example an image URL) for the browser. */
export function resolveApiUrl(path: string | null | undefined): string {
  if (!path) return ''
  if (/^https?:\/\//i.test(path)) return path
  return `${API_BASE_URL}${path.startsWith('/') ? '' : '/'}${path}`
}

export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string) {
    super(code)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

interface ApiRequestOptions {
  method?: string
  body?: unknown
  /**
   * Attach the Supabase access token. Defaults to true; set false for public
   * endpoints such as the post feed and the avatar catalog.
   */
  auth?: boolean
}

async function getAccessToken(): Promise<string | null> {
  if (!supabase) return null

  const { data, error } = await supabase.auth.getSession()
  if (error) return null

  return data.session?.access_token ?? null
}

function extractErrorCode(data: unknown): string {
  if (typeof data === 'object' && data !== null) {
    const value = (data as Record<string, unknown>).error
    if (typeof value === 'string' && value) return value
  }

  return 'request_failed'
}

export async function apiRequest<T>(
  path: string,
  options: ApiRequestOptions = {},
): Promise<T> {
  const headers = new Headers()

  if (options.body !== undefined) {
    headers.set('Content-Type', 'application/json')
  }

  if (options.auth !== false) {
    const token = await getAccessToken()
    if (!token) {
      throw new ApiError(401, 'unauthorized')
    }
    headers.set('Authorization', `Bearer ${token}`)
  }

  let response: Response
  try {
    response = await fetch(`${API_BASE_URL}${path}`, {
      method: options.method ?? 'GET',
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
    })
  } catch {
    throw new ApiError(0, 'network_error')
  }

  return parseApiResponse<T>(response)
}

async function parseApiResponse<T>(response: Response): Promise<T> {
  const text = await response.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = null
    }
  }

  if (!response.ok) {
    throw new ApiError(response.status, extractErrorCode(data))
  }

  return data as T
}

/**
 * Upload an image as multipart form data. The browser sets the boundary, the
 * server ignores the file name and MIME type, and the token is attached
 * explicitly because this request bypasses apiRequest.
 */
export async function uploadPostImage<T>(postId: string, file: File): Promise<T> {
  const token = await getAccessToken()
  if (!token) {
    throw new ApiError(401, 'unauthorized')
  }

  const form = new FormData()
  form.append('image', file, file.name || 'image')

  let response: Response
  try {
    response = await fetch(
      `${API_BASE_URL}/api/posts/${encodeURIComponent(postId)}/image`,
      {
        method: 'POST',
        headers: { Authorization: `Bearer ${token}` },
        body: form,
      },
    )
  } catch {
    throw new ApiError(0, 'network_error')
  }

  return parseApiResponse<T>(response)
}

export async function deletePostImage<T>(postId: string): Promise<T> {
  return apiRequest<T>(`/api/posts/${encodeURIComponent(postId)}/image`, {
    method: 'DELETE',
  })
}

export function getApiErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    if (error.status === 413) {
      return 'Файл слишком большой. Максимум — 5 МБ.'
    }
    if (error.status === 415) {
      return 'Сервер принимает только JSON-запросы.'
    }
    if (error.status === 429) {
      return 'Слишком много запросов. Подождите немного и попробуйте снова.'
    }
    if (error.status === 403 && error.code === 'email_not_confirmed') {
      return 'Подтвердите email, чтобы публиковать посты и менять профиль.'
    }

    switch (error.status) {
      case 0:
        return 'Не удалось связаться с сервером. Проверьте подключение.'
      case 400:
        return 'Сервер отклонил запрос. Проверьте введённые данные.'
      case 401:
        return 'Сессия недействительна. Войдите в аккаунт снова.'
      case 403:
        return 'Недостаточно прав для этого действия.'
      case 404:
        return 'Запись не найдена или у вас нет прав на это действие.'
      case 502:
      case 503:
        return 'Сервер временно недоступен. Попробуйте позже.'
    }
  }

  return fallback
}
