package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	goruntime "runtime"
	"strings"
	"time"

	"apx/internal/wstx"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Session timeouts.
var (
	IdleTimeout     = 2 * time.Hour
	AbsoluteTimeout = 12 * time.Hour
)

var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrNoSession          = errors.New("no valid session")
)

// ErrRejected is returned when the workspace login hook refuses a login.
type ErrRejected struct{ Message string }

func (e ErrRejected) Error() string {
	if e.Message == "" {
		return "login rejected"
	}
	return e.Message
}

// Session is an authenticated user's session.
type Session struct {
	IDHash      []byte
	UserID      int64
	Username    string
	Workspace   string
	Schema      string
	Permissions map[string]bool
	AppItems    map[string]string
}

// Allowed reports whether perms satisfy key: "" always; "!K" when K is absent;
// otherwise K must be present. Keys are case-sensitive.
func Allowed(perms map[string]bool, key string) bool {
	if key == "" {
		return true
	}
	if strings.HasPrefix(key, "!") {
		return !perms[key[1:]]
	}
	return perms[key]
}

// Service implements login and sessions. apx.* reads and writes use the
// gateway pool; workspace hooks (legacy verify, login hook) run on the
// workspace's own pool.
type Service struct {
	pool *pgxpool.Pool
	ws   *wstx.Pools
	// Hash caps concurrent argon2 operations (default runtime.NumCPU()).
	Hash *Limiter
	// Throttle limits failed logins per client IP and per account (default
	// 50 per IP and 10 per account per 15 minutes).
	Throttle *Throttle
}

func NewService(gateway *pgxpool.Pool, ws *wstx.Pools) *Service {
	return &Service{pool: gateway, ws: ws,
		Hash:     NewLimiter(goruntime.NumCPU()),
		Throttle: NewThrottle(15*time.Minute, 50, 10)}
}

// hook function names: fn or schema.fn, lower-case identifiers only.
var fnNameRE = regexp.MustCompile(`^[a-z_][a-z0-9_]*(\.[a-z_][a-z0-9_]*)?$`)

// dummyHash keeps unknown-user logins as slow as real ones.
var dummyHash, _ = HashPassword("apx-timing-equaliser")

// Login verifies credentials, runs workspace hooks, and creates a session.
// It returns the session token for the client cookie. Failed attempts are
// throttled per client IP and per account (ErrTooManyAttempts).
func (s *Service) Login(ctx context.Context, workspace, username, password string, ip netip.Addr, headers http.Header) (string, *Session, error) {
	ipKey, account := ip.String(), strings.ToLower(workspace)+"\x00"+strings.ToLower(username)
	if s.Throttle != nil && !s.Throttle.Allow(ipKey, account) {
		return "", nil, ErrTooManyAttempts
	}
	token, sess, err := s.login(ctx, workspace, username, password, ip, headers)
	if s.Throttle != nil {
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			s.Throttle.Fail(ipKey, account)
		case err == nil:
			s.Throttle.Success(account)
		}
	}
	return token, sess, err
}

// verify checks pw against an argon2 hash under the hash limiter.
func (s *Service) verify(ctx context.Context, encoded, pw string) (ok bool, err error) {
	if lerr := s.Hash.Do(ctx, func() { ok, err = VerifyPassword(encoded, pw) }); lerr != nil {
		return false, lerr
	}
	return ok, err
}

// rejectSlowly spends one argon2 verify (timing equaliser for unknown or
// unusable accounts) and returns ErrInvalidCredentials.
func (s *Service) rejectSlowly(ctx context.Context, pw string) error {
	if _, err := s.verify(ctx, dummyHash, pw); err != nil && !errors.Is(err, errMalformedHash) {
		return err
	}
	return ErrInvalidCredentials
}

