package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/slashobserve/slashobserve/internal/logattrs"
)

const AppRole = "slashobserve_app"

const enforcementProbeTable = "saved_prompts"

const (
	duplicateObjectCode = "42710"
	internalErrorCode   = "XX000"
)

type scopeSQL struct {
	statement string
	read      string
}

var (
	asLogin = scopeSQL{
		statement: "SELECT set_config('slashobserve.workspace_id', $1, true)",
		read:      "SELECT set_config('slashobserve.workspace_id', $1, true), set_config('statement_timeout', $2, true)",
	}
	asApp = scopeSQL{
		statement: "SELECT set_config('role', '" + AppRole + "', true), set_config('slashobserve.workspace_id', $1, true)",
		read:      "SELECT set_config('role', '" + AppRole + "', true), set_config('slashobserve.workspace_id', $1, true), set_config('statement_timeout', $2, true)",
	}
)

func (d *DB) scope() scopeSQL {
	if d.appRoleReady.Load() {
		return asApp
	}
	return asLogin
}

type AppRoleError struct {
	Step string
	Err  error
}

func (e *AppRoleError) Error() string { return fmt.Sprintf("%s: %v", e.Step, e.Err) }

func (e *AppRoleError) Unwrap() error { return e.Err }

func step(name string, err error) error {
	if err == nil {
		return nil
	}
	return &AppRoleError{Step: name, Err: err}
}

func (d *DB) EnsureAppRole(ctx context.Context) error {
	return d.withMigrationLock(ctx, func() error { return d.ensureAppRole(ctx) })
}

func (d *DB) ensureAppRoleOrWarn(ctx context.Context) {
	err := d.ensureAppRole(ctx)
	var failed *AppRoleError
	if errors.As(err, &failed) {
		d.logger.WarnContext(ctx, "row security is not enforced: the app role is unavailable",
			logattrs.Failure("app_role_unavailable", err, slog.String("role", AppRole), slog.String("step", failed.Step))...)
	}
}

func (d *DB) ensureAppRole(ctx context.Context) error {
	d.appRoleReady.Store(false)
	err := d.grantAppRole(ctx)
	if raced(err) {
		err = d.grantAppRole(ctx)
	}
	if err != nil {
		return err
	}
	d.appRoleReady.Store(true)
	return nil
}

// The databases of one cluster share its roles but not their advisory locks, so another database's start can create the role or a membership between our check and our statement.
func raced(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == duplicateObjectCode || pgErr.Code == uniqueViolationCode || pgErr.Code == internalErrorCode)
}

func (d *DB) grantAppRole(ctx context.Context) error {
	var exists bool
	if err := d.direct.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", AppRole).Scan(&exists); err != nil {
		return step("look_up", err)
	}
	if !exists {
		if _, err := d.direct.Exec(ctx, "CREATE ROLE "+AppRole+" NOLOGIN"); err != nil {
			return step("create", err)
		}
	}
	if err := d.letPoolAssumeAppRole(ctx); err != nil {
		return err
	}
	return d.grantAppPrivileges(ctx)
}

func (d *DB) letPoolAssumeAppRole(ctx context.Context) error {
	if d.poolAssumesAppRole(ctx) == nil {
		return nil
	}
	var login string
	if err := d.pool.QueryRow(ctx, "SELECT current_user").Scan(&login); err != nil {
		return step("name_login", err)
	}
	if _, err := d.direct.Exec(ctx, "GRANT "+AppRole+" TO "+pgx.Identifier{login}.Sanitize()); err != nil {
		return step("grant_membership", err)
	}
	return step("assume", d.poolAssumesAppRole(ctx))
}

func (d *DB) poolAssumesAppRole(ctx context.Context) error {
	_, err := d.pool.Exec(ctx, "SELECT set_config('role', $1, true)", AppRole)
	return err
}

const ungrantedRelations = `
SELECT c.oid::regclass::text, c.relkind = 'S'
FROM pg_class c
WHERE c.relnamespace = current_schema()::regnamespace
  AND c.relkind IN ('r', 'p', 'v', 'm', 'f', 'S')
  AND NOT c.relispartition
  AND CASE WHEN c.relkind = 'S'
        THEN NOT (has_sequence_privilege($1::name, c.oid, 'USAGE') AND has_sequence_privilege($1::name, c.oid, 'SELECT') AND has_sequence_privilege($1::name, c.oid, 'UPDATE'))
        ELSE NOT (has_table_privilege($1::name, c.oid, 'SELECT') AND has_table_privilege($1::name, c.oid, 'INSERT')
                  AND has_table_privilege($1::name, c.oid, 'UPDATE') AND has_table_privilege($1::name, c.oid, 'DELETE'))
      END
ORDER BY 1`

type relation struct {
	name     string
	sequence bool
}

func (d *DB) grantAppPrivileges(ctx context.Context) error {
	var schema string
	var usable bool
	if err := d.direct.QueryRow(ctx, "SELECT current_schema(), has_schema_privilege($1::name, current_schema(), 'USAGE')", AppRole).Scan(&schema, &usable); err != nil {
		return step("check_schema", err)
	}
	if !usable {
		if _, err := d.direct.Exec(ctx, "GRANT USAGE ON SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+AppRole); err != nil {
			return step("grant_schema", err)
		}
	}
	missing, err := d.ungranted(ctx)
	if err != nil {
		return step("list_relations", err)
	}
	for _, r := range missing {
		grant := "GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE " + r.name + " TO " + AppRole
		if r.sequence {
			grant = "GRANT USAGE, SELECT, UPDATE ON SEQUENCE " + r.name + " TO " + AppRole
		}
		if _, err := d.direct.Exec(ctx, grant); err != nil {
			return step("grant_privileges", err)
		}
	}
	return nil
}

func (d *DB) ungranted(ctx context.Context) ([]relation, error) {
	rows, err := d.direct.Query(ctx, ungrantedRelations, AppRole)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (relation, error) {
		var r relation
		return r, row.Scan(&r.name, &r.sequence)
	})
}

func (d *DB) UngrantedRelations(ctx context.Context) ([]string, error) {
	missing, err := d.ungranted(ctx)
	names := make([]string, len(missing))
	for i, r := range missing {
		names[i] = r.name
	}
	return names, err
}

func (d *DB) RowSecurityEnforced(ctx context.Context) (bool, error) {
	var active bool
	err := scopedPool{d: d}.QueryRow(ctx, "SELECT row_security_active($1::text)", enforcementProbeTable).Scan(&active)
	return active, err
}
