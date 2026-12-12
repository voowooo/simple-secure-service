# Supabase migrations

Apply the SQL files in this directory to the Supabase project before using
posting features.

1. Open **Supabase Dashboard → SQL Editor → New query**.
2. Paste the contents of the newest file from `migrations/`.
3. Run it once.

Apply every file in order (oldest first). The migrations create:

- `public.posts` — RLS restricts writes to the authenticated owner and keeps
  `author_id` / timestamps server-controlled.
- `public.profiles` — one row per user with an emoji avatar stored as a Unicode
  string, plus a public description and one Spotify track link. Profiles are
  publicly readable; only the owner can insert or update their row.

Avatars are text, not uploaded files: no Storage bucket is required. The
database rejects whitespace, control characters and strings longer than 16
characters.

The profile details migration adds `bio` and `spotify_track_url`:

- `bio` is trimmed, at most 100 characters and rejects control characters;
- `spotify_track_url` is either `NULL` or a single
  `https://open.spotify.com/track/<22-char id>` link with an optional `?si=`
  parameter.

The supported write path is the Go API in `server/`: it checks the exact avatar
against a server-side whitelist and returns a generic error without a reason
when the value is not allowed, and it validates the description and Spotify
link before writing. RLS still ensures that a user can only write their own
profile row.

If you use the Supabase CLI, link the project and run:

```bash
supabase db push
```

The frontend must only contain the publishable (anon) key. Never put the
`service_role` key, secret key, or database password in `frontend/.env`.
