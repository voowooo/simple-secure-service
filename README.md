# Simple Secure Service

Учебный проект: Vue 3 + Supabase + Go API.

- `frontend/` — SPA на Vue 3, Vite и Tailwind CSS.
- `server/` — HTTP API на Go: проверка токена, посты, аватар, профиль.
- `supabase/migrations/` — схема БД, RLS-политики и триггеры.
- `openapi.json` — спецификация HTTP API (OpenAPI 3.0.3).

## Быстрый запуск

### 1. База данных

Примените миграции из `supabase/migrations/` по порядку через SQL Editor
Supabase или `supabase db push`.

### 2. Go API

```bash
cd server
cp .env.example .env
# укажите SUPABASE_URL и SUPABASE_PUBLISHABLE_KEY
set -a && source .env && set +a
go run ./cmd/server
```

Сервер слушает `http://localhost:8080`. Подробности — в `server/README.md`.

### 3. Фронтенд

```bash
cd frontend
cp .env.example .env
# укажите VITE_SUPABASE_URL, VITE_SUPABASE_PUBLISHABLE_KEY и VITE_API_URL
npm install
npm run dev
```

Приложение откроется на `http://localhost:5173`.

## Безопасность

- Access token проверяется Go-сервером через Supabase Auth на каждом защищённом
  запросе.
- Запросы к базе идут с токеном пользователя, поэтому RLS остаётся последней
  линией защиты.
- `author_id` и `author_name` устанавливаются на сервере/в БД, клиент не может
  их подменить.
- Аватар принимается только из серверного whitelist эмодзи; отказ не раскрывает
  причину.
- Описание профиля ограничено 100 символами, а ссылка проверяется на сервере и
  должна вести на один трек Spotify.
- Пользователь может подать заявку на галочку. Роли администраторов хранятся в
  `private.user_roles` без доступа через API; одобрить или отклонить заявку
  может только администратор, проверенный и в Go API, и в функции БД.
- В браузере и в конфигурации сервера нет `service_role` и пароля БД.
