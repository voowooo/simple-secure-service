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

If email confirmation is enabled in Supabase (it is on in this project),
`signUp` returns a user without a session until they follow the emailed link.
Until confirmed, the API allows public reads but rejects writes with
`403 email_not_confirmed`. Passwords must be at least 8 characters and contain
letters and digits.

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

Posts are stored in `public.posts` in the configured Supabase project; the
schema is already deployed.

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
  `author_id = auth.uid()` to its own update/delete queries. Writes also require
  a confirmed email.
- `author_name` is always the neutral fallback `Пользователь`; the trigger
  never derives it from email. The API substitutes the user's chosen
  `profiles.display_name` when serializing posts, so posts never leak email
  fragments.
- The feed is paginated (`GET /api/posts?limit=&offset=`) and returns
  `has_more`; the frontend loads more on demand.
- Request bodies must be JSON with the right `Content-Type`; API responses
  include security headers and rate limiting.

### Post images

Creating a post with an image is two steps:

1. `POST /api/posts` with JSON `{ "content": "..." }`;
2. `POST /api/posts/{id}/image` with `multipart/form-data` field `image`.

Images are validated in the browser for UX (`lib/image-upload.ts`: JPEG, PNG
or WebP up to 5 MiB) and strictly re-validated and re-encoded by the Go server.
The bucket is private; the UI displays `post.image_url` (`/api/posts/{id}/image?v=...`)
served by the API with `nosniff`, `ETag` and `304`. Replacing or removing an
image is only offered to the author and enforced by the API and RLS. The raw
`image_path` is never sent to the browser and must never be accepted from it.

Only the publishable/anon key belongs in the frontend. Never put the database
password, `service_role` key, or secret key in this app.

If the API returns `PGRST205`, make sure `public.posts` and related functions
are exposed in **Project Settings → Data API**.

## Avatars

Avatars are emoji stored as a Unicode string in `public.profiles.avatar`
(`text`), not image files.

- A user can only insert or update their own row (`id = auth.uid()`).
- The database rejects empty strings, whitespace, control characters and values
  longer than 16 characters / 64 bytes, and enforces a foreign key to
  `public.allowed_avatars`.
- The Go server additionally accepts only an exact match from its whitelist in
  `server/internal/avatars/avatars.go`. Rejected values get a generic
  `400 {"error":"invalid_request"}` without any explanation.
- A user without a profile row gets the default 🙂; posts by that user fall
  back to the first letter of the display name where no avatar exists.

The picker lives in `frontend/src/components/profile/AvatarPicker.vue` and the
state is managed by `frontend/src/composables/useAvatar.ts`. It loads the
allowed list from `GET /api/avatars` and saves through `PUT /api/me/avatar`.
Avatars and public names for posts are loaded from `GET /api/profiles/{id}`
and the post payload; the browser never queries `public.profiles` directly
(direct `SELECT` is limited to the owner's row, and `anon` has no table grant).

## Profile details

The profile has a user-chosen public display name, a short description and one
Spotify track link.

- `display_name` is public, at most 40 characters, no control characters;
  empty is allowed. It is user-chosen and never derived from email.
- `bio` is public, at most 100 characters and cannot contain control characters.
- `spotify_track_url` is public and must be a single track link:
  `https://open.spotify.com/track/<id>` with an optional `?si=` parameter.
  Album, playlist, artist and third-party links are rejected.
- Everyone can read these fields through `GET /api/profiles/{id}` (backed by the
  security-definer RPC `get_public_profile`). Unknown UUIDs return `404`.
  Only the owner can change them through `PUT /api/me/profile`; RLS enforces the
  same rule.
- The Go server validates the values before the database call; database
  constraints are a second layer. Invalid values get
  `400 invalid_display_name`, `invalid_bio` or `invalid_spotify_url`.
- `/profile` is the editable own profile. `/users/:id` is the public read-only
  profile linked from every post.

`frontend/src/components/profile/ProfileDetailsForm.vue` edits the fields,
`useProfile.ts` loads and saves them, and `UserProfileView.vue` renders a public
profile. The public page shows the chosen display name and never exposes the
email. A saved Spotify track is rendered as an embedded player
(`https://open.spotify.com/embed/track/...`) rather than an external link.

## Verification badges

Verification requests and badges are stored in `public.verification_requests`
and `public.verified_users`; administrator roles live in `private.user_roles`.

- The own profile page shows the badge status, lets the user submit one request
  and withdraw it while it is pending. The badge is only shown for the logged-in
  user's own profile; public profiles expose `verified` from `get_public_profile`.
- `/admin/verification` lists pending requests for administrators. Only an
  administrator can approve or reject a request, including their own, and admin
  actions also require a confirmed email.
- The request body is empty. `user_id` and `status` come from the verified token
  and the database trigger, never from the client.
- The badge is shown next to the display name in `ProfileHeader` and next to the
  author in every `PostCard`.
- The frontend role flag is only a UI hint. The Go API checks the administrator
  role on every `/api/admin/*` request, and the database function checks it
  again.

Administrators are added manually in Supabase SQL Editor with an
`insert into private.user_roles` query; the app cannot change roles.

`frontend/src/components/profile/VerificationRequestCard.vue` renders the own
request, `AdminVerificationView.vue` renders the admin queue, and
`useVerification.ts` / `useAdminVerification.ts` call the API.

## Deploying

Because the app uses HTML5 history routing, the static host must serve
`index.html` for unknown paths (SPA fallback).

The app itself lives behind the Go API, but the static host should still send
security headers on `/*`:

```text
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
Referrer-Policy: strict-origin-when-cross-origin
Permissions-Policy: geolocation=(), microphone=(), camera=()
Strict-Transport-Security: max-age=31536000; includeSubDomains
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://<API_ORIGIN>; connect-src 'self' https://<PROJECT_REF>.supabase.co https://<API_ORIGIN>; font-src 'self' data:; frame-src https://open.spotify.com; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'
```

Set `VITE_SUPABASE_URL`, `VITE_SUPABASE_PUBLISHABLE_KEY` and `VITE_API_URL` at
build time; only the publishable key belongs in the frontend.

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
- `PostComposer` — форма создания поста с ограничением 2000 символов и выбором изображения.
- `PostCard` — пост, изображение, относительное время, редактирование, замена/удаление изображения и удаление своих записей.
- `usePosts` — загрузка, пагинация, CRUD и загрузка/замена/удаление изображений через Go API.
- `lib/api.ts` — HTTP-клиент, токен Supabase, multipart-загрузка и перевод ошибок API.
- `lib/image-upload.ts` — клиентская проверка типа и размера изображения перед загрузкой (сервер проверяет всё заново).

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


