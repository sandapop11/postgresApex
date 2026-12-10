-- Core framework tables: workspaces, users, permissions, sessions, session state,
-- saved grid views, files. Runs as apx_owner.

create table apx.workspace (
    id               bigserial primary key,
    name             text not null unique,
    schema_name      text not null unique,
    login_hook       text,
    legacy_verify_fn text,
    created_at       timestamptz not null default now()
);

create table apx.app_user (
    id            bigserial primary key,
    workspace_id  bigint not null references apx.workspace(id) on delete cascade,
    username      text not null,
    password_hash text,
    legacy_hash   text,
    active        boolean not null default true,
    last_login    timestamptz
);
create unique index app_user_ws_username on apx.app_user (workspace_id, lower(username));

create table apx.user_group (
    id           bigserial primary key,
    workspace_id bigint not null references apx.workspace(id) on delete cascade,
    name         text not null,
    unique (workspace_id, name)
);

create table apx.group_member (
    group_id bigint not null references apx.user_group(id) on delete cascade,
    user_id  bigint not null references apx.app_user(id) on delete cascade,
    primary key (group_id, user_id)
);

create table apx.group_permission (
    group_id       bigint not null references apx.user_group(id) on delete cascade,
    permission_key text not null,
    primary key (group_id, permission_key)
);

create table apx.session (
    id_hash      bytea primary key,
    user_id      bigint not null references apx.app_user(id) on delete cascade,
    workspace_id bigint not null references apx.workspace(id) on delete cascade,
    created_at   timestamptz not null default now(),
    last_seen    timestamptz not null default now(),
    app_items    jsonb not null default '{}'
);

create table apx.session_state (
    id_hash bytea not null references apx.session(id_hash) on delete cascade,
    app_id  int not null,
    item    text not null,
    value   text,
    primary key (id_hash, app_id, item)
);

create table apx.saved_view (
    id               bigserial primary key,
    user_id          bigint not null references apx.app_user(id) on delete cascade,
    app_id           int not null,
    page_no          int not null,
    region_static_id text not null,
    name             text not null,
    config           jsonb not null default '{}',
    unique (user_id, app_id, page_no, region_static_id, name)
);

create table apx.file (
    id           uuid primary key default gen_random_uuid(),
    workspace_id bigint not null references apx.workspace(id) on delete cascade,
    storage_key  text not null,
    filename     text not null,
    mime         text not null,
    size         bigint not null,
    created_by   text,
    created_at   timestamptz not null default now()
);

grant usage on schema apx to apx_gateway;
grant select on all tables in schema apx to apx_gateway;
grant insert, update, delete on apx.session, apx.session_state, apx.saved_view, apx.file to apx_gateway;
grant update on apx.app_user to apx_gateway;
grant usage on all sequences in schema apx to apx_gateway;
