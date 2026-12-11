<script setup lang="ts">
import { computed, ref } from 'vue'
import AppButton from '../AppButton.vue'
import { MAX_POST_LENGTH } from '../../composables/usePosts'

const props = withDefaults(
  defineProps<{
    isSubmitting?: boolean
    placeholder?: string
    onPublish?: (content: string) => Promise<boolean>
  }>(),
  {
    isSubmitting: false,
    placeholder: 'Что нового?',
  },
)

const content = ref('')
const canSubmit = computed(
  () => content.value.trim().length > 0 && content.value.length <= MAX_POST_LENGTH && !props.isSubmitting,
)

async function handleSubmit() {
  if (!canSubmit.value || !props.onPublish) return

  const published = await props.onPublish(content.value)

  if (published) {
    content.value = ''
  }
}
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

    <div class="mt-3 flex flex-wrap items-center justify-between gap-3">
      <span class="text-xs text-secondary">
        {{ content.length }} / {{ MAX_POST_LENGTH }}
      </span>

      <AppButton type="submit" :block="false" :disabled="!canSubmit">
        {{ isSubmitting ? 'Публикуем…' : 'Опубликовать' }}
      </AppButton>
    </div>
  </form>
</template>