func (s *Service) login(ctx context.Context, workspace, username, password string, ip netip.Addr, headers http.Header) (string, *Session, error) {
	var (
		uid                     int64
		name, schema            string
		pwHash, legacy          *string
		active                  bool
		wsID                    int64
		loginHook, legacyVerify *string
	)
	err := s.pool.QueryRow(ctx, `
		select u.id, u.username, u.password_hash, u.legacy_hash, u.active,
		       w.id, w.schema_name, w.login_hook, w.legacy_verify_fn
		from apx.app_user u join apx.workspace w on w.id = u.workspace_id
		where w.name = $1 and lower(u.username) = lower($2)`, workspace, username).
		Scan(&uid, &name, &pwHash, &legacy, &active, &wsID, &schema, &loginHook, &legacyVerify)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, s.rejectSlowly(ctx, password)
	}
	if err != nil {
		return "", nil, err
	}
	// Inactive accounts are rejected before any verification or rehash
	// (still paying one verify, like unknown users).
	if !active {
		return "", nil, s.rejectSlowly(ctx, password)
	}
	rc := wstx.ReqCtx{Schema: schema, User: name}

	switch {
	case pwHash != nil:
		ok, err := s.verify(ctx, *pwHash, password)
		if err != nil {
			return "", nil, err
		}
		if !ok {
			return "", nil, ErrInvalidCredentials
		}
	case legacy != nil && legacyVerify != nil:
		if !fnNameRE.MatchString(*legacyVerify) {
			return "", nil, fmt.Errorf("invalid legacy_verify_fn %q", *legacyVerify)
		}
		var ok bool
		err := s.ws.InTx(ctx, rc, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "select coalesce("+*legacyVerify+"($1, $2, $3), false)",
				name, password, *legacy).Scan(&ok)
		})
		if err != nil {
			return "", nil, err
		}
		if !ok {
			return "", nil, ErrInvalidCredentials
		}
		var newHash string
		var herr error
		if err := s.Hash.Do(ctx, func() { newHash, herr = HashPassword(password) }); err != nil {
			return "", nil, err
		}
		if herr != nil {
			return "", nil, herr
		}
		if _, err := s.pool.Exec(ctx,
			"update apx.app_user set password_hash = $1, legacy_hash = null where id = $2", newHash, uid); err != nil {
			return "", nil, err
		}
	default:
		return "", nil, s.rejectSlowly(ctx, password)
	}

	appItems := map[string]string{}
	if loginHook != nil && *loginHook != "" {
		if appItems, err = s.runLoginHook(ctx, rc, *loginHook, name, ip, headers); err != nil {
			return "", nil, err
		}
	}

	token, idHash, err := newToken()
	if err != nil {
		return "", nil, err
	}
	itemsJSON, _ := json.Marshal(appItems)
	if _, err := s.pool.Exec(ctx,
		"insert into apx.session(id_hash, user_id, workspace_id, app_items) values ($1, $2, $3, $4)",
		idHash, uid, wsID, itemsJSON); err != nil {
		return "", nil, err
	}
	if _, err := s.pool.Exec(ctx, "update apx.app_user set last_login = now() where id = $1", uid); err != nil {
		return "", nil, err
	}
	perms, err := s.permissions(ctx, uid)
	if err != nil {
		return "", nil, err
	}
	return token, &Session{IDHash: idHash, UserID: uid, Username: name, Workspace: workspace, Schema: schema,
		Permissions: perms, AppItems: appItems}, nil
}

func (s *Service) runLoginHook(ctx context.Context, rc wstx.ReqCtx, fn, user string, ip netip.Addr, headers http.Header) (map[string]string, error) {
	if !fnNameRE.MatchString(fn) {
		return nil, fmt.Errorf("invalid login_hook %q", fn)
	}
	var ipArg any
	if ip.IsValid() {
		ipArg = ip.String()
	}
	hdr := map[string]string{}
	for k, v := range headers {
		k = strings.ToLower(k)
		if len(v) > 0 && !secretHeaders[k] {
			hdr[k] = v[0]
		}
	}
	hdrJSON, _ := json.Marshal(hdr)

	var raw []byte
	err := s.ws.InTx(ctx, rc, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select "+fn+"($1, $2::inet, $3::jsonb)", user, ipArg, string(hdrJSON)).Scan(&raw)
	})
	if err != nil {
		return nil, err
	}
	var res struct {
		Allow    bool           `json:"allow"`
		Message  string         `json:"message"`
		AppItems map[string]any `json:"app_items"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("login hook result: %w", err)
	}
	if !res.Allow {
		return nil, ErrRejected{Message: res.Message}
	}
	items := map[string]string{}
	for k, v := range res.AppItems {
		if v != nil {
			items[strings.ToUpper(k)] = fmt.Sprint(v)
		}
	}
	return items, nil
}

// Lookup returns the session for token, enforcing idle and absolute
// timeouts, and refreshes last_seen.
func (s *Service) Lookup(ctx context.Context, token string) (*Session, error) {
	idHash := hashToken(token)
	var (
		sess                 Session
		active, idle, tooOld bool
		appItems             map[string]string
	)
	err := s.pool.QueryRow(ctx, `
		select s.user_id, u.username, u.active, w.name, w.schema_name, s.app_items,
		       now() - s.last_seen > make_interval(secs => $2), now() - s.created_at > make_interval(secs => $3)
		from apx.session s
		join apx.app_user u on u.id = s.user_id
		join apx.workspace w on w.id = s.workspace_id
		where s.id_hash = $1`, idHash, IdleTimeout.Seconds(), AbsoluteTimeout.Seconds()).
		Scan(&sess.UserID, &sess.Username, &active, &sess.Workspace, &sess.Schema, &appItems, &idle, &tooOld)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSession
	}
	if err != nil {
		return nil, err
	}
	if !active || idle || tooOld {
		_, _ = s.pool.Exec(ctx, "delete from apx.session where id_hash = $1", idHash)
		return nil, ErrNoSession
	}
	if _, err := s.pool.Exec(ctx, "update apx.session set last_seen = now() where id_hash = $1", idHash); err != nil {
		return nil, err
	}
	sess.IDHash = idHash
	sess.AppItems = appItems
	if sess.AppItems == nil {
		sess.AppItems = map[string]string{}
	}
	if sess.Permissions, err = s.permissions(ctx, sess.UserID); err != nil {
		return nil, err
	}
	return &sess, nil
}

// Logout deletes the session (and its session state).
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, "delete from apx.session where id_hash = $1", hashToken(token))
	return err
}

func (s *Service) permissions(ctx context.Context, userID int64) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `
		select distinct gp.permission_key
		from apx.group_member gm join apx.group_permission gp on gp.group_id = gm.group_id
		where gm.user_id = $1`, userID)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	perms := make(map[string]bool, len(keys))
	for _, k := range keys {
		perms[k] = true
	}
	return perms, nil
}

func newToken() (token string, idHash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// secretHeaders never reach the workspace login hook: the session cookie and
// credentials are not the workspace's business.
var secretHeaders = map[string]bool{"cookie": true, "authorization": true, "proxy-authorization": true}
