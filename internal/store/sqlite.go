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

CREATE INDEX IF NOT EXISTS idx_attempts_session_student ON attempts(session_id, student_no);
CREATE INDEX IF NOT EXISTS idx_sessions_code ON exam_sessions(access_code);
`
	_, err := s.db.ExecContext(ctx, schema)
	if err != nil {
		return err
	}
	// Idempotent column migration for existing DBs
	_, _ = s.db.ExecContext(ctx, `ALTER TABLE attempts ADD COLUMN override_scores_json TEXT NOT NULL DEFAULT '{}'`)
	return nil
}

func (s *SQLiteStore) seedIfEmpty(ctx context.Context) error {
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
		`DELETE FROM settings`,
		`DELETE FROM sqlite_sequence`,
	}
	for _, st := range stmts {
		if _, err := s.db.ExecContext(ctx, st); err != nil {
			return err
		}
	}
	return s.insertSeedData(ctx)
}

func (s *SQLiteStore) insertSeedData(ctx context.Context) error {
	defaultSettings := model.Settings{
		OrgName:       "计算机与数学教研组",
		DefaultHeader: "2026–2027 学年第一学期（闭卷）",
		DefaultFooter: "教研室印制",
		TypstFont:     "Noto Serif CJK SC",
		TypstSize:     "10.5pt",
		WebhookURL:    "",
	}
	if err := s.SaveSettings(ctx, defaultSettings); err != nil {
		return err
	}

	now := time.Now().UTC()
	seedQuestions := []model.Question{
		{Type: "single", Content: "设函数 $f(x) = x^2 - 2x + 3$，则 $f(x)$ 在区间 $[0, 3]$ 上的最小值为（ ）。", Options: []string{"1", "2", "3", "6"}, Answer: "B", Analysis: "配方得 $f(x) = (x - 1)^2 + 2$，顶点 $x=1 \\in [0,3]$，最小值为 2。", Difficulty: 2, Tags: []string{"数学", "函数"}},
		{Type: "single", Content: "在 HTTP 协议中，以下哪一个状态码表示“请求成功且已创建新资源”？", Options: []string{"200 OK", "201 Created", "204 No Content", "301 Moved"}, Answer: "B", Analysis: "201 Created 表示请求已被实现，且已创建新资源。", Difficulty: 1, Tags: []string{"计算机", "HTTP"}},
		{Type: "multiple", Content: "以下哪些数据结构支持在平均 $O(1)$ 时间复杂度内完成键值查找？（ ）", Options: []string{"哈希表（Hash Table）", "红黑树（Red-Black Tree）", "Python 字典（dict）", "有序数组"}, Answer: "A,C", Analysis: "哈希表与 Python dict 支持平均 $O(1)$ 查找；红黑树和有序数组为 $O(\\log n)$。", Difficulty: 3, Tags: []string{"计算机", "数据结构"}},
		{Type: "true_false", Content: "在关系型数据库中，事务的隔离性（Isolation）意味着并发执行的事务之间完全不能同时读取同一张表。", Options: []string{"正确", "错误"}, Answer: "错误", Analysis: "隔离性保证并发执行结果互不干扰，不禁止并发只读。", Difficulty: 2, Tags: []string{"数据库", "事务"}},
		{Type: "fill", Content: "若等差数列 $\\{a_n\\}$ 满足 $a_1 = 2$，$a_3 = 8$，则公差 $d =$ ____，前 5 项和 $S_5 =$ ____。", Options: []string{}, Answer: "3；40", Analysis: "$d = \\frac{8-2}{2} = 3$，$S_5 = 5 \\times 2 + \\frac{5 \\times 4}{2} \\times 3 = 40$。", Difficulty: 2, Tags: []string{"数学", "数列"}},
		{Type: "short", Content: "请简述在线考试系统中，“逐题增量暂存”相比“仅交卷时一次性提交”有哪些工程优势？", Options: []string{}, Answer: "防止网络抖动或浏览器崩溃导致的作答丢失；降低交卷瞬间并发写入峰值；支持断点续考。", Analysis: "答出防丢卷、削峰填谷、支持续考即可得满分。", Difficulty: 3, Tags: []string{"系统设计"}},
		{Type: "single", Content: "TCP 三次握手中，服务端收到客户端的 SYN 包后回复的标志位组合是（ ）。", Options: []string{"SYN", "ACK", "SYN+ACK", "FIN+ACK"}, Answer: "C", Analysis: "第二次握手服务端回复 SYN=1 且 ACK=1。", Difficulty: 2, Tags: []string{"计算机", "网络"}},
		{Type: "short", Content: "解释数据库索引中使用 B+ 树而非哈希表作为主流索引结构的主要原因。", Options: []string{}, Answer: "B+ 树支持范围查询、排序与前缀匹配，且叶子节点双向链表适合磁盘顺序读取。", Analysis: "重点考察范围查询与磁盘 I/O 局部性。", Difficulty: 4, Tags: []string{"数据库", "索引"}},
	}
	for i := range seedQuestions {
		if err := s.CreateQuestion(ctx, &seedQuestions[i]); err != nil {
			return err
		}
	}

	p1 := model.Paper{
		Title:    "2026 秋季综合能力与计算机基础测试卷",
		Subtitle: "2026–2027 学年第一学期（闭卷）",
		Status:   "locked",
		Duration: 60,
		Layout: model.PaperLayout{
			PageSize: "8K", Mode: "student", ShowSeal: true, ShowScoreTable: true, ShowFooter: true, ShowNotice: true,
			SecretMark: "绝密★启用前", FontSize: "13px", LineHeight: "1.75", MarginMm: 18, AnswerStyle: "lines",
		},
		Items: []model.PaperItem{
			{QuestionID: seedQuestions[0].ID, Section: "一、单项选择题", Score: 15, BlankLines: 0},
			{QuestionID: seedQuestions[1].ID, Section: "一、单项选择题", Score: 15, BlankLines: 0},
			{QuestionID: seedQuestions[2].ID, Section: "二、多项选择题", Score: 20, BlankLines: 0},
			{QuestionID: seedQuestions[3].ID, Section: "三、判断题", Score: 10, BlankLines: 0},
			{QuestionID: seedQuestions[4].ID, Section: "四、填空题", Score: 15, BlankLines: 0},
			{QuestionID: seedQuestions[5].ID, Section: "五、简答题", Score: 25, BlankLines: 5},
		},
	}
	if err := s.CreatePaper(ctx, &p1); err != nil {
		return err
	}

	p2 := model.Paper{
		Title:    "数据库与网络核心技术专项测验",
		Subtitle: "阶段随堂测验（45 分钟）",
		Status:   "draft",
		Duration: 45,
		Layout: model.PaperLayout{
			PageSize: "A4", Mode: "student", ShowSeal: false, ShowScoreTable: true, ShowFooter: true, ShowNotice: false,
			SecretMark: "", FontSize: "13px", LineHeight: "1.75", MarginMm: 18, AnswerStyle: "lines",
		},
		Items: []model.PaperItem{
			{QuestionID: seedQuestions[6].ID, Section: "一、单项选择题", Score: 25, BlankLines: 0},
			{QuestionID: seedQuestions[3].ID, Section: "二、判断题", Score: 25, BlankLines: 0},
			{QuestionID: seedQuestions[7].ID, Section: "三、简答题", Score: 50, BlankLines: 6},
		},
	}
	if err := s.CreatePaper(ctx, &p2); err != nil {
		return err
	}

	sess := model.ExamSession{
		PaperID:    p1.ID,
		Title:      "2026 级计算机基础随堂统考",
		AccessCode: "WP2026",
		Duration:   60,
		Status:     "active",
		Proctor:    model.ProctorConfig{Fullscreen: true, DetectSwitch: true, DisableCopy: true},
	}
	if err := s.CreateSession(ctx, &sess); err != nil {
		return err
	}

	subTime := now.Add(-2 * time.Hour)
	seedAttempts := []model.Attempt{
		{
			Token: "seed-attempt-101", SessionID: sess.ID, PaperID: p1.ID, StudentName: "林致远", StudentNo: "2026001",
			Status: "submitted", StartedAt: subTime.Add(-45 * time.Minute), DeadlineAt: subTime.Add(15 * time.Minute), SubmittedAt: &subTime,
			Answers:        map[string]string{"1": "B", "2": "B", "3": "A,C", "4": "错误", "5": "3；40", "6": "可以防止断网丢卷，同时减少交卷瞬间的数据库写入压力，支持刷新页面恢复进度。"},
			ObjectiveScore: 75, SubjectiveScores: map[string]float64{}, SubjectiveComments: map[string]string{},
			SwitchCount: 0, ProctorEvents: []model.ProctorEvent{}, GradingStatus: "pending",
		},
		{
			Token: "seed-attempt-102", SessionID: sess.ID, PaperID: p1.ID, StudentName: "陈思琪", StudentNo: "2026002",
			Status: "submitted", StartedAt: subTime.Add(-40 * time.Minute), DeadlineAt: subTime.Add(20 * time.Minute), SubmittedAt: &subTime,
			Answers:        map[string]string{"1": "A", "2": "B", "3": "A", "4": "错误", "5": "3；40", "6": "能断点续考，不怕浏览器崩溃。"},
			ObjectiveScore: 40, SubjectiveScores: map[string]float64{}, SubjectiveComments: map[string]string{},
			SwitchCount: 3, ProctorEvents: []model.ProctorEvent{{Type: "tab_switch", Timestamp: subTime.Add(-20 * time.Minute)}}, GradingStatus: "pending",
		},
		{
			Token: "seed-attempt-103", SessionID: sess.ID, PaperID: p1.ID, StudentName: "周明轩", StudentNo: "2026003",
			Status: "submitted", StartedAt: subTime.Add(-50 * time.Minute), DeadlineAt: subTime.Add(10 * time.Minute), SubmittedAt: &subTime,
			Answers:        map[string]string{"1": "B", "2": "B", "3": "A,C", "4": "错误", "5": "3；40", "6": "防丢卷、削峰填谷降低瞬时数据库写负载、支持断网重连与断点续考。"},
			ObjectiveScore: 75, SubjectiveScores: map[string]float64{"6": 23}, SubjectiveComments: map[string]string{"6": "要点完整。"},
			SwitchCount: 0, ProctorEvents: []model.ProctorEvent{}, GradingStatus: "graded",
		},
	}
	for i := range seedAttempts {
		if err := s.CreateAttempt(ctx, &seedAttempts[i]); err != nil {
			return err
		}
	}
	return nil
}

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
	rows, err := s.db.QueryContext(ctx, `SELECT id, type, content, options_json, answer, analysis, difficulty, tags_json, created_at, updated_at FROM questions ORDER BY id DESC`)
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
	row := s.db.QueryRowContext(ctx, `SELECT id, type, content, options_json, answer, analysis, difficulty, tags_json, created_at, updated_at FROM questions WHERE id = ?`, id)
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
	res, err := s.db.ExecContext(ctx, `INSERT INTO questions(type, content, options_json, answer, analysis, difficulty, tags_json, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		q.Type, q.Content, string(optsB), q.Answer, q.Analysis, q.Difficulty, string(tagsB), now, now)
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
	res, err := s.db.ExecContext(ctx, `UPDATE questions SET type=?, content=?, options_json=?, answer=?, analysis=?, difficulty=?, tags_json=?, updated_at=? WHERE id=?`,
		q.Type, q.Content, string(optsB), q.Answer, q.Analysis, q.Difficulty, string(tagsB), now, q.ID)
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

