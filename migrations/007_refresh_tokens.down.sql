drop table if exists refresh_tokens cascade;
alter table user_profiles drop column if exists token_version;
