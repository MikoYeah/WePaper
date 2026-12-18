package api

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/MikoYeah/WePaper/internal/auth"
	"github.com/MikoYeah/WePaper/internal/model"
	"github.com/MikoYeah/WePaper/internal/store"
)

const backupDir = "./data/backups"

// --- Classrooms CRUD & Export ---

func (s *Server) handleListClassrooms(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListClassrooms(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateClassroom(w http.ResponseWriter, r *http.Request) {
	var cr model.Classroom
	if err := decodeJSON(r, &cr); err != nil || strings.TrimSpace(cr.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写考场教室名称")
		return
	}
	if err := s.store.CreateClassroom(r.Context(), &cr); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "该教室名称已存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, cr)
}

func (s *Server) handleDeleteClassroom(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效教室 ID")
		return
	}
	if err := s.store.DeleteClassroom(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "教室不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleExportClassroomsCSV(w http.ResponseWriter, r *http.Request) {
	list, _ := s.store.ListClassrooms(r.Context())
	st, _ := s.store.GetSettings(r.Context())
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="wepaper_classrooms.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	if st.OrgType == "enterprise" {
		_ = cw.Write([]string{"培训室/考场名称", "所属职场", "楼宇/位置", "总座位数", "每行座位数"})
	} else {
		_ = cw.Write([]string{"教室名称", "所属校区", "所属楼栋", "总座位数", "每行座位数"})
	}
	for _, cr := range list {
		_ = cw.Write([]string{cr.Name, cr.Campus, cr.Building, strconv.Itoa(cr.Capacity), strconv.Itoa(cr.SeatsPerRow)})
	}
	cw.Flush()
}

// --- Students & Staff CSV Export + Bulk Staff Import ---

func (s *Server) handleExportStudentsCSV(w http.ResponseWriter, r *http.Request) {
	classID, _ := strconv.ParseInt(r.URL.Query().Get("classId"), 10, 64)
	classes, _ := s.store.ListClasses(r.Context())
	stCfg, _ := s.store.GetSettings(r.Context())
	cMap := map[int64]model.ClassGroup{}
	for _, c := range classes {
		cMap[c.ID] = c
	}
	list, _ := s.store.ListStudents(r.Context(), classID)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="wepaper_students.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	if stCfg.OrgType == "enterprise" {
		_ = cw.Write([]string{"工号/考生编号", "姓名", "性别", "所属职场", "部门", "团队/培训班"})
	} else {
		_ = cw.Write([]string{"准考证号/学号", "姓名", "性别", "所属校区", "院系/年级", "班级"})
	}
	for _, st := range list {
		c := cMap[st.ClassID]
		_ = cw.Write([]string{st.StudentNo, st.Name, st.Gender, c.Campus, c.Grade, c.Name})
	}
	cw.Flush()
}

func (s *Server) handleExportUsersCSV(w http.ResponseWriter, r *http.Request) {
	list, _ := s.store.ListUsers(r.Context())
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="wepaper_staff.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"登录账号", "姓名", "角色", "负责学科", "状态"})
	for _, u := range list {
		st := "正常"
		if !u.Active {
			st = "停用"
		}
		_ = cw.Write([]string{u.Username, u.DisplayName, u.Role, strings.Join(u.Subjects, " / "), st})
	}
	cw.Flush()
}

