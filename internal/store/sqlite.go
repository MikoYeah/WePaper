package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MikoYeah/WePaper/internal/model"
	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db *sql.DB
}

func NewSQLite(dsn string) (*SQLiteStore, error) {
	if dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
		if dir := filepath.Dir(dsn); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite performs best with WAL + single writer pool to avoid SQLITE_BUSY under load.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA synchronous = NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("exec %s: %w", p, err)
		}
	}

	s := &SQLiteStore{db: db}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.seedIfEmpty(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) Close() error { return s.db.Close() }

func (s *SQLiteStore) migrate(ctx context.Context) error {
	schema := `
CREATE TABLE IF NOT EXISTS settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	data TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS questions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	type TEXT NOT NULL,
	content TEXT NOT NULL,
	options_json TEXT NOT NULL DEFAULT '[]',
	answer TEXT NOT NULL DEFAULT '',
	analysis TEXT NOT NULL DEFAULT '',
	difficulty INTEGER NOT NULL DEFAULT 2,
	tags_json TEXT NOT NULL DEFAULT '[]',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS papers (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL,
	subtitle TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'draft',
	duration INTEGER NOT NULL DEFAULT 60,
	layout_json TEXT NOT NULL,
	items_json TEXT NOT NULL DEFAULT '[]',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS exam_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	paper_id INTEGER NOT NULL,
	title TEXT NOT NULL,
	access_code TEXT NOT NULL UNIQUE,
	duration INTEGER NOT NULL DEFAULT 60,
	status TEXT NOT NULL DEFAULT 'active',
	proctor_json TEXT NOT NULL,
	created_at DATETIME NOT NULL,
	FOREIGN KEY(paper_id) REFERENCES papers(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS attempts (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	token TEXT NOT NULL UNIQUE,
	session_id INTEGER NOT NULL,
	paper_id INTEGER NOT NULL,
	student_name TEXT NOT NULL,
	student_no TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'in_progress',
	started_at DATETIME NOT NULL,
	deadline_at DATETIME NOT NULL,
	submitted_at DATETIME,
	answers_json TEXT NOT NULL DEFAULT '{}',
	objective_score REAL NOT NULL DEFAULT 0,
	override_scores_json TEXT NOT NULL DEFAULT '{}',
	subjective_scores_json TEXT NOT NULL DEFAULT '{}',
	subjective_comments_json TEXT NOT NULL DEFAULT '{}',
	switch_count INTEGER NOT NULL DEFAULT 0,
	proctor_events_json TEXT NOT NULL DEFAULT '[]',
	grading_status TEXT NOT NULL DEFAULT 'pending',
	FOREIGN KEY(session_id) REFERENCES exam_sessions(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	display_name TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'teacher',
	subjects_json TEXT NOT NULL DEFAULT '[]',
	active INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS classes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	grade TEXT NOT NULL DEFAULT '',
	campus TEXT NOT NULL DEFAULT '',
	head_teacher TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS students (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	class_id INTEGER NOT NULL,
	student_no TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	gender TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL,
	FOREIGN KEY(class_id) REFERENCES classes(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS classrooms (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	campus TEXT NOT NULL DEFAULT '',
	building TEXT NOT NULL DEFAULT '',
	capacity INTEGER NOT NULL DEFAULT 36,
	seats_per_row INTEGER NOT NULL DEFAULT 6,
	created_at DATETIME NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_attempts_session_student ON attempts(session_id, student_no);
CREATE INDEX IF NOT EXISTS idx_sessions_code ON exam_sessions(access_code);
CREATE INDEX IF NOT EXISTS idx_students_class ON students(class_id);
`
	_, err := s.db.ExecContext(ctx, schema)
	if err != nil {
		return err
	}
	// Idempotent column migrations for existing DBs
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE attempts ADD COLUMN override_scores_json TEXT NOT NULL DEFAULT '{}'`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE attempts ADD COLUMN source TEXT NOT NULL DEFAULT 'online'`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE attempts ADD COLUMN scan_images_json TEXT NOT NULL DEFAULT '{}'`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE attempts ADD COLUMN last_heartbeat DATETIME`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE attempts ADD COLUMN warning_msg TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE attempts ADD COLUMN force_submitted INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE questions ADD COLUMN audio_url TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE questions ADD COLUMN audio_limit INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE exam_sessions ADD COLUMN class_id INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE exam_sessions ADD COLUMN classroom_id INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE exam_sessions ADD COLUMN broadcast_msg TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE classes ADD COLUMN campus TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE classrooms ADD COLUMN campus TEXT NOT NULL DEFAULT ''`)
	return nil
}

func (s *SQLiteStore) seedIfEmpty(ctx context.Context) error {
	_ = s.seedOrgIfEmpty(ctx)
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM questions`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return s.insertSeedData(ctx)
}

