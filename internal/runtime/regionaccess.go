package runtime

import (
	"context"
	"fmt"

	"apx/internal/auth"
	"apx/internal/meta"

	"github.com/jackc/pgx/v5"
)

// RegionAccessible returns nil when the region exists on the page and is
// visible to the session user (page, region auth key and condition). Every
// other outcome, including a forbidden page, is meta.ErrNotFound so callers
// do not reveal existence.
func (e *Engine) RegionAccessible(ctx context.Context, s *auth.Session, appID, pageNo int, regionID string) error {
	notFound := fmt.Errorf("region %q: %w", regionID, meta.ErrNotFound)
	p, err := e.open(ctx, s, appID, pageNo)
	if err != nil {
		if err == ErrForbidden {
			return notFound
		}
		return err
	}
	found := false
	for i := range p.page.Regions {
		found = found || p.page.Regions[i].StaticID == regionID
	}
	if !found {
		return notFound
	}
	p.applyItems()
	return p.inTx(ctx, func(tx pgx.Tx) error {
		vis, err := p.accept(ctx, tx, nil, true)
		if err != nil {
			return err
		}
		if !vis.regions[regionID] {
			return notFound
		}
		return nil
	})
}
