package revisions

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
)

type ThreadReader func(ctx context.Context, by auth.Principal, messageID pgtype.UUID) error

func (s *Service) ReadThreadsWith(read ThreadReader) {
	s.threadReads = read
}

func (s *Service) sharedWith(ctx context.Context, id pgtype.UUID, by auth.Principal) (Run, bool, error) {
	if s.threadReads == nil {
		return Run{}, false, nil
	}
	row, err := s.GetByID(ctx, id)
	if err != nil {
		return Run{}, false, err
	}
	if !SharedPrivately(row) || !row.ThreadMessageID.Valid {
		return Run{}, false, nil
	}
	if hidden, err := s.hidesRun(ctx, row, by); err != nil || hidden {
		return Run{}, false, err
	}
	if s.threadReads(ctx, by, row.ThreadMessageID) != nil {
		return Run{}, false, nil
	}
	return row, true, nil
}
