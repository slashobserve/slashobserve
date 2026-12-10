package modellists

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/llm/listing"
)

type Environment struct {
	Models   []listing.Model `json:"models"`
	ListedAt *time.Time      `json:"listed_at"`
	Failure  string          `json:"failure"`
	Hidden   []string        `json:"hidden"`
}

func LockEnvironment(ctx context.Context, q *dbsqlc.Queries) error {
	return q.LockEnvironmentModelList(ctx)
}

func LoadEnvironment(ctx context.Context, q *dbsqlc.Queries) (Environment, error) {
	raw, err := q.GetEnvironmentModelList(ctx, config.KeyModelListEnvironment)
	if errors.Is(err, pgx.ErrNoRows) {
		return Environment{}, nil
	}
	if err != nil {
		return Environment{}, fmt.Errorf("read the environment model list: %w", err)
	}
	var list Environment
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return Environment{}, fmt.Errorf("decode the environment model list: %w", err)
	}
	return list, nil
}

func SaveEnvironment(ctx context.Context, q *dbsqlc.Queries, list Environment) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return fmt.Errorf("encode the environment model list: %w", err)
	}
	return q.SaveEnvironmentModelList(ctx, dbsqlc.SaveEnvironmentModelListParams{Key: config.KeyModelListEnvironment, Value: string(raw)})
}
