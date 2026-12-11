import { ref } from 'vue'
import { supabase } from '../lib/supabase'
import { getPostErrorMessage } from '../lib/post-errors'
import type { Post } from '../types/post'

export const MAX_POST_LENGTH = 2000

export function usePosts() {
  const posts = ref<Post[]>([])
  const isLoading = ref(false)
  const isSubmitting = ref(false)
  const errorMessage = ref('')

  /**
   * Validate the current token with the Auth server before a write.
   *
   * This is a UX/early check only. The authoritative check is RLS in Postgres:
   * every write is re-authorized there against auth.uid().
   */
  async function requireServerUser() {
    if (!supabase) {
      throw new Error('Supabase не настроен. Проверьте frontend/.env.')
    }

    const { data, error } = await supabase.auth.getUser()

    if (error || !data.user) {
      throw new Error('Сессия недействительна. Войдите в аккаунт снова.')
    }

    return data.user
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
    if (!supabase) {
      errorMessage.value = 'Supabase не настроен. Проверьте frontend/.env.'
      return
    }

    isLoading.value = true
    errorMessage.value = ''

    try {
      let query = supabase
        .from('posts')
        .select('*')
        .order('created_at', { ascending: false })
        .limit(50)

      if (authorId) {
        query = query.eq('author_id', authorId)
      }

      const { data, error } = await query

      if (error) {
        errorMessage.value = getPostErrorMessage(error, 'Не удалось загрузить посты.')
        return
      }

      posts.value = (data ?? []) as Post[]
    } catch {
      errorMessage.value = 'Не удалось связаться с сервером. Проверьте подключение.'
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
      const user = await requireServerUser()

      // author_id and author_name are set by the database trigger from the
      // verified JWT. The client deliberately does not send them.
      const { data, error } = await supabase!
        .from('posts')
        .insert({ content: normalized })
        .select('*')
        .single()

      if (error) {
        errorMessage.value = getPostErrorMessage(error, 'Не удалось опубликовать пост.')
        return false
      }

      if (!data || (data as Post).author_id !== user.id) {
        errorMessage.value = 'Сервер вернул некорректные данные поста.'
        return false
      }

      posts.value = [data as Post, ...posts.value]
      return true
    } catch (error) {
      errorMessage.value =
        error instanceof Error
          ? error.message
          : 'Не удалось опубликовать пост. Попробуйте ещё раз.'
      return false
    } finally {
      isSubmitting.value = false
    }
  }

  async function updatePost(id: string, content: string): Promise<boolean> {
    const normalized = normalizeContent(content)
    if (!normalized) return false

    errorMessage.value = ''

    try {
      const user = await requireServerUser()

      // The author filter is defense in depth; RLS rejects foreign rows too.
      const { data, error } = await supabase!
        .from('posts')
        .update({ content: normalized })
        .eq('id', id)
        .eq('author_id', user.id)
        .select('*')
        .single()

      if (error) {
        errorMessage.value = getPostErrorMessage(error, 'Не удалось изменить пост.')
        return false
      }

      posts.value = posts.value.map((post) => (post.id === id ? (data as Post) : post))
      return true
    } catch (error) {
      errorMessage.value =
        error instanceof Error ? error.message : 'Не удалось изменить пост. Попробуйте ещё раз.'
      return false
    }
  }

  async function deletePost(id: string): Promise<boolean> {
    errorMessage.value = ''

    try {
      const user = await requireServerUser()

      const { data, error } = await supabase!
        .from('posts')
        .delete()
        .eq('id', id)
        .eq('author_id', user.id)
        .select('id')
        .single()

      if (error) {
        errorMessage.value = getPostErrorMessage(error, 'Не удалось удалить пост.')
        return false
      }

      if (!data) {
        errorMessage.value = 'Пост не найден или у вас нет прав на его удаление.'
        return false
      }

      posts.value = posts.value.filter((post) => post.id !== id)
      return true
    } catch (error) {
      errorMessage.value =
        error instanceof Error ? error.message : 'Не удалось удалить пост. Попробуйте ещё раз.'
      return false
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
