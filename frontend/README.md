# Vue 3 + TypeScript + Vite

This template should help get you started developing with Vue 3 and TypeScript in Vite. The template uses Vue 3 `<script setup>` SFCs, check out the [script setup docs](https://v3.vuejs.org/api/sfc-script-setup.html#sfc-script-setup) to learn more.

Learn more about the recommended Project Setup and IDE Support in the [Vue Docs TypeScript Guide](https://vuejs.org/guide/typescript/overview.html#project-setup).

## Supabase Auth

Registration uses `supabase.auth.signUp` and login uses
`supabase.auth.signInWithPassword`.

### Routes

| Path       | Name       | Access                          |
| ---------- | ---------- | ------------------------------- |
| `/`        | `home`     | everyone                        |
| `/login`   | `login`    | guests only                     |
| `/signup`  | `signup`   | guests only                     |
| `/profile` | `profile`  | authenticated users only        |
| `/users/:id` | `user-profile` | everyone                 |
| `/admin/verification` | `admin-verification` | administrators only |
| `/account` | —          | redirects to `/profile`         |
| `*`        | `not-found`| everyone (404)                  |

The router uses `createWebHistory`, named routes, lazy-loaded views, route
metadata (`requiresAuth`, `requiresAdmin`, `guestOnly`), and a `beforeEach`
guard. Unauthenticated users are redirected to `/login?redirect=<path>` and
sent back after signing in. The admin route asks `GET /api/me` for
`is_admin`; the API still checks the role on every admin request.

### Environment

1. Copy `.env.example` to `.env`.
2. Set `VITE_SUPABASE_URL` to your project URL.
3. Set `VITE_SUPABASE_PUBLISHABLE_KEY` to the publishable (anon) key from
   **Project Settings → API Keys**.
4. Set `VITE_API_URL` to the Go API origin (default `http://localhost:8080`).

Only the publishable/anon key belongs in the frontend. Never put the database
password, `service_role` key, or secret key in this app.

If email confirmation is enabled in Supabase, the user receives a confirmation
email and the session starts after they follow the link. If it is disabled,
`signUp` returns a session immediately.

## Backend API

The Go server in `server/` handles posts, avatar and profile detail updates. It
validates the Supabase access token on every protected request and forwards that
same token to PostgREST, so RLS remains the database-level authority. No
`service_role` key or database password is needed.

```bash
cd server
cp .env.example .env
set -a && source .env && set +a
go run ./cmd/server
```

See `server/README.md` for endpoints, configuration and security notes.

## Posts

Posts are stored in `public.posts`. Before using publishing, apply the SQL
migration from the repository root:

```text
supabase/migrations/20261211120000_create_posts.sql
```

Open **Supabase Dashboard → SQL Editor**, paste the file and run it once. If you
use the Supabase CLI, run `supabase db push` after linking the project.

The frontend creates, edits and deletes posts through the Go API
(`usePosts` → `src/lib/api.ts`). The API verifies the token, rejects any
client-supplied `author_id`/`author_name`, and filters updates and deletes by
the verified user id.

Security model:

- `SELECT` is public, so the feed is visible to guests.
- `INSERT`, `UPDATE` and `DELETE` require `authenticated`.
- `author_id` is always overwritten by a database trigger from `auth.uid()`.
  A client cannot publish as another user, even by sending a fake `author_id`.
- `UPDATE` and `DELETE` policies require `author_id = auth.uid()`.
- The Go server checks the token with Supabase Auth before every write and adds
  `author_id = auth.uid()` to its own update/delete queries.
- `author_name` is display-only and is set server-side from the verified email
  claim. It is never used for authorization.

Only the publishable/anon key belongs in the frontend. Never put the database
password, `service_role` key, or secret key in this app.

If the API returns `PGRST205`, make sure the migration was applied and that
new tables are exposed in **Project Settings → Data API**.

## Avatars

Avatars are emoji stored as a Unicode string in `public.profiles.avatar`
(`text`), not image files. Apply the second migration before using them:

```text
supabase/migrations/20261211130000_create_profiles.sql
```

- Every user can read all avatars, so the feed can show them next to posts.
- A user can only insert or update their own row (`id = auth.uid()`).
- The database rejects empty strings, whitespace, control characters and values
  longer than 16 characters / 64 bytes.
- The Go server additionally accepts only an exact match from its whitelist in
  `server/internal/avatars/avatars.go`. Rejected values get a generic
  `400 {"error":"invalid_request"}` without any explanation.
- A user without a profile row gets the default 🙂; posts by that user fall
  back to the first letter of the display name where no avatar exists.

The picker lives in `frontend/src/components/profile/AvatarPicker.vue` and the
state is managed by `frontend/src/composables/useAvatar.ts`. It loads the
allowed list from `GET /api/avatars` and saves through `PUT /api/me/avatar`.
The same avatar is shown in `ProfileHeader` and on the user's posts in the feed.

## Profile details

The profile also has a short description and one Spotify track link. Apply the
third migration before using them:

```text
supabase/migrations/20261212120000_add_profile_details.sql
```

- `bio` is public, at most 100 characters and cannot contain control characters.
- `spotify_track_url` is public and must be a single track link:
  `https://open.spotify.com/track/<id>` with an optional `?si=` parameter.
  Album, playlist, artist and third-party links are rejected.
- Everyone can read these fields through `GET /api/profiles/{id}`. Only the
  owner can change them through `PUT /api/me/profile`; RLS enforces the same rule.
- The Go server validates both values before the database call. The database
  constraints are a second layer.
- `/profile` is the editable own profile. `/users/:id` is the public read-only
  profile linked from every post.

`frontend/src/components/profile/ProfileDetailsForm.vue` edits the fields,
`useProfile.ts` loads and saves them, and `UserProfileView.vue` renders a public
profile. The public page shows the display name from the user's posts and never
exposes the email. A saved Spotify track is rendered as an embedded player
(`https://open.spotify.com/embed/track/...`) rather than an external link.

## Verification badges

The fourth migration adds verification requests and badges:

```text
supabase/migrations/20261213120000_add_verification.sql
```

- The own profile page shows the badge status, lets the user submit one request
  and withdraw it while it is pending.
- `/admin/verification` lists pending requests for administrators. Only an
  administrator can approve or reject a request, including their own.
- The request body is empty. `user_id` and `status` come from the verified token
  and the database trigger, never from the client.
- The badge is shown next to the display name in `ProfileHeader` and next to the
  author in every `PostCard`.
- The frontend role flag is only a UI hint. The Go API checks the administrator
  role on every `/api/admin/*` request, and the database function checks it
  again.

Administrators are added manually in Supabase SQL Editor; see
`supabase/README.md`.

`frontend/src/components/profile/VerificationRequestCard.vue` renders the own
request, `AdminVerificationView.vue` renders the admin queue, and
`useVerification.ts` / `useAdminVerification.ts` call the API.

## Deploying

Because the app uses HTML5 history routing, the static host must serve
`index.html` for unknown paths (SPA fallback).

## Component structure

Layout:

- `AppLayout` — общий трёхколоночный каркас для всех страниц.
- `AppSidebar` — логотип, меню и состояние пользователя.
- `AppAside` — правая колонка с блоком «О проекте».
- `SiteFooter` — меню и `© 2026 «ETOST»`.

Shared UI:

- `AppLogo` — логотип с вариантами размера, цвета и анимации.
- `AppButton` — кнопка или ссылка-кнопка (`variant`, `block`, `to`).
- `AlertMessage` — сообщения об ошибке, успехе или информация.
- `AuthCard` — карточка формы входа/регистрации.
- `PageCard` — карточка страницы с тем же контейнером.
- `FormInput` — поле с подписью и `v-model`.
- `SupabaseConfigNotice` — предупреждение об отсутствии env-переменных.

Home page:

- `PostFeed` — заголовок, форма публикации, состояния и список постов.
- `PostComposer` — форма создания поста с ограничением 2000 символов.
- `PostCard` — пост, относительное время, редактирование и удаление своих записей.
- `usePosts` — загрузка и CRUD-операции через Go API.
- `lib/api.ts` — HTTP-клиент, токен Supabase и перевод ошибок API.

Profile page:

- `ProfileHeader` — публичная карточка пользователя: аватар, описание, трек.
- `ProfileDetailsForm` — редактирование описания и ссылки на трек.
- `AvatarPicker` — выбор эмодзи из списка, который отдаёт сервер.
- `VerificationRequestCard` — заявка на галочку и её статус.
- `VerifiedBadge` — синяя галочка рядом с именем.
- `useProfile` — загрузка публичного профиля и сохранение своих данных.
- `useVerification` — подача, отзыв и загрузка своей заявки.
- `useAdminVerification` — очередь заявок и решения администратора.
- `useAvatar` — загрузка аватара и сохранение через Go API; сервер проверяет whitelist.
- `PostFeed` — форма публикации и посты пользователя под карточкой профиля.
- `UserProfileView` — публичная страница `/users/:id` без кнопок редактирования.
- `AdminVerificationView` — страница `/admin/verification` для администраторов.

## Posts security

The frontend never sends `author_id`. The database trigger `prepare_post` sets
it from `auth.uid()` and overwrites it on every update. RLS policies reject
updates and deletes for rows owned by another user. Hiding the edit/delete
buttons in `PostCard` is only a UI detail, not the access control.

## Layout

All pages use the same three-column grid: sidebar on the left, page content in
the middle, and the project/footer column on the right. The layout switches to
a single column on narrow screens.


