-- Posts: public feed, owner-only writes.
--
-- Security model:
--   * SELECT is public (the home feed is visible to guests).
--   * INSERT/UPDATE/DELETE require an authenticated user.
--   * author_id is always taken from auth.uid() by a trigger, so a client
--     cannot publish on behalf of another user even if it sends its own value.
--   * UPDATE/DELETE policies additionally require author_id = auth.uid().

create table if not exists public.posts (
  id uuid primary key default gen_random_uuid(),
  author_id uuid not null references auth.users (id) on delete cascade,
  author_name text not null,
  content text not null,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint posts_content_length_check
    check (char_length(btrim(content)) between 1 and 2000)
);

-- Feed: newest first. Profile: own posts, newest first.
create index if not exists posts_created_at_idx
  on public.posts (created_at desc, id desc);

create index if not exists posts_author_created_at_idx
  on public.posts (author_id, created_at desc);

-- Keep the author and timestamps server-controlled and trim the content.
create schema if not exists private;

revoke all on schema private from public;
grant usage on schema private to authenticated;

create or replace function private.prepare_post()
returns trigger
language plpgsql
security invoker
set search_path = ''
as $$
declare
  v_email text;
begin
  if auth.uid() is null then
    raise exception 'Authentication required' using errcode = '42501';
  end if;

  new.author_id := auth.uid();
  new.content := btrim(new.content);

  -- Display name only. It is never used for authorization.
  v_email := coalesce(auth.jwt() ->> 'email', '');
  new.author_name := coalesce(
    nullif(btrim(split_part(v_email, '@', 1)), ''),
    'Пользователь'
  );

  if tg_op = 'INSERT' then
    new.created_at := now();
  else
    -- Immutable fields on update.
    new.id := old.id;
    new.created_at := old.created_at;
  end if;

  new.updated_at := now();

  return new;
end;
$$;

revoke all on function private.prepare_post() from public;
grant execute on function private.prepare_post() to authenticated;

drop trigger if exists posts_prepare on public.posts;
create trigger posts_prepare
before insert or update on public.posts
for each row
execute function private.prepare_post();

alter table public.posts enable row level security;
alter table public.posts force row level security;

revoke all on table public.posts from anon, authenticated;
grant select on table public.posts to anon, authenticated;
grant insert, update, delete on table public.posts to authenticated;

drop policy if exists "Posts are readable by everyone" on public.posts;
create policy "Posts are readable by everyone"
on public.posts
for select
to anon, authenticated
using (true);

drop policy if exists "Users can create their own posts" on public.posts;
create policy "Users can create their own posts"
on public.posts
for insert
to authenticated
with check ((select auth.uid()) = author_id);

drop policy if exists "Users can update their own posts" on public.posts;
create policy "Users can update their own posts"
on public.posts
for update
to authenticated
using ((select auth.uid()) = author_id)
with check ((select auth.uid()) = author_id);

drop policy if exists "Users can delete their own posts" on public.posts;
create policy "Users can delete their own posts"
on public.posts
for delete
to authenticated
using ((select auth.uid()) = author_id);

-- Ask PostgREST to refresh its schema cache.
notify pgrst, 'reload schema';
