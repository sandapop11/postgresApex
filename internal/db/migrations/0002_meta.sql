-- Application metadata. Every customizable row has a stable string key
-- (static_id or name) so upgrades and customizations can match rows.

create table apx.app (
    id           int primary key,
    workspace_id bigint not null references apx.workspace(id) on delete cascade,
    alias        text not null default '',
    name         text not null default '',
    version      text not null default '',
    home_page    int not null default 1,
    auth_key     text not null default ''
);

create table apx.page (
    app_id      int not null references apx.app(id) on delete cascade,
    page_no     int not null,
    alias       text not null default '',
    title       text not null default '',
    mode        text not null default 'normal' check (mode in ('normal', 'modal')),
    parent_page int not null default 0,
    auth_key    text not null default '',
    js          text not null default '',
    css         text not null default '',
    primary key (app_id, page_no)
);

create table apx.region (
    app_id           int not null,
    page_no          int not null,
    static_id        text not null,
    seq              int not null default 0,
    type             text not null,
    title            text not null default '',
    parent_static_id text not null default '',
    col_span         int not null default 12,
    source_type      text not null default 'none' check (source_type in ('none', 'sql', 'table')),
    source           text not null default '',
    settings         jsonb not null default '{}',
    condition        jsonb,
    auth_key         text not null default '',
    primary key (app_id, page_no, static_id),
    foreign key (app_id, page_no) references apx.page on delete cascade
);

create table apx.region_column (
    app_id           int not null,
    page_no          int not null,
    region_static_id text not null,
    name             text not null,
    seq              int not null default 0,
    heading          text not null default '',
    format           text not null default '',
    hidden           boolean not null default false,
    link             jsonb,
    html_expr        text not null default '',
    escape           boolean not null default true,
    auth_key         text not null default '',
    primary key (app_id, page_no, region_static_id, name),
    foreign key (app_id, page_no, region_static_id) references apx.region on delete cascade
);

create table apx.item (
    app_id           int not null,
    page_no          int not null,
    name             text not null check (name = upper(name)),
    seq              int not null default 0,
    region_static_id text not null default '',
    type             text not null,
    label            text not null default '',
    source_type      text not null default 'none' check (source_type in ('none', 'column', 'sql', 'static')),
    source           text not null default '',
    default_value    text not null default '',
    lov_name         text not null default '',
    required         boolean not null default false,
    format           text not null default '',
    settings         jsonb not null default '{}',
    condition        jsonb,
    auth_key         text not null default '',
    primary key (app_id, page_no, name),
    foreign key (app_id, page_no) references apx.page on delete cascade
);

create table apx.button (
    app_id           int not null,
    page_no          int not null,
    static_id        text not null,
    seq              int not null default 0,
    region_static_id text not null default '',
    label            text not null default '',
    action           text not null default 'submit' check (action in ('submit', 'redirect', 'da')),
    target           jsonb,
    hot              boolean not null default false,
    condition        jsonb,
    auth_key         text not null default '',
    primary key (app_id, page_no, static_id),
    foreign key (app_id, page_no) references apx.page on delete cascade
);

create table apx.process (
    app_id          int not null,
    page_no         int not null,
    static_id       text not null,
    seq             int not null default 0,
    point           text not null check (point in ('load', 'submit', 'ajax')),
    type            text not null check (type in ('sql', 'form_fetch', 'form_dml', 'close_dialog', 'clear_state')),
    settings        jsonb not null default '{}',
    condition       jsonb,
    success_message text not null default '',
    error_message   text not null default '',
    primary key (app_id, page_no, static_id),
    foreign key (app_id, page_no) references apx.page on delete cascade
);

create table apx.validation (
    app_id     int not null,
    page_no    int not null,
    static_id  text not null,
    seq        int not null default 0,
    item_name  text not null default '',
    type       text not null check (type in ('required', 'regex', 'sql_error', 'sql_exists', 'sql_not_exists')),
    expression text not null default '',
    message    text not null default '',
    condition  jsonb,
    primary key (app_id, page_no, static_id),
    foreign key (app_id, page_no) references apx.page on delete cascade
);

