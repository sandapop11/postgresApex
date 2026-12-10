package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"apx/internal/auth"
	"apx/internal/db/testdb"
	"apx/internal/runtime"
	"apx/internal/workspace"
)

type fixture struct {
	tdb *testdb.DB
	ws  workspace.Workspace
	svc *auth.Service
}

func setup(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	tdb := testdb.New(t)
	ws, err := workspace.Create(ctx, tdb.Admin, testdb.WorkspaceName(), testdb.WorkspaceSecret)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{tdb: tdb, ws: ws, svc: auth.NewService(tdb.Gateway, tdb.WS)}
}

// addUser creates a user with an argon2 password in a group holding perms.
func (f *fixture) addUser(t *testing.T, name, password string, active bool, perms ...string) int64 {
	t.Helper()
	ctx := context.Background()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	var uid, gid int64
	if err := f.tdb.Admin.QueryRow(ctx,
		"insert into apx.app_user(workspace_id, username, password_hash, active) values ($1, $2, $3, $4) returning id",
		f.ws.ID, name, hash, active).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if err := f.tdb.Admin.QueryRow(ctx,
		"insert into apx.user_group(workspace_id, name) values ($1, $2) returning id",
		f.ws.ID, name+"_grp").Scan(&gid); err != nil {
		t.Fatal(err)
	}
	f.exec(t, "insert into apx.group_member(group_id, user_id) values ($1, $2)", gid, uid)
	for _, p := range perms {
		f.exec(t, "insert into apx.group_permission(group_id, permission_key) values ($1, $2)", gid, p)
	}
	return uid
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.tdb.Admin.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

var lan = netip.MustParseAddr("192.168.1.5")

func TestLoginAndPermissions(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.addUser(t, "Alice", "pw", true, "Order_View")
	f.addUser(t, "bob", "pw", false)

	token, s, err := f.svc.Login(ctx, f.ws.Name, "alice", "pw", lan, http.Header{})
	if err != nil {
		t.Fatal(err)
	}
	if token == "" || s.Username != "Alice" || s.Schema != f.ws.Schema || s.Workspace != f.ws.Name {
		t.Fatalf("session %+v", s)
	}

	got, err := f.svc.Lookup(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Permissions["Order_View"] {
		t.Fatalf("permissions %v", got.Permissions)
	}
	if auth.Allowed(got.Permissions, "!Order_View") || !auth.Allowed(got.Permissions, "") ||
		auth.Allowed(got.Permissions, "Order_Edit") || !auth.Allowed(got.Permissions, "!Order_Edit") {
		t.Fatal("Allowed semantics wrong")
	}

	if _, _, err := f.svc.Login(ctx, f.ws.Name, "alice", "nope", lan, nil); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, _, err := f.svc.Login(ctx, f.ws.Name, "bob", "pw", lan, nil); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("inactive user: %v", err)
	}
	if _, _, err := f.svc.Login(ctx, f.ws.Name, "nobody", "pw", lan, nil); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("unknown user: %v", err)
	}

	if err := f.svc.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Lookup(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("after logout: %v", err)
	}
}

func TestLegacyHashMigrates(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.exec(t, "create function "+f.ws.Schema+".legacy_ok(u text, p text, h text) returns boolean language sql as $$ select h = md5(u || p) $$")
	f.exec(t, "alter function "+f.ws.Schema+".legacy_ok(text, text, text) owner to "+f.ws.Schema)
	f.exec(t, "update apx.workspace set legacy_verify_fn = 'legacy_ok' where id = $1", f.ws.ID)
	f.exec(t, "insert into apx.app_user(workspace_id, username, legacy_hash) values ($1, 'carol', md5('carol' || 'old'))", f.ws.ID)

	if _, _, err := f.svc.Login(ctx, f.ws.Name, "carol", "bad", lan, nil); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("bad legacy password: %v", err)
	}
	if _, _, err := f.svc.Login(ctx, f.ws.Name, "carol", "old", lan, nil); err != nil {
		t.Fatalf("legacy login: %v", err)
	}
	var hash, legacy *string
	if err := f.tdb.Admin.QueryRow(ctx,
		"select password_hash, legacy_hash from apx.app_user where username = 'carol'").Scan(&hash, &legacy); err != nil {
		t.Fatal(err)
	}
	if hash == nil || legacy != nil {
		t.Fatalf("not rehashed: hash=%v legacy=%v", hash, legacy)
	}
	// Legacy function gone: second login must use argon2.
	f.exec(t, "update apx.workspace set legacy_verify_fn = null where id = $1", f.ws.ID)
	if _, _, err := f.svc.Login(ctx, f.ws.Name, "carol", "old", lan, nil); err != nil {
		t.Fatalf("argon2 login after migration: %v", err)
	}
}

