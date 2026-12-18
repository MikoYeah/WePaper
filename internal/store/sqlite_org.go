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
			{Username: "admin", DisplayName: "教务处系统管理员", PasswordHash: auth.HashPassword("admin123"), Role: "admin", Subjects: []string{"全学科"}, Active: true, CreatedAt: now},
			{Username: "dean_chen", DisplayName: "陈志明（考务科长）", PasswordHash: auth.HashPassword("admin123"), Role: "admin", Subjects: []string{"教务管理", "考务统筹"}, Active: true, CreatedAt: now},
			{Username: "prof_wang", DisplayName: "王建国 教授", PasswordHash: auth.HashPassword("teacher123"), Role: "teacher", Subjects: []string{"高等数学", "理科数学"}, Active: true, CreatedAt: now},
			{Username: "prof_zhou", DisplayName: "周明华 副教授", PasswordHash: auth.HashPassword("teacher123"), Role: "teacher", Subjects: []string{"大学物理", "理科综合"}, Active: true, CreatedAt: now},
			{Username: "prof_li", DisplayName: "李敏 教授", PasswordHash: auth.HashPassword("teacher123"), Role: "teacher", Subjects: []string{"大学语文", "中文写作"}, Active: true, CreatedAt: now},
			{Username: "prof_lin", DisplayName: "林婉清 副教授", PasswordHash: auth.HashPassword("teacher123"), Role: "teacher", Subjects: []string{"大学英语", "英语翻译"}, Active: true, CreatedAt: now},
			{Username: "prof_zhao", DisplayName: "赵德胜 副教授", PasswordHash: auth.HashPassword("teacher123"), Role: "teacher", Subjects: []string{"思想政治", "文科综合"}, Active: true, CreatedAt: now},
			{Username: "grader_zhang", DisplayName: "张磊（理工阅卷组）", PasswordHash: auth.HashPassword("grader123"), Role: "grader", Subjects: []string{"数学", "理综"}, Active: true, CreatedAt: now},
			{Username: "grader_liu", DisplayName: "刘芳（人文阅卷组）", PasswordHash: auth.HashPassword("grader123"), Role: "grader", Subjects: []string{"语文", "英语", "文综"}, Active: true, CreatedAt: now},
		}
		for i := range seedUsers {
			_ = s.CreateUser(ctx, &seedUsers[i])
		}
	}

	var cCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM classes`).Scan(&cCount); err == nil && cCount == 0 {
		classSeeds := []struct {
			cls      model.ClassGroup
			students []model.Student
		}{
			{
				cls: model.ClassGroup{Name: "计算机科学与技术 2401 班", Grade: "2024级 · 计算机与人工智能学院", Campus: "主校区（科学大道）", HeadTeacher: "王建国"},
				students: []model.Student{
					{StudentNo: "202408010101", Name: "林致远", Gender: "男"},
					{StudentNo: "202408010102", Name: "陈思琪", Gender: "女"},
					{StudentNo: "202408010103", Name: "周明宇", Gender: "男"},
					{StudentNo: "202408010104", Name: "赵雅晴", Gender: "女"},
					{StudentNo: "202408010105", Name: "陆景川", Gender: "男"},
					{StudentNo: "202408010106", Name: "沈若琳", Gender: "女"},
				},
			},
			{
				cls: model.ClassGroup{Name: "软件工程 2402 班", Grade: "2024级 · 计算机与人工智能学院", Campus: "主校区（科学大道）", HeadTeacher: "王建国"},
				students: []model.Student{
					{StudentNo: "202408020201", Name: "许嘉豪", Gender: "男"},
					{StudentNo: "202408020202", Name: "韩雨桐", Gender: "女"},
					{StudentNo: "202408020203", Name: "宋泽楷", Gender: "男"},
					{StudentNo: "202408020204", Name: "唐诗涵", Gender: "女"},
					{StudentNo: "202408020205", Name: "马俊杰", Gender: "男"},
					{StudentNo: "202408020206", Name: "高婉宁", Gender: "女"},
				},
			},
			{
				cls: model.ClassGroup{Name: "数学与应用数学 2301 班", Grade: "2023级 · 数学与统计学院", Campus: "主校区（科学大道）", HeadTeacher: "周明华"},
				students: []model.Student{
					{StudentNo: "202302010101", Name: "顾承泽", Gender: "男"},
					{StudentNo: "202302010102", Name: "苏清禾", Gender: "女"},
					{StudentNo: "202302010103", Name: "叶知秋", Gender: "男"},
					{StudentNo: "202302010104", Name: "白语嫣", Gender: "女"},
					{StudentNo: "202302010105", Name: "程昱博", Gender: "男"},
					{StudentNo: "202302010106", Name: "蒋安琪", Gender: "女"},
				},
			},
			{
				cls: model.ClassGroup{Name: "汉语言文学 2401 班", Grade: "2024级 · 文学院", Campus: "南校区（大学路）", HeadTeacher: "李敏"},
				students: []model.Student{
					{StudentNo: "202401010101", Name: "刘子涵", Gender: "女"},
					{StudentNo: "202401010102", Name: "孙浩然", Gender: "男"},
					{StudentNo: "202401010103", Name: "吴欣怡", Gender: "女"},
					{StudentNo: "202401010104", Name: "郑博文", Gender: "男"},
					{StudentNo: "202401010105", Name: "何静姝", Gender: "女"},
					{StudentNo: "202401010106", Name: "冯子墨", Gender: "男"},
				},
			},
			{
				cls: model.ClassGroup{Name: "英语（翻译方向）2302 班", Grade: "2023级 · 外国语学院", Campus: "南校区（大学路）", HeadTeacher: "林婉清"},
				students: []model.Student{
					{StudentNo: "202303020201", Name: "谢佳宁", Gender: "女"},
					{StudentNo: "202303020202", Name: "罗景明", Gender: "男"},
					{StudentNo: "202303020203", Name: "梁思语", Gender: "女"},
					{StudentNo: "202303020204", Name: "彭宇轩", Gender: "男"},
					{StudentNo: "202303020205", Name: "曾可欣", Gender: "女"},
					{StudentNo: "202303020206", Name: "曹彦博", Gender: "男"},
				},
			},
			{
				cls: model.ClassGroup{Name: "法学与公共管理 2501 班", Grade: "2025级 · 法学院", Campus: "东校区（郑东新区）", HeadTeacher: "赵德胜"},
				students: []model.Student{
					{StudentNo: "202505010101", Name: "潘书瑶", Gender: "女"},
					{StudentNo: "202505010102", Name: "袁浩宇", Gender: "男"},
					{StudentNo: "202505010103", Name: "蔡明月", Gender: "女"},
					{StudentNo: "202505010104", Name: "丁奕辰", Gender: "男"},
					{StudentNo: "202505010105", Name: "魏嘉怡", Gender: "女"},
					{StudentNo: "202505010106", Name: "薛润泽", Gender: "男"},
				},
			},
		}
		for i := range classSeeds {
			c := classSeeds[i].cls
			if err := s.CreateClass(ctx, &c); err == nil {
				_, _ = s.BulkUpsertStudents(ctx, c.ID, classSeeds[i].students)
			}
		}
	}

	var rCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM classrooms`).Scan(&rCount); err == nil && rCount == 0 {
		rooms := []model.Classroom{
			{Name: "中楼 101 阶梯考场", Campus: "主校区（科学大道）", Building: "中心教学楼一层", Capacity: 60, SeatsPerRow: 10},
			{Name: "中楼 305 标准考场", Campus: "主校区（科学大道）", Building: "中心教学楼三层", Capacity: 30, SeatsPerRow: 6},
			{Name: "北核 204 标准化机房", Campus: "主校区（科学大道）", Building: "信息实验楼二层", Capacity: 48, SeatsPerRow: 8},
			{Name: "北核 208 标准化机房", Campus: "主校区（科学大道）", Building: "信息实验楼二层", Capacity: 48, SeatsPerRow: 8},
			{Name: "文科楼 202 标准考场", Campus: "南校区（大学路）", Building: "人文教学楼二层", Capacity: 36, SeatsPerRow: 6},
			{Name: "外语楼 401 语音机房", Campus: "南校区（大学路）", Building: "外语学院楼四层", Capacity: 42, SeatsPerRow: 7},
			{Name: "博雅楼 106 标准考场", Campus: "东校区（郑东新区）", Building: "博雅教学楼一层", Capacity: 30, SeatsPerRow: 6},
			{Name: "实训楼 302 综合机房", Campus: "东校区（郑东新区）", Building: "现代实训中心三层", Capacity: 54, SeatsPerRow: 9},
		}
		for i := range rooms {
			_ = s.CreateClassroom(ctx, &rooms[i])
		}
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
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, grade, campus, head_teacher, created_at FROM classes ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.ClassGroup, 0)
	for rows.Next() {
		var c model.ClassGroup
		if err := rows.Scan(&c.ID, &c.Name, &c.Grade, &c.Campus, &c.HeadTeacher, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) CreateClass(ctx context.Context, c *model.ClassGroup) error {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `INSERT INTO classes(name, grade, campus, head_teacher, created_at) VALUES(?,?,?,?,?)`,
		strings.TrimSpace(c.Name), strings.TrimSpace(c.Grade), strings.TrimSpace(c.Campus), strings.TrimSpace(c.HeadTeacher), now)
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
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, campus, building, capacity, seats_per_row, created_at FROM classrooms ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Classroom, 0)
	for rows.Next() {
		var r model.Classroom
		if err := rows.Scan(&r.ID, &r.Name, &r.Campus, &r.Building, &r.Capacity, &r.SeatsPerRow, &r.CreatedAt); err != nil {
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
	res, err := s.db.ExecContext(ctx, `INSERT INTO classrooms(name, campus, building, capacity, seats_per_row, created_at) VALUES(?,?,?,?,?,?)`,
		strings.TrimSpace(r.Name), strings.TrimSpace(r.Campus), strings.TrimSpace(r.Building), r.Capacity, r.SeatsPerRow, now)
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
