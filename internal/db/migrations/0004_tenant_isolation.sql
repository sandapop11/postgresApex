-- Tenant isolation (final review C1): the gateway writes only the login
-- columns of apx.app_user (rehash of legacy passwords, last login time).
revoke update on apx.app_user from apx_gateway;
grant update (password_hash, legacy_hash, last_login) on apx.app_user to apx_gateway;
