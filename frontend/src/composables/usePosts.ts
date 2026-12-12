import { ref } from 'vue'
import { supabase } from '../lib/supabase'
import { apiRequest, getApiErrorMessage } from '../lib/api'
import type { Post } from '../types/post'

export const MAX_POST_LENGTH = 2000

export function usePosts() {
  const posts = ref<Post[]>([])
  const isLoading = ref(false)
  const isSubmitting = ref(false)
  const errorMessage = ref('')

  /**
   * Attach public profile avatars to posts. Optional data: if the profiles
   * query fails, posts still render with the author's initial.
   */
  async function attachAvatars(list: Post[]): Promise<Post[]> {
    if (!supabase || !list.length) return list

    const authorIds = [...new Set(list.map((post) => post.author_id))]

    try {
      const { data, error } = await supabase
        .from('profiles')
        .select('id, avatar')
        .in('id', authorIds)

      if (error || !data) return list

      const avatars = new Map(
        (data as { id: string; avatar: string }[]).map((profile) => [
          profile.id,
          profile.avatar,
        ]),
      )

      return list.map((post) => ({
        ...post,
        author_avatar: avatars.get(post.author_id),
      }))
    } catch {
      return list
    }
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

      posts.value = await attachAvatars(data.posts ?? [])
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Не удалось загрузить посты.')
    } finally {
      isLoading.value = false
    }
  }

  async function createPost(content: string): Promise<boolean> {
    const normalized = normalizeContent(content)
    if (!normalized) return false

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

      posts.value = [{ ...data.post, author_avatar: undefined }, ...posts.value]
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

      const updated = data.post
      if (!updated) {
        errorMessage.value = 'Сервер вернул некорректные данные поста.'
        return false
      }

      posts.value = posts.value.map((post) =>
        post.id === id ? { ...updated, author_avatar: post.author_avatar } : post,
      )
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

  return {
    posts,
    isLoading,
    isSubmitting,
    errorMessage,
    loadPosts,
    createPost,
    updatePost,
    deletePost,
  }
}
