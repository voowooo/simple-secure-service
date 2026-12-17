# Simple Secure Service

Учебный проект: мини-приложение с постами, изображениями к постам, публичными
профилями и галочкой подтверждения. Фронтенд — Vue 3, сервер — Go, база,
хранилище изображений и аутентификация — Supabase/Postgres. Все проверки прав
выполняются на сервере и в базе, а не в браузере.

Проект уже подключён к рабочему проекту Supabase: схема, RLS-политики,
security-definer функции, приватный bucket изображений и настройки Auth
развёрнуты. Для запуска не нужно ничего настраивать в базе: скопируйте
`.env.example`, запустите сервер и фронтенд.

## Возможности

- регистрация и вход по email и паролю с обязательным подтверждением email;
- лента постов с постраничной загрузкой; создавать, редактировать и удалять
  можно только свои посты;
- изображение к посту: загрузка, замена и удаление только автором;
- профиль: отображаемое имя до 40 символов, эмодзи-аватар, описание до 100
  символов и один трек Spotify;
- публичная страница профиля `/users/:id` без email и кнопок редактирования;
- заявка на галочку подтверждения и её отзыв до решения администратора;
- очередь заявок для администратора: одобрить или отклонить;
- галочка отображается в профиле и рядом с автором каждого поста.

## Стек

| Слой | Технологии |
| ---- | ---------- |
| Фронтенд | Vue 3 (`<script setup>`), TypeScript, Vite 8, Tailwind CSS 4, Vue Router |
| Сервер | Go 1.22, стандартная библиотека `net/http`, `log/slog` |
| База | Supabase Postgres, RLS, триггеры, security-definer функции |
| Изображения | приватный Supabase Storage bucket, перекодирование на Go |
| Аутентификация | Supabase Auth (email + пароль, JWT access token) |
| Документация API | `openapi.json` (OpenAPI 3.0.3) |

## Структура репозитория

```text
frontend/                  SPA: страницы, компоненты, composables
server/                    Go API: авторизация, валидация, изображения, вызовы Supabase
openapi.json               спецификация HTTP API
README.md                  этот файл
```

Подробности по слоям — в `frontend/README.md` и `server/README.md`.

## Быстрый запуск

Нужны Node.js 22.12+ (требование Vite 8), npm и Go 1.22+.

### 1. Go API

```bash
cd server
cp .env.example .env
set -a && source .env && set +a
go run ./cmd/server
```

Сервер слушает `http://localhost:8080`. Проверка:

```bash
curl http://localhost:8080/healthz
# {"status":"ok"}
```

### 2. Фронтенд

Во втором терминале:

```bash
cd frontend
cp .env.example .env
npm install
npm run dev
```

Приложение откроется на `http://localhost:5173`. Зарегистрируйтесь через
`/signup` и подтвердите email по ссылке из письма — до подтверждения чтение
доступно, но создавать посты и менять профиль нельзя (`403 email_not_confirmed`).
Если письмо не пришло (у встроенной почты Supabase строгий лимит), владелец
проекта может подтвердить пользователя в **Authentication → Users → Confirm
email** или выдать уже подтверждённый аккаунт.

После входа обновите страницу: в боковом меню появится пункт «Заявки», а
`/admin/verification` откроет очередь. Если доступа к SQL Editor нет,
попросите владельца проекта выполнить запрос.

## Подключение к Supabase

Проект использует готовый Supabase-проект:

```text
URL:             https://sdyaqhfkretqyrhdkirm.supabase.co
Publishable key: sb_publishable_05zNEzklqUadp25clgH80Q_R5dbU3V-
```

Эти значения уже записаны в `server/.env.example` и `frontend/.env.example`,
поэтому после `cp .env.example .env` ничего править не нужно.

`Publishable key` — публичный ключ. Его можно показывать и передавать: он не
даёт доступа к чужим данным, потому что все запросы ограничены RLS-политиками.
В проекте **нет** и не должно быть `service_role` или пароля базы: сервер
работает только с токеном пользователя и публичным ключом.

## Архитектура

```text
Браузер (Vue 3)
   │  fetch + Authorization: Bearer <access_token>
   ▼
Go API (:8080)
   │  1. GET /auth/v1/user — проверка токена в Supabase Auth
   │  2. PostgREST — запросы к базе с токеном пользователя
   │  3. Storage — приватные изображения и их проксирование
   ▼
Supabase (Auth + PostgREST + Storage)
   ▼
Postgres: RLS-политики, триггеры, функции
```

