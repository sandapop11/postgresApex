alter table apx.item
    add column col_span int not null default 0 check (col_span between 0 and 12),
    add column new_row boolean not null default false;