func (s *Server) handleBulkImportUsers(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"` // username,displayName,password,role,subjects
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeError(w, http.StatusBadRequest, "请粘贴教职工名单")
		return
	}
	imported := 0
	for _, raw := range strings.Split(strings.ReplaceAll(body.Text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "账号") || strings.HasPrefix(line, "登录账号") {
			continue
		}
		sep := ","
		if strings.Contains(line, "\t") {
			sep = "\t"
		}
		cols := strings.Split(line, sep)
		if len(cols) < 2 {
			continue
		}
		uname := strings.TrimSpace(cols[0])
		dname := strings.TrimSpace(cols[1])
		pwd := "teacher123"
		role := "teacher"
		var subjects []string
		if len(cols) >= 3 && strings.TrimSpace(cols[2]) != "" {
			pwd = strings.TrimSpace(cols[2])
		}
		if len(cols) >= 4 && strings.TrimSpace(cols[3]) != "" {
			rStr := strings.TrimSpace(cols[3])
			if rStr == "admin" || rStr == "管理员" {
				role = "admin"
			} else if rStr == "grader" || rStr == "阅卷员" {
				role = "grader"
			}
		}
		if len(cols) >= 5 && strings.TrimSpace(cols[4]) != "" {
			for _, sub := range strings.Split(strings.ReplaceAll(cols[4], "、", "/"), "/") {
				if v := strings.TrimSpace(sub); v != "" {
					subjects = append(subjects, v)
				}
			}
		}
		u := model.User{
			Username:     uname,
			DisplayName:  dname,
			PasswordHash: auth.HashPassword(pwd),
			Role:         role,
			Subjects:     subjects,
			Active:       true,
		}
		if err := s.store.CreateUser(r.Context(), &u); err == nil {
			imported++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": imported})
}

// --- Session Whole-Room Broadcast & Proctor Audit Report CSV ---

func (s *Server) handleSessionBroadcast(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效场次 ID")
		return
	}
	var body struct {
		Message string `json:"message"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.store.SetSessionBroadcast(r.Context(), id, strings.TrimSpace(body.Message)); err != nil {
		writeError(w, http.StatusNotFound, "场次不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleExportSessionReportCSV(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效场次 ID")
		return
	}
	ctx := r.Context()
	sess, err := s.store.GetSession(ctx, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "场次不存在")
		return
	}
	allAtts, _ := s.store.ListAttempts(ctx)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="proctor_report_%s.csv"`, sess.AccessCode))
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"准考证号", "姓名", "状态", "入场时间", "交卷时间", "客观分", "切屏/异常次数", "是否强收", "异常事件明细"})
	seen := map[string]bool{}
	for _, a := range allAtts {
		if a.SessionID != sess.ID {
			continue
		}
		seen[a.StudentNo] = true
		subStr := "未交卷"
		if a.SubmittedAt != nil {
			subStr = a.SubmittedAt.Local().Format("2006-01-02 15:04:05")
		}
		evParts := make([]string, 0, len(a.ProctorEvents))
		for _, ev := range a.ProctorEvents {
			evParts = append(evParts, ev.Type+"@"+ev.Timestamp.Local().Format("15:04:05"))
		}
		force := "否"
		if a.ForceSubmitted {
			force = "是"
		}
		_ = cw.Write([]string{
			a.StudentNo, a.StudentName, a.Status,
			a.StartedAt.Local().Format("2006-01-02 15:04:05"), subStr,
			fmt.Sprintf("%.1f", a.ObjectiveScore), strconv.Itoa(a.SwitchCount), force, strings.Join(evParts, "; "),
		})
	}
	// Append absent students if session is bound to a class
	if sess.ClassID > 0 {
		roster, _ := s.store.ListStudents(ctx, sess.ClassID)
		for _, st := range roster {
			if !seen[st.StudentNo] {
				_ = cw.Write([]string{st.StudentNo, st.Name, "缺考/未入场", "", "", "0", "0", "否", ""})
			}
		}
	}
	cw.Flush()
}

// --- SQLite Automated Hot Backups (Keep 7 Snapshots) ---

func (s *Server) CreateBackupSnapshot(r *http.Request) (string, error) {
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("wepaper_%s.db", time.Now().Format("20060102_150405"))
	dst := filepath.Join(backupDir, name)
	if err := s.store.BackupToFile(r.Context(), dst); err != nil {
		return "", err
	}
	pruneOldBackups(7)
	return name, nil
}

func pruneOldBackups(keep int) {
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".db") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > keep {
		_ = os.Remove(filepath.Join(backupDir, names[0]))
		names = names[1:]
	}
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	_ = os.MkdirAll(backupDir, 0o755)
	entries, _ := os.ReadDir(backupDir)
	type item struct {
		Name    string    `json:"name"`
		Size    int64     `json:"size"`
		ModTime time.Time `json:"modTime"`
	}
	out := make([]item, 0)
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".db") {
			if info, err := e.Info(); err == nil {
				out = append(out, item{Name: e.Name(), Size: info.Size(), ModTime: info.ModTime()})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreateBackupNow(w http.ResponseWriter, r *http.Request) {
	name, err := s.CreateBackupSnapshot(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"name": name})
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("name"))
	if !strings.HasSuffix(name, ".db") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(filepath.Join(backupDir, name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	_, _ = w.Write(data)
}
