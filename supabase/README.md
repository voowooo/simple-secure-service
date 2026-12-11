# Supabase migrations

Apply the SQL files in this directory to the Supabase project before using
posting features.

1. Open **Supabase Dashboard → SQL Editor → New query**.
2. Paste the contents of the newest file from `migrations/`.
3. Run it once.

The migration creates `public.posts`, enables RLS, restricts writes to the
authenticated owner, and keeps `author_id` / timestamps server-controlled.

If you use the Supabase CLI, link the project and run:

```bash
supabase db push
```

The frontend must only contain the publishable (anon) key. Never put the
`service_role` key, secret key, or database password in `frontend/.env`.