func (s *SQLiteStore) ListSessions(ctx context.Context) ([]model.ExamSession, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, paper_id, title, access_code, duration, status, proctor_json, created_at FROM exam_sessions ORDER BY id DESC`)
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
	row := s.db.QueryRowContext(ctx, `SELECT id, paper_id, title, access_code, duration, status, proctor_json, created_at FROM exam_sessions WHERE id=?`, id)
	es, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &es, err
}

func (s *SQLiteStore) GetSessionByCode(ctx context.Context, code string) (*model.ExamSession, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, paper_id, title, access_code, duration, status, proctor_json, created_at FROM exam_sessions WHERE UPPER(access_code)=UPPER(?)`, strings.TrimSpace(code))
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
	res, err := s.db.ExecContext(ctx, `INSERT INTO exam_sessions(paper_id, title, access_code, duration, status, proctor_json, created_at) VALUES(?,?,?,?,?,?,?)`,
		es.PaperID, es.Title, es.AccessCode, es.Duration, es.Status, string(procB), now)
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

func (s *SQLiteStore) ListAttempts(ctx context.Context) ([]model.Attempt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, token, session_id, paper_id, student_name, student_no, status, started_at, deadline_at, submitted_at, answers_json, objective_score, override_scores_json, subjective_scores_json, subjective_comments_json, switch_count, proctor_events_json, grading_status FROM attempts ORDER BY id DESC`)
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
	row := s.db.QueryRowContext(ctx, `SELECT id, token, session_id, paper_id, student_name, student_no, status, started_at, deadline_at, submitted_at, answers_json, objective_score, override_scores_json, subjective_scores_json, subjective_comments_json, switch_count, proctor_events_json, grading_status FROM attempts WHERE id=?`, id)
	a, err := scanAttempt(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

func (s *SQLiteStore) GetAttemptByToken(ctx context.Context, token string) (*model.Attempt, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, token, session_id, paper_id, student_name, student_no, status, started_at, deadline_at, submitted_at, answers_json, objective_score, override_scores_json, subjective_scores_json, subjective_comments_json, switch_count, proctor_events_json, grading_status FROM attempts WHERE token=?`, token)
	a, err := scanAttempt(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

func (s *SQLiteStore) FindAttemptByStudent(ctx context.Context, sessionID int64, studentNo string) (*model.Attempt, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, token, session_id, paper_id, student_name, student_no, status, started_at, deadline_at, submitted_at, answers_json, objective_score, override_scores_json, subjective_scores_json, subjective_comments_json, switch_count, proctor_events_json, grading_status FROM attempts WHERE session_id=? AND student_no=? ORDER BY id DESC LIMIT 1`, sessionID, strings.TrimSpace(studentNo))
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
	ansB, _ := json.Marshal(a.Answers)
	subSB, _ := json.Marshal(a.SubjectiveScores)
	subCB, _ := json.Marshal(a.SubjectiveComments)
	evB, _ := json.Marshal(a.ProctorEvents)

	res, err := s.db.ExecContext(ctx, `INSERT INTO attempts(token, session_id, paper_id, student_name, student_no, status, started_at, deadline_at, submitted_at, answers_json, objective_score, subjective_scores_json, subjective_comments_json, switch_count, proctor_events_json, grading_status) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.Token, a.SessionID, a.PaperID, a.StudentName, a.StudentNo, a.Status, a.StartedAt, a.DeadlineAt, a.SubmittedAt, string(ansB), a.ObjectiveScore, string(subSB), string(subCB), a.SwitchCount, string(evB), a.GradingStatus)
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
	if ev.Type == "tab_switch" {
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
	err := sc.Scan(&q.ID, &q.Type, &q.Content, &optsRaw, &q.Answer, &q.Analysis, &q.Difficulty, &tagsRaw, &q.CreatedAt, &q.UpdatedAt)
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
	err := sc.Scan(&es.ID, &es.PaperID, &es.Title, &es.AccessCode, &es.Duration, &es.Status, &procRaw, &es.CreatedAt)
	if err != nil {
		return es, err
	}
	_ = json.Unmarshal([]byte(procRaw), &es.Proctor)
	return es, nil
}

func scanAttempt(sc scanner) (model.Attempt, error) {
	var a model.Attempt
	var subAt sql.NullTime
	var ansRaw, ovRaw, subSRaw, subCRaw, evRaw string
	err := sc.Scan(&a.ID, &a.Token, &a.SessionID, &a.PaperID, &a.StudentName, &a.StudentNo, &a.Status, &a.StartedAt, &a.DeadlineAt, &subAt, &ansRaw, &a.ObjectiveScore, &ovRaw, &subSRaw, &subCRaw, &a.SwitchCount, &evRaw, &a.GradingStatus)
	if err != nil {
		return a, err
	}
	if subAt.Valid {
		t := subAt.Time
		a.SubmittedAt = &t
	}
	_ = json.Unmarshal([]byte(ansRaw), &a.Answers)
	_ = json.Unmarshal([]byte(ovRaw), &a.OverrideScores)
	_ = json.Unmarshal([]byte(subSRaw), &a.SubjectiveScores)
	_ = json.Unmarshal([]byte(subCRaw), &a.SubjectiveComments)
	_ = json.Unmarshal([]byte(evRaw), &a.ProctorEvents)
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
	return a, nil
}
