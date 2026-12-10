package runtime

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// loadState returns a session's stored item values for one app.
func loadState(ctx context.Context, pool *pgxpool.Pool, idHash []byte, appID int) (map[string]string, error) {
	rows, err := pool.Query(ctx,
		`select item, coalesce(value, '') from apx.session_state where id_hash = $1 and app_id = $2`, idHash, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

// saveState upserts item values into a session's state for one app.
func saveState(ctx context.Context, pool *pgxpool.Pool, idHash []byte, appID int, vals map[string]string) error {
	if len(vals) == 0 {
		return nil
	}
	keys := make([]string, 0, len(vals))
	values := make([]string, 0, len(vals))
	for k, v := range vals {
		keys = append(keys, k)
		values = append(values, v)
	}
	_, err := pool.Exec(ctx, `
		insert into apx.session_state(id_hash, app_id, item, value)
		select $1, $2, k, v from unnest($3::text[], $4::text[]) as u(k, v)
		on conflict (id_hash, app_id, item) do update set value = excluded.value`,
		idHash, appID, keys, values)
	return err
}

// clearState deletes the named items from a session's state for one app.
func clearState(ctx context.Context, pool *pgxpool.Pool, idHash []byte, appID int, items []string) error {
	_, err := pool.Exec(ctx,
		`delete from apx.session_state where id_hash = $1 and app_id = $2 and item = any($3)`, idHash, appID, items)
	return err
}
