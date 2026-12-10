package runtime

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"apx/internal/auth"
	"apx/internal/meta"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type SubmitRequest struct {
	Items  map[string]string `json:"items"`
	Button string            `json:"button"`
}

type FieldError struct {
	Item    string `json:"item"`
	Message string `json:"message"`
}

type SubmitResult struct {
	OK          bool              `json:"ok"`
	Errors      []FieldError      `json:"errors,omitempty"`
	PageErrors  []string          `json:"page_errors,omitempty"`
	Items       map[string]string `json:"items"`
	Messages    []string          `json:"messages,omitempty"`
	Redirect    *meta.Nav         `json:"redirect,omitempty"`
	CloseDialog bool              `json:"close_dialog,omitempty"`
	Refresh     []string          `json:"refresh,omitempty"`
}

// errRollback ends a workspace tx whose failure is reported in the result.
var errRollback = errors.New("rollback")

// run is one submit or AJAX call on a page.
type run struct {
	p          *pageCtx
	button     string
	res        *SubmitResult
	clearPages []int
	vis        *visibility
}

// execute opens the page, starts a workspace tx, accepts the submitted
// values of items the user can see and edit (others are dropped), runs
// body, and on success saves session state. A body error that is a
// workspace exception (P0001) becomes a page error and rolls back.
func (e *Engine) execute(ctx context.Context, s *auth.Session, appID, pageNo int, items map[string]string,
	setup func(p *pageCtx) error, body func(r *run, tx pgx.Tx) error) (*SubmitResult, error) {
	p, err := e.open(ctx, s, appID, pageNo)
	if err != nil {
		return nil, err
	}
	if setup != nil {
		if err := setup(p); err != nil {
			return nil, err
		}
	}
	p.applyItems()
	r := &run{p: p, res: &SubmitResult{Items: map[string]string{}}}
	err = p.inTx(ctx, func(tx pgx.Tx) error {
		if r.vis, err = p.accept(ctx, tx, items, false); err != nil {
			return err
		}
		if err := body(r, tx); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "P0001" {
				r.res.PageErrors = append(r.res.PageErrors, pgErr.Message)
				return errRollback
			}
			return err
		}
		return nil
	})
	if errors.Is(err, errRollback) {
		r.res.OK = false
		return r.res, nil
	}
	if err != nil {
		return nil, err
	}
	r.res.OK = true
	for n, ok := range r.vis.items {
		if ok {
			r.res.Items[n] = p.vals[n]
		}
	}
	if err := r.saveState(ctx); err != nil {
		return nil, err
	}
	return r.res, nil
}

// saveState stores the page's values, then clears pages named by
// clear_state processes.
func (r *run) saveState(ctx context.Context) error {
	p := r.p
	cleared := map[string]bool{}
	var clearNames []string
	for _, no := range r.clearPages {
		if pg := p.app.Pages[no]; pg != nil {
			for _, it := range pg.Items {
				cleared[it.Name] = true
				clearNames = append(clearNames, it.Name)
			}
		}
	}
	keep := map[string]string{}
	for n, v := range p.vals {
		if !cleared[n] {
			keep[n] = v
		}
	}
	if err := saveState(ctx, p.e.Pool, p.s.IDHash, p.app.ID, keep); err != nil {
		return err
	}
	if len(clearNames) > 0 {
		return clearState(ctx, p.e.Pool, p.s.IDHash, p.app.ID, clearNames)
	}
	return nil
}

// Submit runs a page submit: computations, validations, then processes,
// in one workspace transaction. Validation or process failures roll back
// and are reported in the result.
func (e *Engine) Submit(ctx context.Context, s *auth.Session, appID, pageNo int, req SubmitRequest) (*SubmitResult, error) {
	button := strings.ToUpper(req.Button)
	return e.execute(ctx, s, appID, pageNo, req.Items, nil, func(r *run, tx pgx.Tx) error {
		p := r.p
		var target *meta.Nav
		if button != "" {
			ok := false
			for _, b := range p.page.Buttons {
				if strings.EqualFold(b.StaticID, button) && r.vis.buttons[b.StaticID] {
					ok, target, button = true, b.Target, b.StaticID
				}
			}
			if !ok {
				return fmt.Errorf("%w: unknown button %q", ErrBadRequest, req.Button)
			}
		}
		r.button = button
		if err := p.runComputations(ctx, tx, "submit", button); err != nil {
			return err
		}
		if err := r.validate(ctx, tx); err != nil {
			return err
		}
		if len(r.res.Errors) > 0 || len(r.res.PageErrors) > 0 {
			return errRollback
		}
		for _, pr := range p.page.Processes {
			if pr.Point != "submit" {
				continue
			}
			if err := r.runProcess(ctx, tx, pr); err != nil {
				return err
			}
		}
		r.res.Redirect = target
		return nil
	})
}