func TestLoginHookRejects(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.addUser(t, "dave", "pw", true)
	f.exec(t, `create function `+f.ws.Schema+`.lan_only(p_user text, p_ip inet, p_headers jsonb) returns jsonb
		language sql as $$
		select case when p_ip << '192.168.0.0/16'
		  then jsonb_build_object('allow', true, 'app_items', jsonb_build_object('G_STORE', 'KTM'))
		  else jsonb_build_object('allow', false, 'message', 'LAN only') end $$`)
	f.exec(t, "alter function "+f.ws.Schema+".lan_only(text, inet, jsonb) owner to "+f.ws.Schema)
	f.exec(t, "update apx.workspace set login_hook = 'lan_only' where id = $1", f.ws.ID)

	_, _, err := f.svc.Login(ctx, f.ws.Name, "dave", "pw", netip.MustParseAddr("10.0.0.1"), nil)
	var rej auth.ErrRejected
	if !errors.As(err, &rej) || rej.Message != "LAN only" {
		t.Fatalf("want ErrRejected{LAN only}, got %v", err)
	}

	token, _, err := f.svc.Login(ctx, f.ws.Name, "dave", "pw", lan, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.svc.Lookup(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if s.AppItems["G_STORE"] != "KTM" {
		t.Fatalf("app items %v", s.AppItems)
	}
}

func TestSessionExpiry(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.addUser(t, "erin", "pw", true)

	token, _, err := f.svc.Login(ctx, f.ws.Name, "erin", "pw", lan, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, "update apx.session set last_seen = now() - interval '3 hours'")
	if _, err := f.svc.Lookup(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("idle session: %v", err)
	}

	token, _, _ = f.svc.Login(ctx, f.ws.Name, "erin", "pw", lan, nil)
	f.exec(t, "update apx.session set created_at = now() - interval '13 hours'")
	if _, err := f.svc.Lookup(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("absolute timeout: %v", err)
	}
}

// I5: repeated failures for one account are throttled (ErrTooManyAttempts,
// HTTP 429) before any password hashing, even with the right password.
func TestLoginThrottled(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.addUser(t, "zed", "pw", true)
	f.svc.Throttle = auth.NewThrottle(time.Minute, 100, 3)
	for range 3 {
		if _, _, err := f.svc.Login(ctx, f.ws.Name, "zed", "bad", lan, nil); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("bad password: %v", err)
		}
	}
	if _, _, err := f.svc.Login(ctx, f.ws.Name, "ZED", "pw", lan, nil); !errors.Is(err, auth.ErrTooManyAttempts) {
		t.Fatalf("4th attempt: want ErrTooManyAttempts, got %v", err)
	}
	if status, _, _ := runtime.UserError(auth.ErrTooManyAttempts, false); status != http.StatusTooManyRequests {
		t.Fatalf("status %d", status)
	}
}

// Minor: an inactive user is rejected before a legacy hash is verified or
// rehashed.
func TestInactiveLegacyUserNotRehashed(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.exec(t, "create function "+f.ws.Schema+".legacy_ok(u text, p text, h text) returns boolean language sql as $$ select h = md5(u || p) $$")
	f.exec(t, "alter function "+f.ws.Schema+".legacy_ok(text, text, text) owner to "+f.ws.Schema)
	f.exec(t, "update apx.workspace set legacy_verify_fn = 'legacy_ok' where id = $1", f.ws.ID)
	f.exec(t, "insert into apx.app_user(workspace_id, username, legacy_hash, active) values ($1, 'gone', md5('gone' || 'old'), false)", f.ws.ID)
	if _, _, err := f.svc.Login(ctx, f.ws.Name, "gone", "old", lan, nil); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("inactive legacy login: %v", err)
	}
	var hash, legacy *string
	if err := f.tdb.Admin.QueryRow(ctx, "select password_hash, legacy_hash from apx.app_user where username = 'gone'").
		Scan(&hash, &legacy); err != nil {
		t.Fatal(err)
	}
	if hash != nil || legacy == nil {
		t.Fatalf("inactive user rehashed: hash=%v legacy=%v", hash, legacy)
	}
}

// Minor: the login hook never sees Cookie / Authorization headers.
func TestLoginHookHeadersStripped(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	f.addUser(t, "hal", "pw", true)
	f.exec(t, `create function `+f.ws.Schema+`.echo_headers(p_user text, p_ip inet, p_headers jsonb) returns jsonb
		language sql as $$ select jsonb_build_object('allow', true, 'app_items', jsonb_build_object(
			'H', (select string_agg(k, ',' order by k) from jsonb_object_keys(p_headers) k))) $$`)
	f.exec(t, "alter function "+f.ws.Schema+".echo_headers(text, inet, jsonb) owner to "+f.ws.Schema)
	f.exec(t, "update apx.workspace set login_hook = 'echo_headers' where id = $1", f.ws.ID)
	h := http.Header{}
	h.Set("Cookie", "apx_session=secret")
	h.Set("Authorization", "Basic eDp5")
	h.Set("Proxy-Authorization", "Basic eDp5")
	h.Set("User-Agent", "test")
	_, s, err := f.svc.Login(ctx, f.ws.Name, "hal", "pw", lan, h)
	if err != nil {
		t.Fatal(err)
	}
	if s.AppItems["H"] != "user-agent" {
		t.Fatalf("hook saw headers %q", s.AppItems["H"])
	}
}