func (s *SQLiteStore) ResetToSeed(ctx context.Context) error {
	stmts := []string{
		`DELETE FROM attempts`,
		`DELETE FROM exam_sessions`,
		`DELETE FROM papers`,
		`DELETE FROM questions`,
		`DELETE FROM students`,
		`DELETE FROM classes`,
		`DELETE FROM classrooms`,
		`DELETE FROM users`,
		`DELETE FROM settings`,
		`DELETE FROM sqlite_sequence`,
	}
	for _, st := range stmts {
		if _, err := s.db.ExecContext(ctx, st); err != nil {
			return err
		}
	}
	if err := s.seedOrgIfEmpty(ctx); err != nil {
		return err
	}
	return s.insertSeedData(ctx)
}

// insertSeedData is implemented in seed_gaokao2017.go (2017 Henan Gaokao full-subject dataset).

// --- Settings ---

func (s *SQLiteStore) GetSettings(ctx context.Context) (model.Settings, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT data FROM settings WHERE id = 1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Settings{OrgName: "WePaper 教研组", TypstFont: "Noto Serif CJK SC", TypstSize: "10.5pt"}, nil
	}
	if err != nil {
		return model.Settings{}, err
	}
	var out model.Settings
	err = json.Unmarshal([]byte(raw), &out)
	return out, err
}

func (s *SQLiteStore) SaveSettings(ctx context.Context, st model.Settings) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO settings(id, data) VALUES(1, ?) ON CONFLICT(id) DO UPDATE SET data = excluded.data`, string(b))
	return err
}

// --- Questions ---

func (s *SQLiteStore) ListQuestions(ctx context.Context) ([]model.Question, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, type, content, options_json, answer, analysis, difficulty, tags_json, audio_url, audio_limit, created_at, updated_at FROM questions ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.Question, 0)
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetQuestion(ctx context.Context, id int64) (*model.Question, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, type, content, options_json, answer, analysis, difficulty, tags_json, audio_url, audio_limit, created_at, updated_at FROM questions WHERE id = ?`, id)
	q, err := scanQuestion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &q, nil
}

