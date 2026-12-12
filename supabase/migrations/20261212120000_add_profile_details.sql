-- Public profile details: a short description and one Spotify track link.
--
-- Both fields are readable by everyone through the public profiles policy.
-- Only the owner can change them; the Go API validates values before writing,
-- and these constraints are the database-level backstop.

alter table public.profiles add column if not exists bio text not null default '';
alter table public.profiles add column if not exists spotify_track_url text;

alter table public.profiles drop constraint if exists profiles_bio_check;
alter table public.profiles add constraint profiles_bio_check check (
  bio = btrim(bio)
  and char_length(bio) <= 100
  and bio !~ '[[:cntrl:]]'
);

alter table public.profiles drop constraint if exists profiles_spotify_track_url_check;
alter table public.profiles add constraint profiles_spotify_track_url_check check (
  spotify_track_url is null
  or spotify_track_url ~ '^https://open\.spotify\.com/track/[0-9A-Za-z]{22}(\?si=[0-9A-Za-z]{1,64})?$'
);

create or replace function private.prepare_profile()
returns trigger
language plpgsql
security invoker
set search_path = ''
as $$
begin
  new.avatar := btrim(new.avatar);
  new.bio := btrim(new.bio);
  new.spotify_track_url := nullif(btrim(coalesce(new.spotify_track_url, '')), '');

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

notify pgrst, 'reload schema';
