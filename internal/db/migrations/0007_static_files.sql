create table apx.static_file (
    id           bigserial primary key,
    workspace_id bigint not null references apx.workspace(id) on delete cascade,
    app_id       int references apx.app(id) on delete cascade,   -- null = workspace scope
    path         text not null,          -- relative, slash-separated, e.g. 'img/logo.png'
    mime         text not null,
    size         bigint not null check (size <= 20 * 1024 * 1024),
    sha256       bytea not null,
    content      bytea not null,
    updated_at   timestamptz not null default now()
);
create unique index static_file_scope_path on apx.static_file (workspace_id, coalesce(app_id, 0), path);

create function apx.notify_static_changed() returns trigger
language plpgsql as $$
declare
    r record := coalesce(new, old);
begin
    perform pg_notify('apx_static_changed', r.workspace_id::text);
    return null;
end
$$;

create trigger static_file_notify
    after insert or update or delete on apx.static_file
    for each row execute function apx.notify_static_changed();

grant select on apx.static_file to apx_gateway;

alter table apx.app
    add column css text not null default '',
    add column js text not null default '',
    add column css_files jsonb not null default '[]',
    add column js_files jsonb not null default '[]';

alter table apx.page
    add column css_files jsonb not null default '[]',
    add column js_files jsonb not null default '[]',
    add column js_onload text not null default '';
