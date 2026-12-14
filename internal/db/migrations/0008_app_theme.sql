-- Per-app look: colors, header, navigation layout and footer (app.yaml "theme:").
alter table apx.app add column theme jsonb not null default '{}';
