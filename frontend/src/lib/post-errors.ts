interface PostErrorLike {
  code?: string | null
  message?: string | null
}

/**
 * Translate PostgREST/Postgres errors into user-facing messages.
 *
 * The database is the source of truth for authorization: even if this helper
 * is bypassed, RLS still rejects writes to another user's posts.
 */
export function getPostErrorMessage(
  error: PostErrorLike | null | undefined,
  fallback: string,
): string {
  if (!error) return fallback

  const message = error.message ?? ''

  if (error.code === '42501' || message.includes('row-level security')) {
    return 'Недостаточно прав для этого действия.'
  }

  if (error.code === 'PGRST116' || message.includes('0 rows')) {
    return 'Пост не найден или у вас нет прав на его изменение.'
  }

  if (error.code === 'PGRST205') {
    return 'Таблица постов ещё не создана. Примените миграцию из supabase/migrations.'
  }

  if (error.code === '23514' || message.includes('posts_content_length_check')) {
    return 'Текст поста должен содержать от 1 до 2000 символов.'
  }

  if (error.code === '23503') {
    return 'Не удалось определить автора поста. Войдите в аккаунт снова.'
  }

  return fallback
}