func (s *SQLiteStore) CreateQuestion(ctx context.Context, q *model.Question) error {
	now := time.Now().UTC()
	if q.Options == nil {
		q.Options = []string{}
	}
	if q.Tags == nil {
		q.Tags = []string{}
	}
	optsB, _ := json.Marshal(q.Options)
	tagsB, _ := json.Marshal(q.Tags)
	res, err := s.db.ExecContext(ctx, `INSERT INTO questions(type, content, options_json, answer, analysis, difficulty, tags_json, audio_url, audio_limit, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		q.Type, q.Content, string(optsB), q.Answer, q.Analysis, q.Difficulty, string(tagsB), q.AudioURL, q.AudioLimit, now, now)
	if err != nil {
		return err
	}
	q.ID, _ = res.LastInsertId()
	q.CreatedAt, q.UpdatedAt = now, now
	return nil
}

func (s *SQLiteStore) UpdateQuestion(ctx context.Context, q *model.Question) error {
	now := time.Now().UTC()
	if q.Options == nil {
		q.Options = []string{}
	}
	if q.Tags == nil {
		q.Tags = []string{}
	}
	optsB, _ := json.Marshal(q.Options)
	tagsB, _ := json.Marshal(q.Tags)
	res, err := s.db.ExecContext(ctx, `UPDATE questions SET type=?, content=?, options_json=?, answer=?, analysis=?, difficulty=?, tags_json=?, audio_url=?, audio_limit=?, updated_at=? WHERE id=?`,
		q.Type, q.Content, string(optsB), q.Answer, q.Analysis, q.Difficulty, string(tagsB), q.AudioURL, q.AudioLimit, now, q.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	q.UpdatedAt = now
	return nil
}

func (s *SQLiteStore) DeleteQuestion(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM questions WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Papers ---

func (s *SQLiteStore) ListPapers(ctx context.Context) ([]model.Paper, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, subtitle, status, duration, layout_json, items_json, created_at, updated_at FROM papers ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.Paper, 0)
	for rows.Next() {
		p, err := scanPaper(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetPaper(ctx context.Context, id int64) (*model.Paper, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, title, subtitle, status, duration, layout_json, items_json, created_at, updated_at FROM papers WHERE id=?`, id)
	p, err := scanPaper(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *SQLiteStore) CreatePaper(ctx context.Context, p *model.Paper) error {
	now := time.Now().UTC()
	if p.Items == nil {
		p.Items = []model.PaperItem{}
	}
	if p.Status == "" {
		p.Status = "draft"
	}
	layoutB, _ := json.Marshal(p.Layout)
	itemsB, _ := json.Marshal(p.Items)
	res, err := s.db.ExecContext(ctx, `INSERT INTO papers(title, subtitle, status, duration, layout_json, items_json, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?)`,
		p.Title, p.Subtitle, p.Status, p.Duration, string(layoutB), string(itemsB), now, now)
	if err != nil {
		return err
	}
	p.ID, _ = res.LastInsertId()
	p.CreatedAt, p.UpdatedAt = now, now
	return nil
}

func (s *SQLiteStore) UpdatePaper(ctx context.Context, p *model.Paper) error {
	now := time.Now().UTC()
	if p.Items == nil {
		p.Items = []model.PaperItem{}
	}
	layoutB, _ := json.Marshal(p.Layout)
	itemsB, _ := json.Marshal(p.Items)
	res, err := s.db.ExecContext(ctx, `UPDATE papers SET title=?, subtitle=?, status=?, duration=?, layout_json=?, items_json=?, updated_at=? WHERE id=?`,
		p.Title, p.Subtitle, p.Status, p.Duration, string(layoutB), string(itemsB), now, p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	p.UpdatedAt = now
	return nil
}

func (s *SQLiteStore) DeletePaper(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM papers WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Sessions ---

const sessionSelectCols = `id, paper_id, class_id, classroom_id, title, access_code, duration, status, proctor_json, broadcast_msg, created_at`

func (s *SQLiteStore) ListSessions(ctx context.Context) ([]model.ExamSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionSelectCols+` FROM exam_sessions ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.ExamSession, 0)
	for rows.Next() {
		es, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, es)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetSession(ctx context.Context, id int64) (*model.ExamSession, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+sessionSelectCols+` FROM exam_sessions WHERE id=?`, id)
	es, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &es, err
}

func (s *SQLiteStore) GetSessionByCode(ctx context.Context, code string) (*model.ExamSession, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+sessionSelectCols+` FROM exam_sessions WHERE UPPER(access_code)=UPPER(?)`, strings.TrimSpace(code))
	es, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &es, err
}

func (s *SQLiteStore) CreateSession(ctx context.Context, es *model.ExamSession) error {
	now := time.Now().UTC()
	es.AccessCode = strings.ToUpper(strings.TrimSpace(es.AccessCode))
	if es.Status == "" {
		es.Status = "active"
	}
	procB, _ := json.Marshal(es.Proctor)
	res, err := s.db.ExecContext(ctx, `INSERT INTO exam_sessions(paper_id, class_id, classroom_id, title, access_code, duration, status, proctor_json, broadcast_msg, created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		es.PaperID, es.ClassID, es.ClassroomID, es.Title, es.AccessCode, es.Duration, es.Status, string(procB), es.BroadcastMsg, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrConflict
		}
		return err
	}
	es.ID, _ = res.LastInsertId()
	es.CreatedAt = now
	return nil
}

func (s *SQLiteStore) SetSessionBroadcast(ctx context.Context, id int64, msg string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE exam_sessions SET broadcast_msg=? WHERE id=?`, msg, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) UpdateSessionStatus(ctx context.Context, id int64, status string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE exam_sessions SET status=? WHERE id=?`, status, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteSession(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM exam_sessions WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Attempts ---

const attemptSelectCols = `id, token, session_id, paper_id, student_name, student_no, status, started_at, deadline_at, submitted_at, answers_json, objective_score, override_scores_json, subjective_scores_json, subjective_comments_json, switch_count, proctor_events_json, grading_status, source, scan_images_json, last_heartbeat, warning_msg, force_submitted`

func (s *SQLiteStore) ListAttempts(ctx context.Context) ([]model.Attempt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+attemptSelectCols+` FROM attempts ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.Attempt, 0)
	for rows.Next() {
		a, err := scanAttempt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetAttempt(ctx context.Context, id int64) (*model.Attempt, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+attemptSelectCols+` FROM attempts WHERE id=?`, id)
	a, err := scanAttempt(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

func (s *SQLiteStore) GetAttemptByToken(ctx context.Context, token string) (*model.Attempt, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+attemptSelectCols+` FROM attempts WHERE token=?`, token)
	a, err := scanAttempt(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

func (s *SQLiteStore) FindAttemptByStudent(ctx context.Context, sessionID int64, studentNo string) (*model.Attempt, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+attemptSelectCols+` FROM attempts WHERE session_id=? AND student_no=? ORDER BY id DESC LIMIT 1`, sessionID, strings.TrimSpace(studentNo))
	a, err := scanAttempt(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

func (s *SQLiteStore) CreateAttempt(ctx context.Context, a *model.Attempt) error {
	if a.Answers == nil {
		a.Answers = map[string]string{}
	}
	if a.SubjectiveScores == nil {
		a.SubjectiveScores = map[string]float64{}
	}
	if a.SubjectiveComments == nil {
		a.SubjectiveComments = map[string]string{}
	}
	if a.ProctorEvents == nil {
		a.ProctorEvents = []model.ProctorEvent{}
	}
	if a.ScanImages == nil {
		a.ScanImages = map[string]string{}
	}
	if a.Source == "" {
		a.Source = "online"
	}
	ansB, _ := json.Marshal(a.Answers)
	subSB, _ := json.Marshal(a.SubjectiveScores)
	subCB, _ := json.Marshal(a.SubjectiveComments)
	evB, _ := json.Marshal(a.ProctorEvents)
	scanB, _ := json.Marshal(a.ScanImages)

	res, err := s.db.ExecContext(ctx, `INSERT INTO attempts(token, session_id, paper_id, student_name, student_no, status, started_at, deadline_at, submitted_at, answers_json, objective_score, subjective_scores_json, subjective_comments_json, switch_count, proctor_events_json, grading_status, source, scan_images_json) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.Token, a.SessionID, a.PaperID, a.StudentName, a.StudentNo, a.Status, a.StartedAt, a.DeadlineAt, a.SubmittedAt, string(ansB), a.ObjectiveScore, string(subSB), string(subCB), a.SwitchCount, string(evB), a.GradingStatus, a.Source, string(scanB))
	if err != nil {
		return err
	}
	a.ID, _ = res.LastInsertId()
	return nil
}

func (s *SQLiteStore) UpdateAttemptAnswers(ctx context.Context, token string, answers map[string]string) error {
	ansB, _ := json.Marshal(answers)
	res, err := s.db.ExecContext(ctx, `UPDATE attempts SET answers_json=? WHERE token=? AND status='in_progress'`, string(ansB), token)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) AppendProctorEvent(ctx context.Context, token string, ev model.ProctorEvent) (int, error) {
	a, err := s.GetAttemptByToken(ctx, token)
	if err != nil {
		return 0, err
	}
	if a.Status != "in_progress" {
		return a.SwitchCount, nil
	}
	a.ProctorEvents = append(a.ProctorEvents, ev)
	if ev.Type == "tab_switch" || ev.Type == "window_blur" || ev.Type == "devtools_open" {
		a.SwitchCount++
	}
	evB, _ := json.Marshal(a.ProctorEvents)
	_, err = s.db.ExecContext(ctx, `UPDATE attempts SET switch_count=?, proctor_events_json=? WHERE token=?`, a.SwitchCount, string(evB), token)
	return a.SwitchCount, err
}

func (s *SQLiteStore) SubmitAttempt(ctx context.Context, a *model.Attempt) error {
	ansB, _ := json.Marshal(a.Answers)
	_, err := s.db.ExecContext(ctx, `UPDATE attempts SET status='submitted', submitted_at=?, answers_json=?, objective_score=?, grading_status=? WHERE token=?`,
		a.SubmittedAt, string(ansB), a.ObjectiveScore, a.GradingStatus, a.Token)
	return err
}

func (s *SQLiteStore) SaveGrading(ctx context.Context, id int64, objectiveScore *float64, overrideScores map[string]float64, scores map[string]float64, comments map[string]string, gradingStatus string) error {
	ob, _ := json.Marshal(overrideScores)
	sb, _ := json.Marshal(scores)
	cb, _ := json.Marshal(comments)
	var (
		res sql.Result
		err error
	)
	if objectiveScore != nil {
		res, err = s.db.ExecContext(ctx, `UPDATE attempts SET objective_score=?, override_scores_json=?, subjective_scores_json=?, subjective_comments_json=?, grading_status=? WHERE id=?`,
			*objectiveScore, string(ob), string(sb), string(cb), gradingStatus, id)
	} else {
		res, err = s.db.ExecContext(ctx, `UPDATE attempts SET override_scores_json=?, subjective_scores_json=?, subjective_comments_json=?, grading_status=? WHERE id=?`,
			string(ob), string(sb), string(cb), gradingStatus, id)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Scanners ---

type scanner interface {
	Scan(dest ...any) error
}

func scanQuestion(sc scanner) (model.Question, error) {
	var q model.Question
	var optsRaw, tagsRaw string
	err := sc.Scan(&q.ID, &q.Type, &q.Content, &optsRaw, &q.Answer, &q.Analysis, &q.Difficulty, &tagsRaw, &q.AudioURL, &q.AudioLimit, &q.CreatedAt, &q.UpdatedAt)
	if err != nil {
		return q, err
	}
	_ = json.Unmarshal([]byte(optsRaw), &q.Options)
	_ = json.Unmarshal([]byte(tagsRaw), &q.Tags)
	if q.Options == nil {
		q.Options = []string{}
	}
	if q.Tags == nil {
		q.Tags = []string{}
	}
	return q, nil
}

func scanPaper(sc scanner) (model.Paper, error) {
	var p model.Paper
	var layoutRaw, itemsRaw string
	err := sc.Scan(&p.ID, &p.Title, &p.Subtitle, &p.Status, &p.Duration, &layoutRaw, &itemsRaw, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return p, err
	}
	_ = json.Unmarshal([]byte(layoutRaw), &p.Layout)
	_ = json.Unmarshal([]byte(itemsRaw), &p.Items)
	if p.Items == nil {
		p.Items = []model.PaperItem{}
	}
	return p, nil
}

func scanSession(sc scanner) (model.ExamSession, error) {
	var es model.ExamSession
	var procRaw string
	err := sc.Scan(&es.ID, &es.PaperID, &es.ClassID, &es.ClassroomID, &es.Title, &es.AccessCode, &es.Duration, &es.Status, &procRaw, &es.BroadcastMsg, &es.CreatedAt)
	if err != nil {
		return es, err
	}
	_ = json.Unmarshal([]byte(procRaw), &es.Proctor)
	return es, nil
}

func scanAttempt(sc scanner) (model.Attempt, error) {
	var a model.Attempt
	var subAt, lastHB sql.NullTime
	var ansRaw, ovRaw, subSRaw, subCRaw, evRaw, scanRaw string
	var forceInt int
	err := sc.Scan(&a.ID, &a.Token, &a.SessionID, &a.PaperID, &a.StudentName, &a.StudentNo, &a.Status, &a.StartedAt, &a.DeadlineAt, &subAt, &ansRaw, &a.ObjectiveScore, &ovRaw, &subSRaw, &subCRaw, &a.SwitchCount, &evRaw, &a.GradingStatus, &a.Source, &scanRaw, &lastHB, &a.WarningMsg, &forceInt)
	if err != nil {
		return a, err
	}
	if subAt.Valid {
		t := subAt.Time
		a.SubmittedAt = &t
	}
	if lastHB.Valid {
		t := lastHB.Time
		a.LastHeartbeat = &t
	}
	a.ForceSubmitted = forceInt != 0
	_ = json.Unmarshal([]byte(ansRaw), &a.Answers)
	_ = json.Unmarshal([]byte(ovRaw), &a.OverrideScores)
	_ = json.Unmarshal([]byte(subSRaw), &a.SubjectiveScores)
	_ = json.Unmarshal([]byte(subCRaw), &a.SubjectiveComments)
	_ = json.Unmarshal([]byte(evRaw), &a.ProctorEvents)
	_ = json.Unmarshal([]byte(scanRaw), &a.ScanImages)
	if a.Answers == nil {
		a.Answers = map[string]string{}
	}
	if a.OverrideScores == nil {
		a.OverrideScores = map[string]float64{}
	}
	if a.SubjectiveScores == nil {
		a.SubjectiveScores = map[string]float64{}
	}
	if a.SubjectiveComments == nil {
		a.SubjectiveComments = map[string]string{}
	}
	if a.ProctorEvents == nil {
		a.ProctorEvents = []model.ProctorEvent{}
	}
	if a.ScanImages == nil {
		a.ScanImages = map[string]string{}
	}
	return a, nil
}