create table apx.computation (
    app_id     int not null,
    page_no    int not null,
    static_id  text not null,
    seq        int not null default 0,
    item_name  text not null,
    point      text not null check (point in ('load', 'submit')),
    type       text not null check (type in ('static', 'sql')),
    expression text not null default '',
    condition  jsonb,
    primary key (app_id, page_no, static_id),
    foreign key (app_id, page_no) references apx.page on delete cascade
);

create table apx.dynamic_action (
    app_id           int not null,
    page_no          int not null,
    static_id        text not null,
    seq              int not null default 0,
    event            text not null check (event in ('load', 'change', 'click', 'dialog_closed')),
    selector         jsonb not null default '{}',
    client_condition jsonb,
    auth_key         text not null default '',
    primary key (app_id, page_no, static_id),
    foreign key (app_id, page_no) references apx.page on delete cascade
);

create table apx.da_action (
    app_id       int not null,
    page_no      int not null,
    da_static_id text not null,
    seq          int not null,
    branch       text not null default 'true' check (branch in ('true', 'false')),
    action       text not null,
    settings     jsonb not null default '{}',
    primary key (app_id, page_no, da_static_id, seq),
    foreign key (app_id, page_no, da_static_id) references apx.dynamic_action on delete cascade
);

create table apx.lov (
    app_id        int not null references apx.app(id) on delete cascade,
    name          text not null,
    type          text not null check (type in ('static', 'sql')),
    static_values jsonb not null default '[]',
    sql           text not null default '',
    primary key (app_id, name)
);

create table apx.nav_entry (
    app_id           int not null references apx.app(id) on delete cascade,
    static_id        text not null,
    parent_static_id text not null default '',
    seq              int not null default 0,
    label            text not null default '',
    icon             text not null default '',
    target           jsonb,
    auth_key         text not null default '',
    primary key (app_id, static_id)
);

create table apx.app_item (
    app_id int not null references apx.app(id) on delete cascade,
    name   text not null check (name = upper(name)),
    primary key (app_id, name)
);

create table apx.print_template (
    app_id        int not null references apx.app(id) on delete cascade,
    name          text not null,
    data_sql      text not null default '',
    template_html text not null default '',
    page_size     text not null default 'A4',
    primary key (app_id, name)
);

-- Customization layer (phase 3 implements merging; tables exist from phase 1).
create table apx.customization (
    id               bigserial primary key,
    workspace_id     bigint not null references apx.workspace(id) on delete cascade,
    app_id           int not null references apx.app(id) on delete cascade,
    target_type      text not null,
    target_static_id text not null,
    op               text not null check (op in ('add', 'modify', 'hide')),
    payload          jsonb not null default '{}',
    created_by       text not null default '',
    created_at       timestamptz not null default now(),
    active           boolean not null default true
);

create table apx.schema_change (
    id           bigserial primary key,
    workspace_id bigint not null references apx.workspace(id) on delete cascade,
    ddl          text not null,
    reverse_ddl  text not null default '',
    preview      jsonb not null default '{}',
    created_by   text not null default '',
    created_at   timestamptz not null default now()
);

-- Notify the gateway's metadata cache. Row-level; Postgres collapses
-- identical notifications within one transaction.
create function apx.notify_meta_changed() returns trigger
language plpgsql as $$
declare
    r record := coalesce(new, old);
begin
    perform pg_notify('apx_meta_changed', (to_jsonb(r) ->> tg_argv[0]));
    return null;
end
$$;

do $$
declare
    t text;
begin
    foreach t in array array['page', 'region', 'region_column', 'item', 'button', 'process', 'validation',
                             'computation', 'dynamic_action', 'da_action', 'lov', 'nav_entry', 'app_item',
                             'print_template', 'customization']
    loop
        execute format('create trigger %I after insert or update or delete on apx.%I
                        for each row execute function apx.notify_meta_changed(''app_id'')', t || '_notify', t);
    end loop;
end
$$;
create trigger app_notify after insert or update or delete on apx.app
    for each row execute function apx.notify_meta_changed('id');

grant select on all tables in schema apx to apx_gateway;
