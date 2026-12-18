package store

import (
	"context"
	"time"
)

func (s *SQLiteStore) RotateAttemptToken(ctx context.Context, id int64, newToken string) error {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE attempts SET token=?, last_heartbeat=? WHERE id=? AND status='in_progress'`, newToken, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) TouchAttemptHeartbeat(ctx context.Context, token string) error {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE attempts SET last_heartbeat=? WHERE token=?`, now, token)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) SetAttemptWarning(ctx context.Context, id int64, msg string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE attempts SET warning_msg=? WHERE id=?`, msg, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) ExtendAttemptDeadline(ctx context.Context, id int64, newDeadline time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE attempts SET deadline_at=? WHERE id=? AND status='in_progress'`, newDeadline, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) MarkAttemptForceSubmitted(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE attempts SET force_submitted=1 WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
