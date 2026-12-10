package runtime

import (
	"context"
	"fmt"
	"strings"

	"apx/internal/meta"

	"github.com/jackc/pgx/v5"
)

// condOK evaluates a component condition. button is the button that
// submitted the page ("" when rendering).
func (p *pageCtx) condOK(ctx context.Context, tx pgx.Tx, c *meta.Condition, button string) (bool, error) {
	if c == nil {
		return true, nil
	}
	switch c.Type {
	case "", "always":
		return true, nil
	case "button":
		return button != "" && strings.EqualFold(c.Value, button), nil
	case "item_not_null":
		v, _ := p.resolve(c.Value)
		return v != "", nil
	case "item_null":
		v, _ := p.resolve(c.Value)
		return v == "", nil
	case "item_equals":
		name, want, ok := strings.Cut(c.Value, "=")
		if !ok {
			return false, fmt.Errorf("item_equals condition %q: want NAME=value", c.Value)
		}
		v, _ := p.resolve(strings.TrimSpace(name))
		return v == want, nil
	case "sql_exists":
		v, err := p.scalar(ctx, tx, "select exists("+c.SQL+"\n)")
		return v == "t", err
	}
	return false, fmt.Errorf("unknown condition type %q", c.Type)
}
