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
- `public.verification_requests` — one open request per user. Users insert only
  their own row; the trigger forces `user_id = auth.uid()`, `status = 'pending'`
  and clears decision fields. There is no `UPDATE` grant or policy.
- `public.verified_users` — public read-only badges. Only the decision function
  can write here.
- `private.user_roles` — administrator roles. RLS is enabled, there are no
  policies and no grants, so the table is unreachable through the API.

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

## Verification badges and administrator roles

The verification migration adds `verification_requests`, `verified_users`,
`private.user_roles`, `public.is_admin()` and
`public.decide_verification_request()`.

Administrators are not created by the app. Add them manually in the SQL Editor:

```sql
insert into private.user_roles (user_id, role)
values ('<user uuid>', 'admin')
on conflict (user_id) do update set role = excluded.role;
```

Remove an administrator:

```sql
delete from private.user_roles where user_id = '<user uuid>';
```

Security properties enforced by the database:

- `private.user_roles` has RLS enabled, no policies and no grants for `anon` or
  `authenticated`, so PostgREST cannot read or change it.
- A verification request trigger overwrites `user_id` with `auth.uid()` and
  forces `status = 'pending'`; forged identity or decision fields are ignored.
- Users have no `UPDATE` privilege on `verification_requests`. Only
  `public.decide_verification_request()` can change a request, and that
  security-definer function checks the administrator role itself.
- `verified_users` is readable by everyone and writable only by the decision
  function.
- The Go API also calls `public.is_admin()` before every `/api/admin/*` request,
  but the database check remains the final authority.

If you use the Supabase CLI, link the project and run:

```bash
supabase db push
```

The frontend must only contain the publishable (anon) key. Never put the
`service_role` key, secret key, or database password in `frontend/.env`.
