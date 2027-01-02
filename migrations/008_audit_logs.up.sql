-- F-07: persistent security audit trail
create table if not exists audit_logs (
	id uuid primary key,
	created_at timestamptz not null default now(),
	actor_id uuid references user_profiles(id) on delete set null,
	actor_role text,
	actor_label text,
	action text not null,
	object_type text,
	object_id text,
	result text not null,
	ip text,
	request_id text,
	metadata jsonb not null default '{}'::jsonb
);

create index if not exists idx_audit_logs_created_at on audit_logs(created_at desc);
create index if not exists idx_audit_logs_actor_id on audit_logs(actor_id);
create index if not exists idx_audit_logs_action on audit_logs(action);
create index if not exists idx_audit_logs_request_id on audit_logs(request_id);