Сервер не ходит в базу от имени суперпользователя. Он проверяет access token,
а затем передаёт этот же токен в PostgREST. Поэтому даже при ошибке в коде API
Postgres не отдаст и не изменит чужие строки.

## Безопасность

- **Токен проверяется на каждом защищённом запросе.** Go-сервер вызывает
  `GET /auth/v1/user`; отсутствующий, просроченный или подделанный токен даёт
  `401 unauthorized`. Только подтверждённый email допускает запись; админские
  решения тоже требуют подтверждённого адреса.
- **RLS — последняя линия защиты.** Запросы к данным идут с токеном
  пользователя, а не с `service_role`. Публичные данные читаются по явным
  политикам и через security-definer RPC, а менять строки можно только свои.
- **Профили нельзя перечислять.** Прямой `SELECT` из `public.profiles` разрешён
  только владельцу строки; у `anon` нет права чтения таблицы. Публичные поля
  отдаёт RPC `get_public_profile`, который возвращает только имя, аватар,
  описание, трек, дату регистрации и флаг галочки. Несуществующий UUID
  возвращает честный `404`, а не фиктивную строку.
- **Владение проверяется дважды.** Для `PATCH`/`DELETE` постов сервер
  дополнительно фильтрует по `author_id`, а RLS независимо проверяет
  `auth.uid()`.
- **Автора нельзя подделать.** `author_id` и `author_name` не принимаются от
  клиента: неизвестные JSON-поля отклоняются с `400`. Триггер базы ставит
  автора из `auth.uid()` и никогда не выводит имя из email.
- **Имя пользователя — только публичное.** `profiles.display_name` выбирает сам
  пользователь (до 40 символов, без управляющих символов). Email и его часть
  никогда не показываются другим и не сохраняются в постах.
- **Аватар — только из whitelist.** Сервер сверяет значение с закрытым списком
  эмодзи, а Postgres дополнительно проверяет внешний ключ на
  `public.allowed_avatars`. На недопустимый вариант — одинаковый
  `400 {"error":"invalid_request"}` без причины и эха значения.
- **Профиль валидируется на сервере.** Описание — до 100 символов без
  управляющих символов; ссылка — ровно один трек
  `https://open.spotify.com/track/<22 символа>` с необязательным `?si=...`.
  Ошибки: `invalid_display_name`, `invalid_bio` и `invalid_spotify_url`.
- **Изображения обрабатываются максимально строго.** Сервер не доверяет имени
  файла, заявленному MIME-типу и содержимому: изображение декодируется,
  проверяются лимиты (5 МБ, 24 Мп, сторона до 8192 px), EXIF-ориентация
  применяется, метаданные и лишние данные отбрасываются, картинка
  перекодируется (JPEG/WebP → JPEG, PNG остаётся PNG) и ужимается до 1600 px
  по длинной стороне. SVG, GIF и произвольные байты отклоняются. Файл лежит в
  приватном bucket только в папке `<user_id>/<post_id>/<random>.<ext>`;
  сменить путь или привязать объект к чужому посту нельзя даже прямым вызовом
  RPC. Браузер получает байты только через `GET /api/posts/{id}/image`,
  который заново проверяет сигнатуру, отдаёт `Content-Type` по факту,
  `X-Content-Type-Options: nosniff`, `ETag`/`304`, `Cache-Control: immutable` и
  версионированный URL. Внутренний `image_path` наружу не отдаётся.
- **Роли администраторов недоступны через API.** Они лежат в
  `private.user_roles`: RLS включён, политик и грантов у `anon`/`authenticated`
  нет. Таблицу может менять только владелец базы через SQL.
- **Администратор проверяется дважды.** Go API вызывает `public.is_admin()` с
  токеном пользователя перед каждым `/api/admin/*`, а функция
  `public.decide_verification_request()` независимо проверяет роль ещё раз.
- **Заявку нельзя подделать.** Тело `POST /api/me/verification` должно быть
  пустым. Триггер перезаписывает `user_id` из `auth.uid()`, ставит
  `status = 'pending'` и обнуляет поля решения. Обновлять заявки напрямую
  нельзя.
- **Флаги fail-closed.** Если проверка роли или галочки не удалась, `/api/me`
  возвращает `false`, а не доступ.
- **Ограничение частоты запросов.** У API есть лимиты по IP и по пользователю
  (создание постов, загрузка изображений, записи профиля/заявок). Превышение —
  `429 rate_limited` с `Retry-After`.
