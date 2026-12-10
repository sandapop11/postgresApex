-- apx_api: functions workspace code may call (like APEX_UTIL / v()).
create schema apx_api authorization apx_owner;

-- v(name): session context. Built-ins APP_USER, APP_ID, APP_PAGE_ID,
-- APP_SESSION; anything else is an item value from the request's apx.items.
create function apx_api.v(p_name text) returns text
language sql stable security invoker as $$
    select case upper(p_name)
        when 'APP_USER'    then nullif(current_setting('apx.user', true), '')
        when 'APP_ID'      then nullif(current_setting('apx.app_id', true), '')
        when 'APP_PAGE_ID' then nullif(current_setting('apx.page_id', true), '')
        when 'APP_SESSION' then nullif(current_setting('apx.session_id', true), '')
        else nullif(current_setting('apx.items', true), '')::jsonb ->> upper(p_name)
    end
$$;

create function apx_api.app_user() returns text
language sql stable security invoker as $$
    select apx_api.v('APP_USER')
$$;
