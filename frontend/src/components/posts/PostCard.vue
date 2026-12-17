<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import VerifiedBadge from '../VerifiedBadge.vue'
import { MAX_POST_LENGTH } from '../../composables/usePosts'
import { resolveApiUrl } from '../../lib/api'
import { isEmojiAvatar } from '../../lib/avatar'
import {
  IMAGE_ACCEPT,
  MAX_IMAGE_LABEL,
  validateImageFile,
} from '../../lib/image-upload'
import { formatPostTime, wasEdited } from '../../lib/post-time'
import type { Post } from '../../types/post'

const props = defineProps<{
  post: Post
  currentUserId?: string
  currentUserAvatar?: string
  onSave?: (id: string, content: string) => Promise<boolean>
  onDelete?: (id: string) => Promise<boolean>
  onReplaceImage?: (id: string, image: File) => Promise<boolean>
  onRemoveImage?: (id: string) => Promise<boolean>
}>()

const isEditing = ref(false)
const isSaving = ref(false)
const isDeleting = ref(false)
const isImageBusy = ref(false)
const confirmingDelete = ref(false)
const imageError = ref('')
const draft = ref(props.post.content)

const canManage = computed(
  () =>
    Boolean(props.currentUserId && props.onSave && props.onDelete) &&
    props.currentUserId === props.post.author_id,
)

const canManageImage = computed(
  () =>
    Boolean(props.currentUserId && props.onReplaceImage) &&
    props.currentUserId === props.post.author_id,
)

const imageUrl = computed(() => resolveApiUrl(props.post.image_url))

const authorInitial = computed(() => props.post.author_name.charAt(0).toUpperCase() || '?')
const avatarText = computed(() => {
  if (
    props.currentUserAvatar &&
    props.currentUserId &&
    props.post.author_id === props.currentUserId
  ) {
    return props.currentUserAvatar
  }

  return props.post.author_avatar || authorInitial.value
})
const avatarIsEmoji = computed(() => isEmojiAvatar(avatarText.value))
const timeLabel = computed(() => formatPostTime(props.post.created_at))
const edited = computed(() => wasEdited(props.post.created_at, props.post.updated_at))
const canSave = computed(
  () => draft.value.trim().length > 0 && draft.value.length <= MAX_POST_LENGTH && !isSaving.value,
)

watch(
  () => props.post.content,
  (content) => {
    if (!isEditing.value) draft.value = content
  },
)

function startEditing() {
  draft.value = props.post.content
  confirmingDelete.value = false
  isEditing.value = true
}

function cancelEditing() {
  draft.value = props.post.content
  isEditing.value = false
}

async function save() {
  if (!canSave.value || !props.onSave) return

  isSaving.value = true
  const saved = await props.onSave(props.post.id, draft.value)
  isSaving.value = false

  if (saved) {
    isEditing.value = false
  }
}

async function remove() {
  if (!props.onDelete || isDeleting.value) return

  isDeleting.value = true
  const deleted = await props.onDelete(props.post.id)
  isDeleting.value = false

  if (!deleted) {
    confirmingDelete.value = false
  }
}

async function handleImageChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''

  if (!file || !props.onReplaceImage || isImageBusy.value) return

  const problem = validateImageFile(file)
  if (problem) {
    imageError.value = problem
    return
  }

  imageError.value = ''
  isImageBusy.value = true
  const saved = await props.onReplaceImage(props.post.id, file)
  isImageBusy.value = false

  if (!saved) {
    imageError.value = 'Не удалось загрузить фото.'
  }
}

async function removeImage() {
  if (!props.onRemoveImage || isImageBusy.value) return

  imageError.value = ''
  isImageBusy.value = true
  const removed = await props.onRemoveImage(props.post.id)
  isImageBusy.value = false

  if (!removed) {
    imageError.value = 'Не удалось удалить фото.'
  }
}
</script>