- **JSON и заголовки.** Запросы с телом обязаны иметь `Content-Type:
  application/json` (иначе `415 unsupported_media_type`). API отдаёт
  `X-Content-Type-Options`, `X-Frame-Options: DENY`, строгий CSP,
  `Referrer-Policy`, `Permissions-Policy`, HSTS и `Cache-Control: no-store`
  (кроме изображений).
- **Пароли и регистрация.** Подтверждение email включено, минимальная длина
  пароля — 8 символов с буквами и цифрами. Защита от утёкших паролей
  (HaveIBeenPwned) в Supabase доступна только на платных тарифах; на Free её
  включают при переходе на Pro.
- **Секретов в коде нет.** В браузере и на сервере только publishable key.
  Токены и секреты не логируются. Тело JSON-запроса ограничено 64 КБ, у
  сервера есть таймауты и восстановление после паник.

## HTTP API

Полная спецификация со схемами, кодами ошибок и примерами — в
[`openapi.json`](./openapi.json). Посмотреть в браузере:

```bash
npx @redocly/cli preview-docs openapi.json
```

Основные маршруты:

| Метод | Путь | Доступ |
| ----- | ---- | ------ |
| `GET` | `/healthz` | публичный |
| `GET` | `/api/avatars` | публичный |
| `GET` | `/api/profiles/{id}` | публичный, `404` для неизвестного id |
| `GET` | `/api/posts` | публичный, `?author_id=<uuid>&limit=&offset=` |
| `GET` | `/api/posts/{id}/image` | публичный прокси изображения |
| `GET` | `/api/me` | с токеном |
| `PUT` | `/api/me/avatar` | с токеном и подтверждённым email |
| `PUT` | `/api/me/profile` | с токеном и подтверждённым email |
| `GET/POST/DELETE` | `/api/me/verification` | с токеном |
| `POST` | `/api/posts` | с токеном и подтверждённым email |
| `PATCH/DELETE` | `/api/posts/{id}` | с токеном, только свой пост |
| `POST/DELETE` | `/api/posts/{id}/image` | с токеном, только свой пост |
| `GET` | `/api/admin/verification-requests` | только администратор |
| `POST` | `/api/admin/verification-requests/{id}/approve` | только администратор |
| `POST` | `/api/admin/verification-requests/{id}/reject` | только администратор |

Посты создаются в два шага: `POST /api/posts` с JSON `{"content":"..."}`, затем
`POST /api/posts/{id}/image` с `multipart/form-data` в поле `image`. Лента
возвращает `has_more` и принимает `limit` (1–50, по умолчанию 30) и `offset`.

Защищённые запросы требуют заголовок:

```http
Authorization: Bearer <supabase access token>
```

## Данные

В рабочем проекте Supabase используются таблицы:

- `public.posts` — посты; `author_name` — нейтральный запасной вариант
  («Пользователь»), публичное имя подставляется API из профиля; `image_path`
  меняется только security-definer функциями; чтение публичное, запись только
  автором;
- `public.profiles` — `display_name`, эмодзи-аватар, описание и ссылка на трек;
  прямое чтение только своей строки, публичные поля — через RPC;
- `public.allowed_avatars` — серверный whitelist эмодзи, на который ссылается
  `profiles.avatar`;
- `public.verified_users` — публично читаемые галочки;
- `public.verification_requests` — заявки, не более одной открытой на
  пользователя;
- `private.user_roles` — роли администраторов, недоступные через API;
- `storage` — приватный bucket `post-images` с RLS по папке пользователя.

Схема уже развёрнута в hosted-проекте, отдельная настройка базы для запуска не
требуется. Миграционных файлов в репозитории нет: изменения применяются вручную
через SQL Editor; эталонный SQL находится ниже и уже выполнен в проекте.

<details>
<summary>SQL изменений безопасности, применённых в hosted Supabase</summary>

