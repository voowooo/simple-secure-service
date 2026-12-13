export interface Post {
  id: string
  author_id: string
  author_name: string
  author_avatar?: string
  author_verified?: boolean
  content: string
  created_at: string
  updated_at: string
}
