-- Demo ERP schema (jewelry workshop orders).
--
-- Schema-agnostic: run it as the workspace role with the workspace schema
-- first on the search_path, e.g.
--   set role ws_demo; set search_path = ws_demo, apx_api;
-- so every object lands in that schema, owned by that role.
--
-- Re-runnable: existing demo objects are dropped first (their data is lost;
-- seed.sql reloads it).

drop view if exists v_order_list;
drop function if exists order_set_status(int, int, int, numeric, text);
drop table if exists order_status_log, orders, json_schema, order_status, craftsman, jewelry_type, customer cascade;

create table customer (
    id    serial primary key,
    name  text not null,
    phone text,
    city  text
);

create table jewelry_type (
    id   serial primary key,
    name text not null unique
);

create table craftsman (
    id     serial primary key,
    name   text not null,
    active boolean not null default true
);

create table order_status (
    id   int primary key,
    name text not null unique,
    seq  int not null
);

create table orders (
    id              serial primary key,
    customer_id     int not null references customer,
    jewelry_type_id int references jewelry_type,
    status_id       int not null default 1 references order_status,
    order_date      date not null default current_date,
    delivery_date   date,
    estimate_price  numeric(14,2),
    gold_karat      int check (gold_karat in (14, 18, 22, 24)),
    photo_file_id   uuid,
    stone_data      jsonb,
    remarks         text
);
create index orders_status_idx on orders (status_id);
create index orders_customer_idx on orders (customer_id);

create table order_status_log (
    id             serial primary key,
    order_id       int not null references orders on delete cascade,
    status_id      int not null references order_status,
    craftsman_id   int references craftsman,
    gold_wt_issued numeric(10,3),
    note           text,
    changed_by     text default apx_api.app_user(),
    changed_at     timestamptz not null default now()
);
create index order_status_log_order_idx on order_status_log (order_id);

-- JSON-schema documents for json_form regions (id 1: stones on an order).
create table json_schema (
    id        int primary key,
    name      text not null unique,
    schema    jsonb not null,
    ui_schema jsonb not null default '{}'
);

create view v_order_list as
select o.id,
       o.customer_id,
       c.name  as customer,
       c.phone,
       c.city,
       o.jewelry_type_id,
       t.name  as jewelry_type,
       o.status_id,
       s.name  as status,
       o.order_date,
       o.delivery_date,
       o.estimate_price,
       o.gold_karat,
       o.photo_file_id,
       o.remarks
  from orders o
  join customer c on c.id = o.customer_id
  left join jewelry_type t on t.id = o.jewelry_type_id
  join order_status s on s.id = o.status_id;

-- Moves an order to a status, logging who did it, the craftsman and the
-- gold issued. Errors raised here reach the user as page errors.
create function order_set_status(p_order_id int, p_status_id int, p_craftsman_id int,
                                 p_gold_wt numeric, p_note text) returns void
language plpgsql
set search_path from current
as $$
begin
    if p_gold_wt is null or p_gold_wt <= 0 then
        raise exception 'Gold weight must be positive';
    end if;
    if not exists (select 1 from order_status where id = p_status_id) then
        raise exception 'Unknown status';
    end if;
    update orders set status_id = p_status_id where id = p_order_id;
    if not found then
        raise exception 'Order % does not exist', p_order_id;
    end if;
    insert into order_status_log (order_id, status_id, craftsman_id, gold_wt_issued, note)
    values (p_order_id, p_status_id, p_craftsman_id, p_gold_wt, p_note);
end
$$;
