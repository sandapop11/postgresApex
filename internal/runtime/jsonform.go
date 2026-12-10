package runtime

import (
	"context"
	"encoding/json"
	"fmt"

	"apx/internal/auth"
	"apx/internal/meta"
	"apx/internal/sqlbind"

	"github.com/jackc/pgx/v5"
)

// JSONFormSchema runs a json_form region's settings.schema_sql (columns
// schema and ui_schema, jsonb) in a workspace transaction. The region must
// be visible (unknown and invisible regions are meta.ErrNotFound, as for
// RegionData); request items may be used as binds under the accept rule but
// are not saved to session state. A missing schema_sql, a non-json_form
// region, or a schema that is NULL or not a JSON object is ErrBadRequest; a
// query returning no rows is meta.ErrNotFound. A NULL ui_schema becomes {}.
func (e *Engine) JSONFormSchema(ctx context.Context, s *auth.Session, appID, pageNo int, regionID string, items map[string]string) (schema, uiSchema json.RawMessage, err error) {
	p, err := e.open(ctx, s, appID, pageNo)
	if err != nil {
		return nil, nil, err
	}
	var region *meta.Region
	for i := range p.page.Regions {
		if p.page.Regions[i].StaticID == regionID {
			region = &p.page.Regions[i]
		}
	}
	if region == nil {
		return nil, nil, fmt.Errorf("region %q: %w", regionID, meta.ErrNotFound)
	}
	p.applyItems()
	err = p.inTx(ctx, func(tx pgx.Tx) error {
		vis, err := p.accept(ctx, tx, items, true)
		if err != nil {
			return err
		}
		if !vis.regions[regionID] {
			return fmt.Errorf("region %q: %w", regionID, meta.ErrNotFound)
		}
		src, _ := region.Settings["schema_sql"].(string)
		if region.Type != "json_form" || src == "" {
			return fmt.Errorf("%w: region %s has no schema_sql", ErrBadRequest, regionID)
		}
		sql, names, err := sqlbind.Prepare(ctx, tx, p.s.Schema, src)
		if err != nil {
			return fmt.Errorf("region %s: %w", regionID, err)
		}
		var sc, ui []byte
		err = tx.QueryRow(ctx, sql, sqlbind.Args(names, p.resolve)...).Scan(&sc, &ui)
		if err == pgx.ErrNoRows {
			return fmt.Errorf("region %q: no schema: %w", regionID, meta.ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("region %s: %w", regionID, err)
		}
		if !isJSONObject(sc) {
			return fmt.Errorf("%w: region %s: schema_sql returned no JSON object schema", ErrBadRequest, regionID)
		}
		schema, uiSchema = sc, ui
		if len(uiSchema) == 0 {
			uiSchema = json.RawMessage("{}")
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return schema, uiSchema, nil
}

func isJSONObject(b []byte) bool {
	var m map[string]json.RawMessage
	return json.Unmarshal(b, &m) == nil && m != nil
}
