<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import AppButton from '../AppButton.vue'
import { MAX_POST_LENGTH } from '../../composables/usePosts'
import {
  IMAGE_ACCEPT,
  MAX_IMAGE_LABEL,
  validateImageFile,
} from '../../lib/image-upload'

const props = withDefaults(
  defineProps<{
    isSubmitting?: boolean
    placeholder?: string
    onPublish?: (content: string, image?: File) => Promise<boolean>
  }>(),
  {
    isSubmitting: false,
    placeholder: 'Что нового?',
  },
)

const content = ref('')
const selectedImage = ref<File | null>(null)
const previewUrl = ref('')
const imageError = ref('')

const canSubmit = computed(
  () =>
    content.value.trim().length > 0 &&
    content.value.length <= MAX_POST_LENGTH &&
    !props.isSubmitting,
)

function revokePreview() {
  if (previewUrl.value) {
    URL.revokeObjectURL(previewUrl.value)
    previewUrl.value = ''
  }
}

function clearImage() {
  selectedImage.value = null
  imageError.value = ''
  revokePreview()
}

function handleFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  // Reset the input so choosing the same file again still fires "change".
  input.value = ''

  if (!file) return

  const problem = validateImageFile(file)
  if (problem) {
    clearImage()
    imageError.value = problem
    return
  }

  revokePreview()
  selectedImage.value = file
  previewUrl.value = URL.createObjectURL(file)
  imageError.value = ''
}

async function handleSubmit() {
  if (!canSubmit.value || !props.onPublish) return

  const published = await props.onPublish(
    content.value,
    selectedImage.value ?? undefined,
  )

  if (published) {
    content.value = ''
    clearImage()
  }
}

onBeforeUnmount(revokePreview)
</script>

<template>
  <form class="rounded-2xl bg-block p-6 shadow-sm" @submit.prevent="handleSubmit">
    <label for="post-content" class="sr-only">Текст поста</label>
    <textarea
      id="post-content"
      v-model="content"
      :maxlength="MAX_POST_LENGTH"
      :placeholder="placeholder"
      rows="3"
      class="w-full resize-y rounded-xl border border-white/10 bg-bg px-4 py-3 text-text-primary placeholder:text-white/30 outline-none transition focus:border-white/30 focus:ring-2 focus:ring-white/10"
    />

    <div v-if="previewUrl" class="relative mt-3 overflow-hidden rounded-xl bg-bg">
      <img
        :src="previewUrl"
        alt="Предпросмотр изображения"
        class="max-h-80 w-full object-contain"
      />
      <button
        type="button"
        class="absolute right-2 top-2 cursor-pointer rounded-lg bg-black/70 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-black/85"
        @click="clearImage"
      >
        Убрать фото
      </button>
    </div>

    <p v-if="imageError" class="mt-2 text-xs text-red-300">{{ imageError }}</p>

    <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-3">
        <label
          class="cursor-pointer rounded-lg px-3 py-2 text-xs font-semibold text-secondary transition hover:bg-white/5 hover:text-text-primary"
        >
          {{ selectedImage ? 'Заменить фото' : 'Добавить фото' }}
          <input
            type="file"
            class="sr-only"
            :accept="IMAGE_ACCEPT"
            :disabled="isSubmitting"
            @change="handleFileChange"
          />
        </label>
        <span class="text-xs text-secondary">
          JPEG, PNG или WebP до {{ MAX_IMAGE_LABEL }}
        </span>
      </div>

      <div class="flex items-center gap-3">
        <span class="text-xs text-secondary">
          {{ content.length }} / {{ MAX_POST_LENGTH }}
        </span>
        <AppButton type="submit" :block="false" :disabled="!canSubmit">
          {{ isSubmitting ? 'Публикуем…' : 'Опубликовать' }}
        </AppButton>
      </div>
    </div>
  </form>
</template>
