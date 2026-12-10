package folders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/workspacesettings"
)

const ProvisioningPrincipalID = "6f1e0c52-7072-4f76-8973-696f6e696e67"

type starterImport struct {
	FolderID   string    `json:"folder_id"`
	ImportedAt time.Time `json:"imported_at"`
}

func StarterImported(ctx context.Context, q *dbsqlc.Queries) (folder pgtype.UUID, imported bool, err error) {
	raw, err := q.GetStarterImport(ctx, workspacesettings.StarterImportKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, false, nil
	}
	if err != nil {
		return pgtype.UUID{}, false, fmt.Errorf("read the starter import: %w", err)
	}
	var stored starterImport
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return pgtype.UUID{}, false, fmt.Errorf("decode the starter import: %w", err)
	}
	folder, err = db.ParseUUID(stored.FolderID)
	if err != nil {
		return pgtype.UUID{}, false, fmt.Errorf("decode the starter import: %w", err)
	}
	return folder, true, nil
}

func RecordStarterImport(ctx context.Context, q *dbsqlc.Queries, folder pgtype.UUID, at time.Time) error {
	raw, err := json.Marshal(starterImport{FolderID: folder.String(), ImportedAt: at.UTC()})
	if err != nil {
		return err
	}
	return q.SaveStarterImport(ctx, dbsqlc.SaveStarterImportParams{Key: workspacesettings.StarterImportKey, Value: string(raw)})
}