```sql
-- 1. Серверный whitelist аватаров (должен совпадать с
-- server/internal/avatars/avatars.go)
create table if not exists public.allowed_avatars (
  avatar text primary key
    check (avatar = btrim(avatar) and char_length(avatar) between 1 and 16
      and octet_length(avatar) <= 64 and avatar !~ '[[:space:][:cntrl:]]')
);

insert into public.allowed_avatars (avatar) values
  ('🙂'),('😎'),('🤓'),('😺'),('🐶'),('🐱'),('🐼'),('🦊'),('🐸'),('🦄'),
  ('🐙'),('🦋'),('🌙'),('⭐'),('🔥'),('🌈'),('🍀'),('🍕'),('🎮'),('🎧'),
  ('🚀'),('💎'),('🧠'),('👾'),('💿')
on conflict (avatar) do nothing;

alter table public.allowed_avatars enable row level security;
drop policy if exists "Allowed avatars are readable by everyone" on public.allowed_avatars;
create policy "Allowed avatars are readable by everyone" on public.allowed_avatars
  for select to anon, authenticated using (true);
revoke all on public.allowed_avatars from anon, authenticated;
grant select on public.allowed_avatars to anon, authenticated;

do $$
begin
  if not exists (
    select 1 from pg_constraint where conname = 'profiles_avatar_allowed_fkey'
  ) then
    alter table public.profiles
      add constraint profiles_avatar_allowed_fkey
      foreign key (avatar) references public.allowed_avatars(avatar) on update cascade;
  end if;
end;
$$;

-- 2. Публичное имя, выбранное пользователем (никогда не из email)
alter table public.profiles add column if not exists display_name text not null default '';
alter table public.profiles drop constraint if exists profiles_display_name_check;
alter table public.profiles add constraint profiles_display_name_check
  check (display_name = btrim(display_name)
    and char_length(display_name) <= 40
    and display_name !~ '[[:cntrl:]]');

create or replace function private.prepare_profile()
returns trigger
language plpgsql
set search_path = ''
as $$
begin
  new.avatar := btrim(new.avatar);
  new.bio := btrim(new.bio);
  new.display_name := btrim(coalesce(new.display_name, ''));
  new.spotify_track_url := nullif(btrim(coalesce(new.spotify_track_url, '')), '');

  if tg_op = 'INSERT' then
    new.id := coalesce(auth.uid(), new.id);
    new.created_at := now();
  else
    new.id := old.id;
    new.created_at := old.created_at;
  end if;

  new.updated_at := now();
  return new;
end;
$$;

-- 3. Посты не копируют имя из email; публичное имя подставляет Go API
create or replace function private.prepare_post()
returns trigger
language plpgsql
set search_path = ''
as $$
declare
  v_allow_image boolean := coalesce(current_setting('app.attach_post_image', true), '') = 'on';
begin
  if auth.uid() is null then
    raise exception 'Authentication required' using errcode = '42501';
  end if;

  new.author_id := auth.uid();
  new.author_name := 'Пользователь';
  new.content := btrim(new.content);

  if tg_op = 'INSERT' then
    new.id := coalesce(new.id, gen_random_uuid());
    new.created_at := now();
    new.image_path := null;
  else
    new.id := old.id;
    new.created_at := old.created_at;
    if not v_allow_image then
      new.image_path := old.image_path;
    end if;
  end if;

  new.updated_at := now();
  return new;
end;
$$;

-- Очистка уже сохранённых имён из email без пометки постов изменёнными
begin;
alter table public.posts disable trigger posts_prepare;
update public.posts set author_name = 'Пользователь'
  where author_name <> 'Пользователь';
alter table public.posts enable trigger posts_prepare;
commit;

-- 4. Прямое чтение профилей — только своей строки; anon читает через RPC
drop policy if exists "Profiles are readable by everyone" on public.profiles;
drop policy if exists "Users can read their own profile" on public.profiles;
create policy "Users can read their own profile" on public.profiles
  for select to authenticated using ((select auth.uid()) = id);
revoke all on public.profiles from anon;

-- 5. Публичные поля профиля через security-definer RPC. Строки берутся из
-- auth.users, поэтому пользователь без настроенного профиля существует со
-- значениями по умолчанию, а неизвестный UUID даёт пустой результат (404).
create or replace function public.get_public_profile(p_id uuid)
returns table (
  id uuid,
  display_name text,
  avatar text,
  bio text,
  spotify_track_url text,
  verified boolean,
  created_at timestamptz
)
language sql
stable
security definer
set search_path = ''
as $$
  select
    u.id,
    coalesce(p.display_name, ''),
    coalesce(p.avatar, '🙂'),
    coalesce(p.bio, ''),
    p.spotify_track_url,
    exists (select 1 from public.verified_users v where v.user_id = u.id),
    coalesce(p.created_at, u.created_at)
  from auth.users u
  left join public.profiles p on p.id = u.id
  where u.id = p_id;
$$;

create or replace function public.get_public_profiles(p_ids uuid[])
returns table (id uuid, display_name text, avatar text)
language sql
stable
security definer
set search_path = ''
as $$
  select u.id, coalesce(p.display_name, ''), coalesce(p.avatar, '🙂')
  from auth.users u
  left join public.profiles p on p.id = u.id
  where u.id = any(coalesce(p_ids, '{}'::uuid[]))
  order by u.id
  limit 100;
$$;

revoke all on function public.get_public_profile(uuid) from public;
revoke all on function public.get_public_profiles(uuid[]) from public;
grant execute on function public.get_public_profile(uuid) to anon, authenticated;
grant execute on function public.get_public_profiles(uuid[]) to anon, authenticated;

-- 6. Внутренний помощник нельзя вызывать через PostgREST
revoke execute on function public.rls_auto_enable() from public, anon, authenticated;
grant execute on function public.rls_auto_enable() to postgres;
revoke all on all functions in schema private from public, anon, authenticated;
```

