export const DEFAULT_AVATAR = '🙂'

/**
 * Fallback catalog for the picker. The authoritative whitelist lives in the Go
 * server (`server/internal/avatars`); the picker loads it from /api/avatars.
 */
export const AVATAR_OPTIONS = [
  '🙂',
  '😎',
  '🤓',
  '😺',
  '🐶',
  '🐱',
  '🐼',
  '🦊',
  '🐸',
  '🦄',
  '🐙',
  '🦋',
  '🌙',
  '⭐',
  '🔥',
  '🌈',
  '🍀',
  '🍕',
  '🎮',
  '🎧',
  '🚀',
  '💎',
  '🧠',
  '👾',
] as const

const EMOJI_PATTERN = /\p{Extended_Pictographic}/u
const REGIONAL_INDICATOR_PATTERN = /\p{Regional_Indicator}/u
const KEYCAP_PATTERN = /[0-9#*]\uFE0F?\u20E3/u

export function isEmojiAvatar(value: string): boolean {
  return (
    EMOJI_PATTERN.test(value) ||
    REGIONAL_INDICATOR_PATTERN.test(value) ||
    KEYCAP_PATTERN.test(value)
  )
}
