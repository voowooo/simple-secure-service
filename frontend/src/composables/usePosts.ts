import { ref } from 'vue'
import {
  apiRequest,
  deletePostImage,
  getApiErrorMessage,
  uploadPostImage,
} from '../lib/api'
import { validateImageFile } from '../lib/image-upload'
import type { Post } from '../types/post'

export const MAX_POST_LENGTH = 2000

export function usePosts() {
  const posts = ref<Post[]>([])
  const isLoading = ref(false)
  const isSubmitting = ref(false)
  const errorMessage = ref('')

  function replacePost(next: Post) {
    posts.value = posts.value.map((post) => (post.id === next.id ? next : post))
  }

  function normalizeContent(content: string): string | null {
    const normalized = content.trim()

    if (!normalized) {
      errorMessage.value = 'Введите текст поста.'
      return null
    }

    if (normalized.length > MAX_POST_LENGTH) {
      errorMessage.value = `Пост не может быть длиннее ${MAX_POST_LENGTH} символов.`
      return null
    }

    return normalized
  }

  async function loadPosts(authorId?: string) {
    isLoading.value = true
    errorMessage.value = ''

    try {
      const query = authorId
        ? `?author_id=${encodeURIComponent(authorId)}`
        : ''
      const data = await apiRequest<{ posts?: Post[] }>(`/api/posts${query}`, {
        auth: false,
      })

      // Author names and avatars come from the API. The frontend never reads
      // public.profiles directly, so profiles cannot be enumerated with the
      // publishable key.
      posts.value = data.posts ?? []
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Не удалось загрузить посты.')
    } finally {
      isLoading.value = false
    }
  }

  async function createPost(content: string, image?: File): Promise<boolean> {
    const normalized = normalizeContent(content)
    if (!normalized) return false

    if (image) {
      const problem = validateImageFile(image)
      if (problem) {
        errorMessage.value = problem
        return false
      }
    }

    isSubmitting.value = true
    errorMessage.value = ''

    try {
      // The server verifies the token, sets the author from the verified
      // identity and rejects any client-supplied author fields.
      const data = await apiRequest<{ post?: Post }>('/api/posts', {
        method: 'POST',
        body: { content: normalized },
      })

      if (!data.post) {
        errorMessage.value = 'Сервер вернул некорректные данные поста.'
        return false
      }

      posts.value = [data.post, ...posts.value]

      // The image is a second step because it needs the post id. A failed
      // upload must not hide the successfully published text.
      if (image) {
        try {
          const uploaded = await uploadPostImage<{ post?: Post }>(data.post.id, image)
          if (uploaded.post) {
            replacePost(uploaded.post)
          } else {
            errorMessage.value = 'Пост опубликован, но фото загрузить не удалось.'
          }
        } catch (error) {
          errorMessage.value = getApiErrorMessage(
            error,
            'Пост опубликован, но фото загрузить не удалось.',
          )
        }
      }

      return true
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Не удалось опубликовать пост.')
      return false
    } finally {
      isSubmitting.value = false
    }
  }

  async function updatePost(id: string, content: string): Promise<boolean> {
    const normalized = normalizeContent(content)
    if (!normalized) return false

    isSubmitting.value = true
    errorMessage.value = ''

    try {
      const data = await apiRequest<{ post?: Post }>(
        `/api/posts/${encodeURIComponent(id)}`,
        {
          method: 'PATCH',
          body: { content: normalized },
        },
      )

      if (!data.post) {
        errorMessage.value = 'Сервер вернул некорректные данные поста.'
        return false
      }

      replacePost(data.post)
      return true
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Не удалось изменить пост.')
      return false
    } finally {
      isSubmitting.value = false
    }
  }

  async function deletePost(id: string): Promise<boolean> {
    isSubmitting.value = true
    errorMessage.value = ''

    try {
      await apiRequest<{ ok?: boolean }>(`/api/posts/${encodeURIComponent(id)}`, {
        method: 'DELETE',
      })

      posts.value = posts.value.filter((post) => post.id !== id)
      return true
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Не удалось удалить пост.')
      return false
    } finally {
      isSubmitting.value = false
    }
  }

  async function replaceImage(id: string, image: File): Promise<boolean> {
    const problem = validateImageFile(image)
    if (problem) {
      errorMessage.value = problem
      return false
    }

    isSubmitting.value = true
    errorMessage.value = ''

    try {
      const data = await uploadPostImage<{ post?: Post }>(id, image)
      if (!data.post) {
        errorMessage.value = 'Сервер вернул некорректные данные поста.'
        return false
      }

      replacePost(data.post)
      return true
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Не удалось загрузить фото.')
      return false
    } finally {
      isSubmitting.value = false
    }
  }

  async function removeImage(id: string): Promise<boolean> {
    isSubmitting.value = true
    errorMessage.value = ''

    try {
      const data = await deletePostImage<{ post?: Post }>(id)
      if (!data.post) {
        errorMessage.value = 'Сервер вернул некорректные данные поста.'
        return false
      }

      replacePost(data.post)
      return true
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Не удалось удалить фото.')
      return false
    } finally {
      isSubmitting.value = false
    }
  }

  return {
    posts,
    isLoading,
    isSubmitting,
    errorMessage,
    loadPosts,
    createPost,
    updatePost,
    deletePost,
    replaceImage,
    removeImage,
  }
}