Изображения (`posts.image_path`, `attach_post_image`, `clear_post_image`,
bucket `post-images` и его RLS) уже были созданы ранее и в hosted-проекте
присутствуют.

</details>

## Настройки Supabase Dashboard

Эти параметры уже выставлены в hosted-проекте:

| Раздел | Параметр | Значение |
| ------ | -------- | -------- |
| Authentication → Sign In / Providers | Confirm email | включено |
| Authentication → Sign In / Providers → Email | Minimum password length | 8 |
| Authentication → Sign In / Providers → Email | Password requirements | Letters and digits |
| Authentication → URL Configuration | Site URL | `http://localhost:5173` (или прод-адрес фронтенда) |
| Authentication → URL Configuration | Redirect URLs | `http://localhost:5173/**` (и прод-адрес) |
| Authentication → Rate Limits | лимиты Auth | штатные значения Supabase |

Если фронтенд развёрнут не на `localhost:5173`, добавьте его точный origin в
Site URL / Redirect URLs и в `CORS_ORIGIN` сервера. Защита от утёкших паролей
(HaveIBeenPwned) на тарифе Free недоступна; включайте её при переходе на Pro.
CAPTCHA требует ключи hCaptcha/Turnstile и может быть добавлена в том же
разделе.

## Деплой на Render

### Go API (Web Service)

- Root Directory: `server`;
- Build Command: `go build -o server ./cmd/server`;
- Start Command: `./server`;
- Environment Variables:
  - `SUPABASE_URL=https://sdyaqhfkretqyrhdkirm.supabase.co`
  - `SUPABASE_PUBLISHABLE_KEY=sb_publishable_05zNEzklqUadp25clgH80Q_R5dbU3V-`
  - `CORS_ORIGIN=https://<адрес-фронтенда>` (точный origin без `/`);
  - `PORT` Render задаёт сам.
- Не добавляйте `service_role`, пароль БД или секретные ключи. API само
  отдаёт заголовки безопасности.

### Фронтенд (Static Site)

- Root Directory: `frontend`;
- Build Command: `npm ci && npm run build`;
- Publish Directory: `dist`;
- Environment Variables (build-time):
  - `VITE_SUPABASE_URL=https://sdyaqhfkretqyrhdkirm.supabase.co`
  - `VITE_SUPABASE_PUBLISHABLE_KEY=sb_publishable_05zNEzklqUadp25clgH80Q_R5dbU3V-`
  - `VITE_API_URL=https://<адрес-API>`;
- SPA fallback: все неизвестные пути перенаправлять на `/index.html` с кодом
  `200` (иначе `/users/:id` и `/admin/verification` дадут 404 при перезагрузке);
- Headers в Render Dashboard → Static Site → Headers (или в `render.yaml`):

```text
/*
  X-Content-Type-Options: nosniff
  X-Frame-Options: DENY
  Referrer-Policy: strict-origin-when-cross-origin
  Permissions-Policy: geolocation=(), microphone=(), camera=()
  Strict-Transport-Security: max-age=31536000; includeSubDomains
  Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://<адрес-API>; connect-src 'self' https://sdyaqhfkretqyrhdkirm.supabase.co https://<адрес-API>; font-src 'self' data:; frame-src https://open.spotify.com; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'
```

Замените `<адрес-API>` на реальный HTTPS-origin Go API. CSP запрещает
встраивание сайта в чужие iframe (`frame-ancestors 'none'`) и загрузку скриптов
с чужих доменов; `frame-src` разрешает только Spotify embed.

## Проверки

```bash
# сервер
cd server
gofmt -l .
go vet ./...
go test ./...

# фронтенд
cd frontend
npm run build
```

