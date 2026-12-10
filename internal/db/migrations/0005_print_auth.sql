-- Print templates get a permission key like pages and regions: a template
-- may show data (e.g. prices) that only some users may see.
alter table apx.print_template add column auth_key text not null default '';
