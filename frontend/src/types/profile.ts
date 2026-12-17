export interface Profile {
  id: string
  display_name: string
  avatar: string
  bio: string
  spotify_track_url: string | null
  verified: boolean
  created_at: string
}
