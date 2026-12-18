package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/MikoYeah/WePaper/internal/auth"
	"github.com/MikoYeah/WePaper/internal/model"
)

func (s *SQLiteStore) seedOrgIfEmpty(ctx context.Context) error {
	var uCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&uCount); err == nil && uCount == 0 {
		now := time.Now().UTC()
		seedUsers := []model.User{
			{Username: "admin", DisplayName: "教务管理员", PasswordHash: auth.HashPassword("admin123"), Role: "admin", Subjects: []string{"全学科"}, Active: true, CreatedAt: now},
			{Username: "wang", DisplayName: "王建国老师", PasswordHash: auth.HashPassword("teacher123"), Role: "teacher", Subjects: []string{"数学", "理综"}, Active: true, CreatedAt: now},
			{Username: "li", DisplayName: "李敏老师", PasswordHash: auth.HashPassword("teacher123"), Role: "teacher", Subjects: []string{"语文", "英语", "文综"}, Active: true, CreatedAt: now},
			{Username: "grader1", DisplayName: "阅卷员-张", PasswordHash: auth.HashPassword("grader123"), Role: "grader", Subjects: []string{"数学"}, Active: true, CreatedAt: now},
		}
		for i := range seedUsers {
			_ = s.CreateUser(ctx, &seedUsers[i])
		}
	}

	var cCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM classes`).Scan(&cCount); err == nil && cCount == 0 {
		c1 := model.ClassGroup{Name: "高三（1）班", Grade: "2017届理科", HeadTeacher: "王建国"}
		c2 := model.ClassGroup{Name: "高三（2）班", Grade: "2017届文科", HeadTeacher: "李敏"}
		if err := s.CreateClass(ctx, &c1); err == nil {
			_, _ = s.BulkUpsertStudents(ctx, c1.ID, []model.Student{
				{StudentNo: "17410100100101", Name: "林致远", Gender: "男"},
				{StudentNo: "17410100100102", Name: "陈思琪", Gender: "女"},
				{StudentNo: "17410100100103", Name: "周明宇", Gender: "男"},
				{StudentNo: "17410100100104", Name: "赵雅晴", Gender: "女"},
			})
		}
		if err := s.CreateClass(ctx, &c2); err == nil {
			_, _ = s.BulkUpsertStudents(ctx, c2.ID, []model.Student{
				{StudentNo: "17410100100201", Name: "刘子涵", Gender: "女"},
				{StudentNo: "17410100100202", Name: "孙浩然", Gender: "男"},
				{StudentNo: "17410100100203", Name: "吴欣怡", Gender: "女"},
				{StudentNo: "17410100100204", Name: "郑博文", Gender: "男"},
			})
		}
	}

	var rCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM classrooms`).Scan(&rCount); err == nil && rCount == 0 {
		r1 := model.Classroom{Name: "301 标准考场", Building: "一号教学楼", Capacity: 30, SeatsPerRow: 6}
		r2 := model.Classroom{Name: "计算机机房 A", Building: "实验楼二层", Capacity: 48, SeatsPerRow: 6}
		_ = s.CreateClassroom(ctx, &r1)
		_ = s.CreateClassroom(ctx, &r2)
	}
	return nil
}

// --- Users ---

func (s *SQLiteStore) ListUsers(ctx context.Context) ([]model.User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, username, display_name, password_hash, role, subjects_json, active, created_at FROM users ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetUserByUsername(ctx context.Context, username string) (*model.User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id, username, display_name, password_hash, role, subjects_json, active, created_at FROM users WHERE LOWER(username)=LOWER(?)`, strings.TrimSpace(username))
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (s *SQLiteStore) CreateUser(ctx context.Context, u *model.User) error {
	now := time.Now().UTC()
	u.Username = strings.TrimSpace(u.Username)
	if u.Role == "" {
		u.Role = "teacher"
	}
	if u.Subjects == nil {
		u.Subjects = []string{}
	}
	subB, _ := json.Marshal(u.Subjects)
	activeInt := 0
	if u.Active {
		activeInt = 1
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO users(username, display_name, password_hash, role, subjects_json, active, created_at) VALUES(?,?,?,?,?,?,?)`,
		u.Username, u.DisplayName, u.PasswordHash, u.Role, string(subB), activeInt, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrConflict
		}
		return err
	}
	u.ID, _ = res.LastInsertId()
	u.CreatedAt = now
	return nil
}

