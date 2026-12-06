package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

var ErrDeactivateSelf = errors.New("cannot deactivate self")

type Deactivation struct {
	Name     string
	Changed  bool
	Sessions int64
	Grants   int64
}

func Deactivate(ctx context.Context, q *dbsqlc.Queries, by Principal, userID pgtype.UUID) (Deactivation, error) {
	admins, err := q.LockAdmins(ctx)
	if err != nil {
		return Deactivation{}, err
	}
	user, err := q.GetUserForRole(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deactivation{}, ErrNoUser
	}
	if err != nil {
		return Deactivation{}, err
	}
	if user.DeactivatedAt.Valid {
		return Deactivation{}, nil
	}
	if by.ID == userID.String() {
		return Deactivation{}, ErrDeactivateSelf
	}
	if leavesNoAdmin(admins, userID, "") {
		return Deactivation{}, ErrLastAdmin
	}
	var byID pgtype.UUID
	_ = byID.Scan(by.ID)
	if err := q.DeactivateUser(ctx, dbsqlc.DeactivateUserParams{ID: userID, ByID: byID, ByName: pgtype.Text{String: by.Name, Valid: by.Name != ""}}); err != nil {
		return Deactivation{}, err
	}
	d := Deactivation{Name: user.Name, Changed: true}
	if d.Sessions, err = q.DeleteUserSessions(ctx, userID); err != nil {
		return Deactivation{}, err
	}
	return d, nil
}

func CountUserOAuthGrants(ctx context.Context, database *db.DB, userID pgtype.UUID) (int64, error) {
	var n int64
	err := database.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		n, err = q.CountLiveUserOAuthGrants(ctx, userID)
		return err
	})
	return n, err
}

func RevokeUserOAuth(ctx context.Context, database *db.DB, by, userID pgtype.UUID) (int64, error) {
	var grants int64
	err := database.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		if _, err = q.DeleteUnusedUserOAuthCodes(ctx, userID); err != nil {
			return err
		}
		grants, err = q.RevokeUserOAuthGrants(ctx, dbsqlc.RevokeUserOAuthGrantsParams{By: by, UserID: userID})
		return err
	})
	return grants, err
}

type Reactivation struct {
	Name    string
	Changed bool
}

func Reactivate(ctx context.Context, q *dbsqlc.Queries, userID pgtype.UUID) (Reactivation, error) {
	user, err := q.GetUserForRole(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Reactivation{}, ErrNoUser
	}
	if err != nil {
		return Reactivation{}, err
	}
	if !user.DeactivatedAt.Valid {
		return Reactivation{Name: user.Name}, nil
	}
	if err := q.ReactivateUser(ctx, userID); err != nil {
		return Reactivation{}, err
	}
	return Reactivation{Name: user.Name, Changed: true}, nil
}