// RunAjax runs one point=ajax process with the submitted item values.
func (e *Engine) RunAjax(ctx context.Context, s *auth.Session, appID, pageNo int, processID string, items map[string]string) (*SubmitResult, error) {
	var proc meta.Process
	return e.execute(ctx, s, appID, pageNo, items, func(p *pageCtx) error {
		for _, pr := range p.page.Processes {
			if pr.StaticID == processID && pr.Point == "ajax" {
				proc = pr
				return nil
			}
		}
		return fmt.Errorf("process %q: %w", processID, meta.ErrNotFound)
	}, func(r *run, tx pgx.Tx) error {
		return r.runProcess(ctx, tx, proc)
	})
}

// validate checks required items and validations. Only items the user can
// see are validated.
func (r *run) validate(ctx context.Context, tx pgx.Tx) error {
	p := r.p
	fail := func(item, msg string) {
		if item == "" {
			r.res.PageErrors = append(r.res.PageErrors, msg)
		} else {
			r.res.Errors = append(r.res.Errors, FieldError{Item: item, Message: msg})
		}
	}
	for _, it := range p.page.Items {
		if r.vis.items[it.Name] && it.Required && it.Type != "display_only" && p.vals[it.Name] == "" {
			fail(it.Name, label(&it)+" is required")
		}
	}
	for _, v := range p.page.Validations {
		item := strings.ToUpper(v.ItemName)
		if item != "" && !r.vis.items[item] {
			continue
		}
		ok, err := p.condOK(ctx, tx, v.Condition, r.button)
		if err != nil {
			return fmt.Errorf("validation %s: %w", v.StaticID, err)
		}
		if !ok {
			continue
		}
		val := p.vals[item]
		msg := v.Message
		switch v.Type {
		case "required":
			if val == "" {
				if msg == "" {
					msg = label(p.items[item]) + " is required"
				}
				fail(item, msg)
			}
		case "regex":
			re, err := regexp.Compile(v.Expression)
			if err != nil {
				return fmt.Errorf("validation %s: %w", v.StaticID, err)
			}
			if val != "" && !re.MatchString(val) {
				fail(item, msg)
			}
		case "sql_error":
			out, err := p.scalar(ctx, tx, v.Expression)
			if err != nil {
				return fmt.Errorf("validation %s: %w", v.StaticID, err)
			}
			if out != "" {
				fail(item, out)
			}
		case "sql_exists", "sql_not_exists":
			out, err := p.scalar(ctx, tx, "select exists("+v.Expression+"\n)")
			if err != nil {
				return fmt.Errorf("validation %s: %w", v.StaticID, err)
			}
			if (out == "t") != (v.Type == "sql_exists") {
				fail(item, msg)
			}
		default:
			return fmt.Errorf("validation %s: unknown type %q", v.StaticID, v.Type)
		}
	}
	return nil
}

func label(it *meta.Item) string {
	if it == nil {
		return "Value"
	}
	if it.Label != "" {
		return it.Label
	}
	return it.Name
}

// runProcess runs one submit/AJAX process if its condition holds.
func (r *run) runProcess(ctx context.Context, tx pgx.Tx, pr meta.Process) error {
	p := r.p
	ok, err := p.condOK(ctx, tx, pr.Condition, r.button)
	if err != nil || !ok {
		return err
	}
	ran := true
	switch pr.Type {
	case "sql":
		err = p.runSQLProcess(ctx, tx, pr)
	case "form_fetch":
		err = p.formFetch(ctx, tx, pr)
	case "form_dml":
		ran, err = r.formDML(ctx, tx, pr)
	case "close_dialog":
		r.res.CloseDialog = true
	case "clear_state":
		r.clearPages = append(r.clearPages, ints(pr.Settings["pages"])...)
	default:
		err = fmt.Errorf("process %s: unknown type %q", pr.StaticID, pr.Type)
	}
	if err != nil {
		return err
	}
	if ran && pr.SuccessMessage != "" {
		r.res.Messages = append(r.res.Messages, pr.SuccessMessage)
	}
	return p.syncItems(ctx, tx)
}

func ints(v any) []int {
	switch v := v.(type) {
	case float64:
		return []int{int(v)}
	case int:
		return []int{v}
	case []any:
		var out []int
		for _, x := range v {
			out = append(out, ints(x)...)
		}
		return out
	}
	return nil
}