func (s *SQLiteStore) UpdateUser(ctx context.Context, u *model.User) error {
	if u.Subjects == nil {
		u.Subjects = []string{}
	}
	subB, _ := json.Marshal(u.Subjects)
	activeInt := 0
	if u.Active {
		activeInt = 1
	}
	var (
		res sql.Result
		err error
	)
	if u.PasswordHash != "" {
		res, err = s.db.ExecContext(ctx, `UPDATE users SET display_name=?, password_hash=?, role=?, subjects_json=?, active=? WHERE id=?`,
			u.DisplayName, u.PasswordHash, u.Role, string(subB), activeInt, u.ID)
	} else {
		res, err = s.db.ExecContext(ctx, `UPDATE users SET display_name=?, role=?, subjects_json=?, active=? WHERE id=?`,
			u.DisplayName, u.Role, string(subB), activeInt, u.ID)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) DeleteUser(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id=? AND username != 'admin'`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Classes & Students ---

func (s *SQLiteStore) ListClasses(ctx context.Context) ([]model.ClassGroup, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, grade, head_teacher, created_at FROM classes ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.ClassGroup, 0)
	for rows.Next() {
		var c model.ClassGroup
		if err := rows.Scan(&c.ID, &c.Name, &c.Grade, &c.HeadTeacher, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateClass(ctx context.Context, c *model.ClassGroup) error {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `INSERT INTO classes(name, grade, head_teacher, created_at) VALUES(?,?,?,?)`,
		strings.TrimSpace(c.Name), strings.TrimSpace(c.Grade), strings.TrimSpace(c.HeadTeacher), now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrConflict
		}
		return err
	}
	c.ID, _ = res.LastInsertId()
	c.CreatedAt = now
	return nil
}

func (s *SQLiteStore) DeleteClass(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM classes WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) ListStudents(ctx context.Context, classID int64) ([]model.Student, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if classID > 0 {
		rows, err = s.db.QueryContext(ctx, `SELECT id, class_id, student_no, name, gender, created_at FROM students WHERE class_id=? ORDER BY student_no ASC`, classID)
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT id, class_id, student_no, name, gender, created_at FROM students ORDER BY class_id ASC, student_no ASC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Student, 0)
	for rows.Next() {
		var st model.Student
		if err := rows.Scan(&st.ID, &st.ClassID, &st.StudentNo, &st.Name, &st.Gender, &st.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateStudent(ctx context.Context, st *model.Student) error {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `INSERT INTO students(class_id, student_no, name, gender, created_at) VALUES(?,?,?,?,?)`,
		st.ClassID, strings.TrimSpace(st.StudentNo), strings.TrimSpace(st.Name), strings.TrimSpace(st.Gender), now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrConflict
		}
		return err
	}
	st.ID, _ = res.LastInsertId()
	st.CreatedAt = now
	return nil
}

func (s *SQLiteStore) BulkUpsertStudents(ctx context.Context, classID int64, list []model.Student) (int, error) {
	now := time.Now().UTC()
	count := 0
	for _, st := range list {
		no := strings.TrimSpace(st.StudentNo)
		name := strings.TrimSpace(st.Name)
		if no == "" || name == "" {
			continue
		}
		_, err := s.db.ExecContext(ctx,
			`INSERT INTO students(class_id, student_no, name, gender, created_at) VALUES(?,?,?,?,?)
			 ON CONFLICT(student_no) DO UPDATE SET class_id=excluded.class_id, name=excluded.name, gender=excluded.gender`,
			classID, no, name, strings.TrimSpace(st.Gender), now)
		if err == nil {
			count++
		}
	}
	return count, nil
}

func (s *SQLiteStore) DeleteStudent(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM students WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// --- Classrooms ---

func (s *SQLiteStore) ListClassrooms(ctx context.Context) ([]model.Classroom, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, building, capacity, seats_per_row, created_at FROM classrooms ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Classroom, 0)
	for rows.Next() {
		var r model.Classroom
		if err := rows.Scan(&r.ID, &r.Name, &r.Building, &r.Capacity, &r.SeatsPerRow, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateClassroom(ctx context.Context, r *model.Classroom) error {
	now := time.Now().UTC()
	if r.Capacity <= 0 {
		r.Capacity = 30
	}
	if r.SeatsPerRow <= 0 {
		r.SeatsPerRow = 6
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO classrooms(name, building, capacity, seats_per_row, created_at) VALUES(?,?,?,?,?)`,
		strings.TrimSpace(r.Name), strings.TrimSpace(r.Building), r.Capacity, r.SeatsPerRow, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ErrConflict
		}
		return err
	}
	r.ID, _ = res.LastInsertId()
	r.CreatedAt = now
	return nil
}

func (s *SQLiteStore) DeleteClassroom(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM classrooms WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// BackupToFile performs an atomic SQLite hot backup via VACUUM INTO.
func (s *SQLiteStore) BackupToFile(ctx context.Context, dstPath string) error {
	safe := strings.ReplaceAll(dstPath, "'", "''")
	_, err := s.db.ExecContext(ctx, "VACUUM INTO '"+safe+"'")
	return err
}

func scanUser(sc scanner) (model.User, error) {
	var u model.User
	var subRaw string
	var activeInt int
	err := sc.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &subRaw, &activeInt, &u.CreatedAt)
	if err != nil {
		return u, err
	}
	u.Active = activeInt != 0
	_ = json.Unmarshal([]byte(subRaw), &u.Subjects)
	if u.Subjects == nil {
		u.Subjects = []string{}
	}
	return u, nil
}
