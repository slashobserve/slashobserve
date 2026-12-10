package secretkeys

import (
	"context"
	"errors"
	"fmt"

	"github.com/slashobserve/slashobserve/internal/sealed"
)

type Unreadable struct {
	UID  string `json:"uid"`
	Kind string `json:"kind"`
}

func (u Unreadable) String() string {
	return fmt.Sprintf("%s (%s)", u.UID, u.Kind)
}

func (k *Keyring) UnreadableDatasourceSecrets(ctx context.Context) ([]Unreadable, error) {
	rows, err := k.db.Queries().ListDatasourceSecretsToCheck(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the sealed datasource secrets: %w", err)
	}
	var unreadable []Unreadable
	for _, row := range rows {
		purpose, known := sealed.DatasourcePurpose(row.Kind)
		if !known {
			unreadable = append(unreadable, Unreadable{UID: row.Uid, Kind: row.Kind})
			continue
		}
		if _, err := k.Open(ctx, purpose, row.ID, row.Secrets); err != nil {
			if errors.Is(err, sealed.ErrKeyLookup) {
				return nil, err
			}
			unreadable = append(unreadable, Unreadable{UID: row.Uid, Kind: row.Kind})
		}
	}
	return unreadable, nil
}
