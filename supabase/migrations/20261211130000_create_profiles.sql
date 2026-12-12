-- Emoji avatars for users.
--
-- One row per user who has customised their avatar. Users without a row use
-- the frontend fallback (the first letter of their display name).
--
-- The avatar is stored as a Unicode string (text), not as an image or a
-- separate storage object. The database enforces length and rejects
-- whitespace/control characters; emoji validation is a frontend concern.

create schema if not exists private;

revoke all on schema private from public;
grant usage on schema private to authenticated;

create table if not exists public.profiles (
  id uuid primary key references auth.users (id) on delete cascade,
  avatar text not null default '🙂',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint profiles_avatar_check check (
    avatar = btrim(avatar)
    and char_length(avatar) between 1 and 16
    and octet_length(avatar) between 1 and 64
    and avatar !~ '[[:space:][:cntrl:]]'
  )
);

create or replace function private.prepare_profile()
returns trigger
language plpgsql
security invoker
set search_path = ''
as $$
begin
  new.avatar := btrim(new.avatar);

  if tg_op = 'INSERT' then
    new.created_at := now();
  else
    new.id := old.id;
    new.created_at := old.created_at;
  end if;

  new.updated_at := now();

  return new;
end;
$$;

revoke all on function private.prepare_profile() from public;
grant execute on function private.prepare_profile() to authenticated;

drop trigger if exists profiles_prepare on public.profiles;
create trigger profiles_prepare
before insert or update on public.profiles
for each row
execute function private.prepare_profile();

alter table public.profiles enable row level security;
alter table public.profiles force row level security;

revoke all on table public.profiles from anon, authenticated;
grant select on table public.profiles to anon, authenticated;
grant insert, update on table public.profiles to authenticated;

drop policy if exists "Profiles are readable by everyone" on public.profiles;
create policy "Profiles are readable by everyone"
on public.profiles
for select
to anon, authenticated
using (true);

drop policy if exists "Users can create their own profile" on public.profiles;
create policy "Users can create their own profile"
on public.profiles
for insert
to authenticated
with check ((select auth.uid()) = id);

drop policy if exists "Users can update their own profile" on public.profiles;
create policy "Users can update their own profile"
on public.profiles
for update
to authenticated
using ((select auth.uid()) = id)
with check ((select auth.uid()) = id);

notify pgrst, 'reload schema';
