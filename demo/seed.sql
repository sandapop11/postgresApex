-- Demo ERP data. Run after schema.sql, in the same way (workspace role,
-- workspace schema first on the search_path). Deterministic: no random(),
-- so tests and screenshots see the same rows every time.

insert into order_status (id, name, seq) values
    (1, 'Received', 10),
    (2, 'Design', 20),
    (3, 'Casting', 30),
    (4, 'Stone Setting', 40),
    (5, 'Polishing', 50),
    (6, 'Ready', 60),
    (7, 'Delivered', 70);

insert into jewelry_type (name) values
    ('Ring'), ('Necklace'), ('Bangle'), ('Earrings'), ('Pendant'), ('Chain');

insert into craftsman (name, active) values
    ('Hari Shakya', true),
    ('Krishna Tamrakar', true),
    ('Ram Bajracharya', true),
    ('Shyam Shrestha', false),
    ('Gita Maharjan', true);

insert into customer (name, phone, city)
select (array['Aarati', 'Bikash', 'Chandra', 'Deepa', 'Gopal', 'Hira', 'Ishwor', 'Jamuna', 'Kamal', 'Laxmi'])[1 + (g - 1) % 10]
       || ' ' ||
       (array['Shrestha', 'Maharjan', 'Tamang', 'Gurung', 'Karki'])[1 + ((g - 1) / 10) % 5],
       '98' || lpad((41000000 + g * 7919)::text, 8, '0'),
       (array['Kathmandu', 'Lalitpur', 'Bhaktapur', 'Pokhara', 'Biratnagar'])[1 + (g * 3) % 5]
  from generate_series(1, 50) g;

-- Stones on an order: {"stones": [{stone_type, carat, pcs}, ...]}.
insert into json_schema (id, name, schema, ui_schema) values (1, 'stones', $json$
{
  "type": "object",
  "title": "Stones",
  "properties": {
    "stones": {
      "type": "array",
      "title": "Stones",
      "items": {
        "type": "object",
        "required": ["carat"],
        "properties": {
          "stone_type": {"type": "string", "title": "Stone", "enum": ["Diamond", "Ruby", "Emerald"]},
          "carat": {"type": "number", "title": "Carat", "minimum": 0},
          "pcs": {"type": "integer", "title": "Pieces", "minimum": 1}
        }
      }
    }
  }
}
$json$, '{"stones": {"ui:options": {"orderable": false}}}');

insert into orders (customer_id, jewelry_type_id, status_id, order_date, delivery_date,
                    estimate_price, gold_karat, stone_data, remarks)
select 1 + (g * 7) % 50,
       1 + g % 6,
       1 + (g * 5) % 7,
       date '2025-04-14' + (g - 1) * 2,
       date '2025-04-14' + (g - 1) * 2 + 14 + g % 21,
       100000 + (g * 37813) % 2500000 + 0.50,
       (array[14, 18, 22, 24])[1 + g % 4],
       case when g % 3 = 0 then jsonb_build_object('stones', jsonb_build_array(
           jsonb_build_object('stone_type', (array['Diamond', 'Ruby', 'Emerald'])[1 + (g / 3) % 3],
                              'carat', round((0.1 + (g % 10) * 0.05)::numeric, 2),
                              'pcs', 1 + g % 4)))
       end,
       case when g % 5 = 0 then 'Rush order' end
  from generate_series(1, 200) g;

-- History: every order was received; orders past "Received" moved once.
insert into order_status_log (order_id, status_id, craftsman_id, gold_wt_issued, note, changed_by, changed_at)
select id, 1, null, null, 'Order received', 'admin', order_date::timestamptz + interval '10 hours'
  from orders;
insert into order_status_log (order_id, status_id, craftsman_id, gold_wt_issued, note, changed_by, changed_at)
select id, status_id, 1 + id % 3, round((2 + (id % 17) * 0.75)::numeric, 3), 'Moved to next stage', 'admin',
       order_date::timestamptz + interval '3 days'
  from orders
 where status_id > 1;
