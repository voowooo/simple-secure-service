-- Verification badges: one request per user, decisions only by administrators.
--
-- Security model:
--   * Administrator roles live in private.user_roles. The table has RLS
--     enabled, no policies and no grants, so it is unreachable through the
--     API. Administrators are added manually with SQL by the database owner.
--   * A user can insert only their own request. A trigger overwrites user_id
--     from auth.uid(), forces status = 'pending' and clears decision fields,
--     so a forged user_id or status is never stored.
--   * Users cannot update requests at all. Approving or rejecting goes through
--     public.decide_verification_request(), which independently checks that
--     the caller is an administrator.
--   * public.verified_users is read-only for everyone. Only the decision
--     function can write to it.

create schema if not exists private;
revoke all on schema private from public;

create table if not exists private.user_roles (
  user_id uuid primary key references auth.users (id) on delete cascade,
  role text not null,
  created_at timestamptz not null default now(),
  constraint user_roles_role_check check (role = 'admin')
);

alter table private.user_roles enable row level security;
alter table private.user_roles force row level security;
revoke all on table private.user_roles from public, anon, authenticated;

-- Returns whether the calling user is an administrator. It only reveals the
-- caller's own role and is the single source of truth used by RLS policies.
create or replace function public.is_admin()
returns boolean
language sql
stable
security definer
set search_path = ''
as $$
  select exists (
    select 1
    from private.user_roles
    where user_id = (select auth.uid())
      and role = 'admin'
  );
$$;

revoke all on function public.is_admin() from public;
revoke execute on function public.is_admin() from anon;
grant execute on function public.is_admin() to authenticated;

create table if not exists public.verified_users (
  user_id uuid primary key references auth.users (id) on delete cascade,
  verified_at timestamptz not null default now(),
  verified_by uuid references auth.users (id) on delete set null
);

alter table public.verified_users enable row level security;
alter table public.verified_users force row level security;

revoke all on table public.verified_users from anon, authenticated;
grant select on table public.verified_users to anon, authenticated;

drop policy if exists "Verified badges are readable by everyone" on public.verified_users;
create policy "Verified badges are readable by everyone"
on public.verified_users
for select
to anon, authenticated
using (true);

create table if not exists public.verification_requests (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references auth.users (id) on delete cascade,
  status text not null default 'pending',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  decided_at timestamptz,
  decided_by uuid references auth.users (id) on delete set null,
  constraint verification_requests_status_check check (
    status in ('pending', 'approved', 'rejected')
  ),
  constraint verification_requests_decision_check check (
    (status = 'pending' and decided_at is null and decided_by is null)
    or (status in ('approved', 'rejected') and decided_at is not null and decided_by is not null)
  )
);

-- Only one open request per user. A rejected user may apply again.
create unique index if not exists verification_requests_one_pending_idx
  on public.verification_requests (user_id)
  where status = 'pending';

create index if not exists verification_requests_status_created_at_idx
  on public.verification_requests (status, created_at asc);

create or replace function private.prepare_verification_request()
returns trigger
language plpgsql
security invoker
set search_path = ''
as $$
begin
  if tg_op = 'INSERT' then
    if auth.uid() is null then
      raise exception 'Authentication required' using errcode = '42501';
    end if;

    -- The caller can never choose whose request this is or its status.
    new.user_id := auth.uid();
    new.status := 'pending';
    new.decided_at := null;
    new.decided_by := null;
    new.created_at := now();
  else
    -- Decisions may only change status/decision fields.
    new.id := old.id;
    new.user_id := old.user_id;
    new.created_at := old.created_at;
  end if;

  new.updated_at := now();

  return new;
end;
$$;

revoke all on function private.prepare_verification_request() from public;
grant execute on function private.prepare_verification_request() to authenticated;

drop trigger if exists verification_requests_prepare on public.verification_requests;
create trigger verification_requests_prepare
before insert or update on public.verification_requests
for each row
execute function private.prepare_verification_request();

alter table public.verification_requests enable row level security;
alter table public.verification_requests force row level security;

revoke all on table public.verification_requests from anon, authenticated;
grant select, insert, delete on table public.verification_requests to authenticated;

drop policy if exists "Users read their own verification requests" on public.verification_requests;
create policy "Users read their own verification requests"
on public.verification_requests
for select
to authenticated
using (
  (select auth.uid()) = user_id
  or (select public.is_admin())
);

drop policy if exists "Users submit their own verification request" on public.verification_requests;
create policy "Users submit their own verification request"
on public.verification_requests
for insert
to authenticated
with check (
  (select auth.uid()) = user_id
  and status = 'pending'
  and decided_at is null
  and decided_by is null
  and not exists (
    select 1
    from public.verified_users
    where user_id = (select auth.uid())
  )
);

drop policy if exists "Users withdraw their own pending request" on public.verification_requests;
create policy "Users withdraw their own pending request"
on public.verification_requests
for delete
to authenticated
using (
  (select auth.uid()) = user_id
  and status = 'pending'
);

-- The only way to approve or reject a request. Both the server and this
-- function check the administrator role; the function check is the final one.
create or replace function public.decide_verification_request(
  request_id uuid,
  approve boolean
)
returns jsonb
language plpgsql
security definer
set search_path = ''
as $$
declare
  v_user_id uuid := auth.uid();
  v_request public.verification_requests;
begin
  if v_user_id is null then
    raise exception 'Authentication required' using errcode = '42501';
  end if;

  if not exists (
    select 1
    from private.user_roles
    where user_id = v_user_id
      and role = 'admin'
  ) then
    raise exception 'Administrator access required' using errcode = '42501';
  end if;

  select *
  into v_request
  from public.verification_requests
  where id = request_id
  for update;

  if not found then
    raise exception 'Verification request not found' using errcode = 'P0002';
  end if;

  if v_request.status <> 'pending' then
    raise exception 'Verification request already decided' using errcode = '22000';
  end if;

  update public.verification_requests
  set status = case when approve then 'approved' else 'rejected' end,
      decided_at = now(),
      decided_by = v_user_id,
      updated_at = now()
  where id = request_id
  returning * into v_request;

  if approve then
    insert into public.verified_users (user_id, verified_at, verified_by)
    values (v_request.user_id, now(), v_user_id)
    on conflict (user_id) do update
      set verified_at = excluded.verified_at,
          verified_by = excluded.verified_by;
  end if;

  return to_jsonb(v_request);
end;
$$;

revoke all on function public.decide_verification_request(uuid, boolean) from public;
revoke execute on function public.decide_verification_request(uuid, boolean) from anon;
grant execute on function public.decide_verification_request(uuid, boolean) to authenticated;

notify pgrst, 'reload schema';
