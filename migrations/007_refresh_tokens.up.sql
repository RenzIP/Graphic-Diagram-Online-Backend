-- F-02: server-side session revocation + refresh token rotation
alter table user_profiles add column if not exists token_version integer not null default 0;

create table if not exists refresh_tokens (
	id uuid primary key,
	user_id uuid not null references user_profiles(id) on delete cascade,
	token_hash text not null unique,
	expires_at timestamptz not null,
	revoked_at timestamptz,
	created_at timestamptz not null default now()
);

create index if not exists idx_refresh_tokens_user_id on refresh_tokens(user_id);
create index if not exists idx_refresh_tokens_expires_at on refresh_tokens(expires_at);
