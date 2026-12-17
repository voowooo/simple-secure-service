export const MAX_IMAGE_BYTES = 5 * 1024 * 1024
export const MAX_IMAGE_LABEL = '5 МБ'
export const ACCEPTED_IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/webp'] as const
export const IMAGE_ACCEPT = ACCEPTED_IMAGE_TYPES.join(',')

/**
 * Early client-side check for a smooth UI. The Go server re-decodes and
 * re-encodes every upload, ignores the declared MIME type and enforces its own
 * limits, so this check is only a convenience.
 */
export function validateImageFile(file: File): string | null {
  if (!ACCEPTED_IMAGE_TYPES.includes(file.type as (typeof ACCEPTED_IMAGE_TYPES)[number])) {
    return 'Выберите изображение JPEG, PNG или WebP.'
  }
  if (file.size === 0) {
    return 'Файл пустой.'
  }
  if (file.size > MAX_IMAGE_BYTES) {
    return `Файл больше ${MAX_IMAGE_LABEL}.`
  }
  return null
}