`go test ./...` покрывает авторизацию, владение постами, whitelist аватаров,
валидацию профиля, заявки на галочку, запрет админских действий обычному
пользователю, подтверждение email, пагинацию, изображения (перекодирование,
отказ от не-изображений, прокси, ETag/304, удаление), заголовки безопасности,
`Content-Type` и лимиты частоты. `npm run build` включает проверку типов через
`vue-tsc`.

Быстрые проверки вручную:

```bash
curl -s http://localhost:8080/healthz
curl -s http://localhost:8080/api/posts
curl -i http://localhost:8080/api/me
# 401 unauthorized
```

Чек-лист для проверки безопасности:

- `GET /api/me` без токена и с подделанным токеном → `401`;
- неподтверждённый пользователь читает ленту, но запись → `403 email_not_confirmed`;
- `POST /api/me/verification` с `{"user_id":"..."}` → `400 invalid_request`;
- обычный пользователь на `GET /api/admin/verification-requests` → `403 forbidden`;
- `GET /rest/v1/profiles` с publishable key → `401 permission denied`;
- `GET /api/profiles/<неизвестный-uuid>` → `404`;
- недопустимый аватар → `400 invalid_request` без объяснения;
- описание длиннее 100 символов → `400 invalid_bio`;
- ссылка не на трек Spotify → `400 invalid_spotify_url`;
- редактирование или удаление чужого поста невозможно (`403`/`404`, RLS);
- загрузка SVG/текста вместо изображения → `400 invalid_image`;
- файл больше 5 МБ → `413 image_too_large`;
- повторная заявка при открытой → `409 request_exists`;
- повторное решение по заявке → `409 already_decided`;
- не-администратор не может одобрить или отклонить ни чужую, ни свою заявку.

## Ограничения

Проект учебный, поэтому часть вещей сознательно упрощена:

- изображения к постам — только JPEG, PNG и WebP; на выходе всегда JPEG или
  PNG;
- аватары — только эмодзи из whitelist;
- в профиле можно указать только один трек Spotify;
- лимиты частоты хранятся в памяти процесса API (на одном инстансе); при
  горизонтальном масштабировании нужен общий store вроде Redis;
- письма подтверждения отправляются встроенной почтой Supabase с её лимитами;
  для продакшена нужен собственный SMTP;
- защита от утёкших паролей Supabase тарифицируется как Pro;
- миграционных файлов нет: схема и SQL применяются вручную в SQL Editor.

## Переменные окружения

### `server/.env`

| Переменная | По умолчанию | Назначение |
| ---------- | ------------ | ---------- |
| `SUPABASE_URL` | — | URL проекта Supabase |
| `SUPABASE_PUBLISHABLE_KEY` | — | Публичный ключ, безопасен для клиента |
| `PORT` | `8080` | Порт Go API |
| `CORS_ORIGIN` | `http://localhost:5173` | Origin фронтенда |

### `frontend/.env`

| Переменная | По умолчанию | Назначение |
| ---------- | ------------ | ---------- |
| `VITE_SUPABASE_URL` | — | URL проекта Supabase |
| `VITE_SUPABASE_PUBLISHABLE_KEY` | — | Публичный ключ |
| `VITE_API_URL` | `http://localhost:8080` | Адрес Go API |

## Если что-то не запускается

- **`401` после входа** — сессия истекла, выйдите и войдите снова.
- **`403 email_not_confirmed`** — подтвердите email по ссылке из письма или
  попросите владельца подтвердить пользователя в Authentication → Users.
- **Письмо подтверждения не пришло** — проверьте «Спам»; встроенная почта
  Supabase имеет строгий лимит, владелец может подтвердить аккаунт вручную в
  дашборде.
- **Ошибка CORS** — `CORS_ORIGIN` на сервере должен совпадать с адресом
  фронтенда (например, `http://localhost:5173`).
- **Порт занят** — остановите старый процесс на `8080` или `5173`.
- **Нет пункта «Заявки»** — пользователю не выдана роль администратора или
  страница не обновлена после SQL-запроса.
- **Пустая лента** — в проекте ещё нет постов; создайте первый через профиль.
- **Не отображается фото** — проверьте `VITE_API_URL`: URL изображения
  строится от адреса Go API, а не от адреса фронтенда.

## Документация

- [`openapi.json`](./openapi.json) — спецификация API;
- [`server/README.md`](./server/README.md) — эндпоинты, валидация, изображения, тесты;
- [`frontend/README.md`](./frontend/README.md) — маршруты и компоненты.
