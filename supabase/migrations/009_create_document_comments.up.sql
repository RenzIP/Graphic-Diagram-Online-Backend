-- Document discussion room: general diagram chat + node-anchored threads.
create table if not exists document_comments (
	id uuid primary key,
	document_id uuid not null references documents(id) on delete cascade,
	parent_id uuid references document_comments(id) on delete cascade,
	node_id text,
	author_id uuid not null references user_profiles(id) on delete cascade,
	body text not null,
	mentions jsonb not null default '[]'::jsonb,
	resolved boolean not null default false,
	created_at timestamptz not null default now(),
	updated_at timestamptz not null default now()
);

create index if not exists idx_document_comments_document_id on document_comments(document_id);
create index if not exists idx_document_comments_parent_id on document_comments(parent_id);
create index if not exists idx_document_comments_author_id on document_comments(author_id);
