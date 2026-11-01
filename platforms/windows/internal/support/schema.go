package support

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// Review the fixed queries and run the migrated-schema matrix before extending
// this range. A future schema must not silently inherit compatibility.
const diagnosticMinRevision int64 = 92
const diagnosticMaxRevision int64 = 111

func diagnosticSchemaSupported(revision int64) bool {
	return revision >= diagnosticMinRevision && revision <= diagnosticMaxRevision
}

func diagnosticRevision(ctx context.Context, conn *pgx.Conn) (int64, error) {
	var value string
	// Multiple Alembic heads are an invalid installation, not an arbitrary choice
	// of the first compatible row.
	if err := conn.QueryRow(ctx, "SELECT CASE WHEN count(*)=1 THEN min(version_num) END FROM alembic_version").Scan(&value); err != nil {
		return 0, err
	}
	revision, err := strconv.ParseInt(value, 10, 32)
	if err != nil || revision < 0 || revision > 9999 {
		return 0, fmt.Errorf("invalid diagnostic schema revision")
	}
	return revision, nil
}