<template>
  <article class="rounded-2xl bg-block p-6 shadow-sm">
    <div class="flex items-start gap-3">
      <RouterLink
        :to="{ name: 'user-profile', params: { id: post.author_id } }"
        class="shrink-0 rounded-full transition hover:opacity-80"
        :aria-label="`Профиль ${post.author_name}`"
      >
        <div
          class="flex size-10 items-center justify-center rounded-full bg-bg text-text-primary"
          :class="avatarIsEmoji ? 'text-2xl leading-none' : 'text-sm font-bold'"
          aria-hidden="true"
        >
          {{ avatarText }}
        </div>
      </RouterLink>

      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
          <RouterLink
            :to="{ name: 'user-profile', params: { id: post.author_id } }"
            class="font-semibold text-text-primary hover:underline"
          >
            {{ post.author_name }}
          </RouterLink>
          <VerifiedBadge v-if="post.author_verified" />
          <span class="text-xs text-secondary">
            {{ timeLabel }}
            <template v-if="edited"> · изменён</template>
          </span>
        </div>

        <template v-if="isEditing">
          <textarea
            v-model="draft"
            :maxlength="MAX_POST_LENGTH"
            rows="4"
            aria-label="Редактировать пост"
            class="mt-3 w-full resize-y rounded-xl border border-white/10 bg-bg px-4 py-3 text-text-primary outline-none transition focus:border-white/30 focus:ring-2 focus:ring-white/10"
          />

          <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
            <span class="text-xs text-secondary">{{ draft.length }} / {{ MAX_POST_LENGTH }}</span>

            <div class="flex items-center gap-2">
              <button
                type="button"
                class="cursor-pointer rounded-lg px-3 py-2 text-xs font-semibold text-secondary transition hover:bg-white/5 hover:text-text-primary"
                :disabled="isSaving"
                @click="cancelEditing"
              >
                Отмена
              </button>
              <button
                type="button"
                class="cursor-pointer rounded-lg bg-text-primary px-3 py-2 text-xs font-semibold text-bg transition hover:bg-white/90 disabled:cursor-not-allowed disabled:opacity-50"
                :disabled="!canSave"
                @click="save"
              >
                {{ isSaving ? 'Сохраняем…' : 'Сохранить' }}
              </button>
            </div>
          </div>
        </template>

        <template v-else>
          <p class="mt-3 whitespace-pre-line break-words text-text-primary">{{ post.content }}</p>

          <img
            v-if="imageUrl"
            :src="imageUrl"
            alt="Изображение к посту"
            loading="lazy"
            decoding="async"
            class="mt-3 max-h-[32rem] w-full rounded-xl bg-bg object-contain"
          />

          <p v-if="imageError" class="mt-2 text-xs text-red-300">{{ imageError }}</p>

          <div v-if="canManage" class="mt-3 flex flex-wrap items-center gap-3 text-xs">
            <button
              type="button"
              class="cursor-pointer font-medium text-secondary transition hover:text-text-primary hover:underline"
              @click="startEditing"
            >
              Редактировать
            </button>
            <label
              v-if="canManageImage"
              class="cursor-pointer font-medium text-secondary transition hover:text-text-primary hover:underline"
            >
              {{ isImageBusy ? 'Загружаем…' : post.image_url ? 'Заменить фото' : 'Добавить фото' }}
              <input
                type="file"
                class="sr-only"
                :accept="IMAGE_ACCEPT"
                :disabled="isImageBusy"
                @change="handleImageChange"
              />
            </label>
            <button
              v-if="post.image_url && onRemoveImage"
              type="button"
              class="cursor-pointer font-medium text-secondary transition hover:text-text-primary hover:underline disabled:opacity-50"
              :disabled="isImageBusy"
              @click="removeImage"
            >
              Удалить фото
            </button>
            <button
              type="button"
              class="cursor-pointer font-medium text-red-300 transition hover:text-red-200 hover:underline"
              @click="confirmingDelete = !confirmingDelete"
            >
              Удалить
            </button>
            <span v-if="canManageImage" class="text-secondary">
              до {{ MAX_IMAGE_LABEL }}
            </span>
          </div>

          <div
            v-if="confirmingDelete"
            class="mt-3 flex flex-wrap items-center gap-3 rounded-xl bg-red-500/10 px-4 py-3 text-xs text-red-200"
          >
            <span>Удалить этот пост?</span>
            <button
              type="button"
              class="cursor-pointer font-semibold text-red-100 underline disabled:opacity-50"
              :disabled="isDeleting"
              @click="remove"
            >
              {{ isDeleting ? 'Удаляем…' : 'Да, удалить' }}
            </button>
            <button
              type="button"
              class="cursor-pointer font-medium text-secondary underline"
              :disabled="isDeleting"
              @click="confirmingDelete = false"
            >
              Отмена
            </button>
          </div>
        </template>
      </div>
    </div>
  </article>
</template>
