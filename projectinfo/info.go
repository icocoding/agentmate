// Package projectinfo stores local display metadata. It never grants access
// to projects; callers must first resolve the current workspace membership.
package projectinfo

import (
	"context"
	"database/sql"
	"errors"
)

const Schema = `CREATE TABLE IF NOT EXISTS local_project_info (
 gateway TEXT NOT NULL, device_id TEXT NOT NULL, owner TEXT NOT NULL, service TEXT NOT NULL,
 project_id TEXT NOT NULL, path TEXT NOT NULL, alias TEXT NOT NULL, description TEXT NOT NULL,
 PRIMARY KEY (gateway,device_id,owner,service,project_id,path))`

type Scope struct{ Gateway, Device, Owner, Service string }
type Key struct{ ID, Path string }
type Info struct{ Alias, Description string }

func Available(ctx context.Context, db *sql.DB) (bool, error) {
	var ok bool
	err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type='table' AND name='local_project_info')").Scan(&ok)
	return ok, err
}

func (s Scope) Read(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[Key]Info, error) {
	rows, err := db.QueryContext(ctx, `SELECT project_id,path,alias,description FROM local_project_info
 WHERE gateway=? AND device_id=? AND owner=? AND service=?`, s.Gateway, s.Device, s.Owner, s.Service)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[Key]Info{}
	for rows.Next() {
		var k Key
		var info Info
		if err := rows.Scan(&k.ID, &k.Path, &info.Alias, &info.Description); err != nil {
			return nil, err
		}
		result[k] = info
	}
	return result, rows.Err()
}

// A nil description preserves the Local Web notes on App alias changes.
func (s Scope) Save(ctx context.Context, db *sql.DB, k Key, alias string, description *string, importOnly bool) error {
	return s.save(ctx, db, k, alias, description, importOnly, false)
}

// SaveFromLocalConsole also permits an offline registered Proxy.
func (s Scope) SaveFromLocalConsole(ctx context.Context, db *sql.DB, k Key, alias, description string) error {
	return s.save(ctx, db, k, alias, &description, false, true)
}

func (s Scope) save(ctx context.Context, db *sql.DB, k Key, alias string, description *string, importOnly, localConsole bool) error {
	result, err := db.ExecContext(ctx, `INSERT INTO local_project_info(gateway,device_id,owner,service,project_id,path,alias,description)
 SELECT gateway,device_id,owner,?,?,?,?,coalesce(?,'') FROM local_proxy
 WHERE gateway=? AND device_id=? AND owner=? AND (? OR (connected=1 AND paused=0))
 ON CONFLICT(gateway,device_id,owner,service,project_id,path) DO UPDATE SET
 alias=CASE WHEN excluded.service='harness' THEN local_project_info.alias ELSE excluded.alias END,
 description=coalesce(?,local_project_info.description) WHERE NOT ?`,
		s.Service, k.ID, k.Path, alias, description, s.Gateway, s.Device, s.Owner, localConsole, description, importOnly)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || (n == 0 && !importOnly) {
		return errors.New("project account unavailable")
	}
	return nil
}
