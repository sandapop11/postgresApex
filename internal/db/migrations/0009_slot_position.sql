-- Where an item or button sits in its region: '' = the body (items in the grid, buttons in the strip below),
-- or one of six slots in the bars above and below the region content.
alter table apx.item
    add column position text not null default ''
        check (position in ('', 'top_left', 'top_center', 'top_right', 'bottom_left', 'bottom_center', 'bottom_right'));
alter table apx.button
    add column position text not null default ''
        check (position in ('', 'top_left', 'top_center', 'top_right', 'bottom_left', 'bottom_center', 'bottom_right'));
