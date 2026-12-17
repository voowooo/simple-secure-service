const authErrorMessages: Record<string, string> = {
  invalid_credentials: 'Неверный email или пароль.',
  email_not_confirmed:
    'Email не подтверждён. Проверьте почту и перейдите по ссылке из письма.',
  user_already_exists: 'Пользователь с таким email уже зарегистрирован.',
  email_exists: 'Пользователь с таким email уже зарегистрирован.',
  weak_password: 'Пароль слишком простой. Используйте минимум 8 символов, буквы и цифры.',
  same_password: 'Новый пароль должен отличаться от текущего.',
  email_address_invalid: 'Введите корректный email.',
  signup_disabled: 'Регистрация временно отключена в настройках проекта Supabase.',
  email_provider_disabled: 'Вход по email отключён в настройках проекта Supabase.',
  provider_disabled: 'Этот способ входа отключён в настройках проекта Supabase.',
  over_email_send_rate_limit: 'Слишком много писем. Попробуйте немного позже.',
  over_request_rate_limit: 'Слишком много попыток. Попробуйте немного позже.',
  captcha_failed: 'Не удалось пройти проверку капчи. Попробуйте ещё раз.',
  session_not_found: 'Сессия истекла. Войдите снова.',
  refresh_token_not_found: 'Сессия истекла. Войдите снова.',
  validation_failed: 'Проверьте введённые данные.',
}

export function getAuthErrorMessage(
  code: string | undefined,
  message: string,
  fallback: string,
) {
  if (code && authErrorMessages[code]) return authErrorMessages[code]

  const normalized = message.toLowerCase()

  if (normalized.includes('invalid login credentials')) {
    return authErrorMessages.invalid_credentials
  }

  if (normalized.includes('email not confirmed')) {
    return authErrorMessages.email_not_confirmed
  }

  if (normalized.includes('already registered') || normalized.includes('already exists')) {
    return authErrorMessages.user_already_exists
  }

  if (normalized.includes('password')) {
    return authErrorMessages.weak_password
  }

  if (normalized.includes('invalid email') || normalized.includes('validate email')) {
    return authErrorMessages.email_address_invalid
  }

  if (normalized.includes('rate limit') || normalized.includes('too many')) {
    return authErrorMessages.over_request_rate_limit
  }

  return fallback
}