// formDML inserts, updates or deletes the form row depending on which of
// create_button / save_button / delete_button was pressed. Columns are
// the form's column items the user can see and edit; "" is NULL. An
// optional scope setting restricts the rows it may touch.
func (r *run) formDML(ctx context.Context, tx pgx.Tx, pr meta.Process) (bool, error) {
	p := r.p
	set := pr.Settings
	table, pkCol, pkItem := setting(set, "table"), setting(set, "pk_column"), strings.ToUpper(setting(set, "pk_item"))
	if table == "" || pkCol == "" || pkItem == "" {
		return false, fmt.Errorf("process %s: form_dml needs table, pk_column, pk_item", pr.StaticID)
	}
	is := func(k string) bool { return r.button != "" && strings.EqualFold(setting(set, k), r.button) }
	var cols []string
	var args []any
	for _, it := range p.formItems(table) {
		if it.Name == pkItem || !r.vis.items[it.Name] || it.Type == "display_only" {
			continue
		}
		cols = append(cols, ident(strings.ToLower(it.Source)))
		if v := p.vals[it.Name]; v != "" {
			args = append(args, v)
		} else {
			args = append(args, nil)
		}
	}
	pk := p.vals[pkItem]
	// Optional scope predicate (e.g. "store_id = :G_STORE"): rows outside it
	// are not found for update/delete; an insert landing outside it is
	// forbidden and rolls back. Scope binds take $1..$n.
	pred, scopeArgs, err := p.scopePredicate(ctx, tx, pr, table)
	if err != nil {
		return false, err
	}
	n := len(scopeArgs)
	where := func(pkParam int) string {
		w := fmt.Sprintf(" where %s = $%d", ident(pkCol), pkParam)
		if pred != "" {
			w += " and " + pred
		}
		return w
	}
	inScope := func(id string) (bool, error) {
		var ok bool
		err := tx.QueryRow(ctx, "select exists(select 1 from "+ident(table)+where(n+1)+")",
			slices.Concat(scopeArgs, []any{id})...).Scan(&ok)
		return ok, err
	}
	var tag pgconn.CommandTag
	switch {
	case is("create_button"):
		// Use the pk only when the client sent it in this request: a stale pk
		// in session state (from editing a row) must not be re-inserted.
		if pk != "" && p.submitted[pkItem] {
			cols = append(cols, ident(pkCol))
			args = append(args, pk)
		}
		sql := "insert into " + ident(table)
		if len(cols) == 0 {
			sql += " default values"
		} else {
			ph := make([]string, len(cols))
			for i := range ph {
				ph[i] = fmt.Sprintf("$%d", i+1)
			}
			sql += " (" + strings.Join(cols, ", ") + ") values (" + strings.Join(ph, ", ") + ")"
		}
		sql += " returning " + ident(pkCol) + "::text"
		var newPK string
		if err := tx.QueryRow(ctx, sql, args...).Scan(&newPK); err != nil {
			return false, fmt.Errorf("process %s: %w", pr.StaticID, err)
		}
		if pred != "" {
			ok, err := inScope(newPK)
			if err != nil {
				return false, fmt.Errorf("process %s: scope: %w", pr.StaticID, err)
			}
			if !ok {
				return false, fmt.Errorf("process %s: %w: new row is outside the form scope", pr.StaticID, ErrForbidden)
			}
		}
		p.vals[pkItem] = newPK
		return true, nil
	case is("save_button"):
		if pk == "" {
			return false, fmt.Errorf("%w: %s is empty", ErrBadRequest, pkItem)
		}
		if len(cols) == 0 {
			ok, err := inScope(pk)
			if err != nil {
				return false, fmt.Errorf("process %s: %w", pr.StaticID, err)
			}
			if !ok {
				return false, fmt.Errorf("process %s: %w: no row with %s = %s", pr.StaticID, meta.ErrNotFound, pkCol, pk)
			}
			return true, nil
		}
		sets := make([]string, len(cols))
		for i, c := range cols {
			sets[i] = fmt.Sprintf("%s = $%d", c, n+i+1)
		}
		all := slices.Concat(scopeArgs, args, []any{pk})
		tag, err = tx.Exec(ctx, "update "+ident(table)+" set "+strings.Join(sets, ", ")+where(len(all)), all...)
	case is("delete_button"):
		if pk == "" {
			return false, fmt.Errorf("%w: %s is empty", ErrBadRequest, pkItem)
		}
		tag, err = tx.Exec(ctx, "delete from "+ident(table)+where(n+1), slices.Concat(scopeArgs, []any{pk})...)
	default:
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("process %s: %w", pr.StaticID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, fmt.Errorf("process %s: %w: no row with %s = %s", pr.StaticID, meta.ErrNotFound, pkCol, pk)
	}
	return true, nil
}
