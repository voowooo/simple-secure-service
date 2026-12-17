<script setup lang="ts">
import { onMounted, watch } from 'vue'
import PostFeed from '../components/posts/PostFeed.vue'
import { useAuth } from '../composables/useAuth'
import { useAvatar } from '../composables/useAvatar'
import { usePosts } from '../composables/usePosts'

const { user } = useAuth()
const { avatar, loadAvatar } = useAvatar()
const {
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
} = usePosts()

watch(
  () => user.value?.id,
  (userId) => {
    if (userId) {
      void loadAvatar(userId)
    }
  },
  { immediate: true },
)

onMounted(() => {
  void loadPosts()
})
</script>

<template>
  <PostFeed
    title="Лента"
    subtitle="Последние записи сообщества."
    :posts="posts"
    :current-user-id="user?.id"
    :current-user-avatar="avatar"
    :loading="isLoading"
    :submitting="isSubmitting"
    :error="errorMessage"
    :can-publish="Boolean(user)"
    empty-text="Пока нет постов. Станьте первым, кто опубликует запись."
    composer-placeholder="Поделитесь новостью или заметкой…"
    :on-create="createPost"
    :on-save="updatePost"
    :on-delete="deletePost"
    :on-replace-image="replaceImage"
    :on-remove-image="removeImage"
    @retry="loadPosts()"
  />
</template>
