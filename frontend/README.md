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
| `/account` | —          | redirects to `/profile`         |
| `*`        | `not-found`| everyone (404)                  |

The router uses `createWebHistory`, named routes, lazy-loaded views, route
metadata (`requiresAuth`, `guestOnly`), and a `beforeEach` guard. Unauthenticated
users are redirected to `/login?redirect=<path>` and sent back after signing in.

### Environment

1. Copy `.env.example` to `.env`.
2. Set `VITE_SUPABASE_URL` to your project URL.
3. Set `VITE_SUPABASE_PUBLISHABLE_KEY` to the publishable (anon) key from
   **Project Settings → API Keys**.

Only the publishable/anon key belongs in the frontend. Never put the database
password, `service_role` key, or secret key in this app.

If email confirmation is enabled in Supabase, the user receives a confirmation
email and the session starts after they follow the link. If it is disabled,
`signUp` returns a session immediately.

## Posts

Posts are stored in `public.posts`. Before using publishing, apply the SQL
migration from the repository root:

```text
supabase/migrations/20261211120000_create_posts.sql
```

Open **Supabase Dashboard → SQL Editor**, paste the file and run it once. If you
use the Supabase CLI, run `supabase db push` after linking the project.

Security model:

- `SELECT` is public, so the feed is visible to guests.
- `INSERT`, `UPDATE` and `DELETE` require `authenticated`.
- `author_id` is always overwritten by a database trigger from `auth.uid()`.
  A client cannot publish as another user, even by sending a fake `author_id`.
- `UPDATE` and `DELETE` policies require `author_id = auth.uid()`.
- The client calls `supabase.auth.getUser()` before writes to fail early on an
  invalid token. The authoritative check is still RLS in Postgres.
- `author_name` is display-only and is set server-side from the verified email
  claim. It is never used for authorization.

Only the publishable/anon key belongs in the frontend. Never put the database
password, `service_role` key, or secret key in this app.

If the API returns `PGRST205`, make sure the migration was applied and that
new tables are exposed in **Project Settings → Data API**.

### Deploying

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
- `usePosts` — загрузка и CRUD-операции через Supabase.

Profile page:

- `ProfileHeader` — информация о пользователе и выход из аккаунта.
- `PostFeed` — форма публикации и посты пользователя под карточкой профиля.

## Posts security

The frontend never sends `author_id`. The database trigger `prepare_post` sets
it from `auth.uid()` and overwrites it on every update. RLS policies reject
updates and deletes for rows owned by another user. Hiding the edit/delete
buttons in `PostCard` is only a UI detail, not the access control.

## Layout

All pages use the same three-column grid: sidebar on the left, page content in
the middle, and the project/footer column on the right. The layout switches to
a single column on narrow screens.


