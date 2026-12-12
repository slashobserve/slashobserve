package folders

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
)

type Audience struct {
	Folders    []pgtype.UUID
	Admin      bool
	ReaderKind string
	ReaderID   pgtype.UUID
}

func (a Audience) Sight() *actor.Sight {
	reader := actor.Reader{Kind: a.ReaderKind, ID: a.ReaderID, Admin: a.Admin, Folders: a.Folders}
	return actor.NewSight(func(context.Context) (actor.Reader, error) { return reader, nil })
}

func AudienceOf(p auth.Principal, levels Levels) (Audience, error) {
	id, err := db.ParseUUID(p.ID)
	if err != nil {
		return Audience{}, ErrForbidden
	}
	return Audience{
		Folders:    levels.Visible(),
		Admin:      p.Role == auth.RoleAdmin,
		ReaderKind: string(p.Kind),
		ReaderID:   id,
	}, nil
}
