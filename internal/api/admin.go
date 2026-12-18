package api

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/MikoYeah/WePaper/internal/auth"
	"github.com/MikoYeah/WePaper/internal/importer"
	"github.com/MikoYeah/WePaper/internal/model"
	"github.com/MikoYeah/WePaper/internal/store"
	"github.com/MikoYeah/WePaper/internal/typst"
)

// --- Auth ---

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.auth.ClaimsFromRequest(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":  ok,
		"user":           claims,
		"typstAvailable": s.compiler.Available(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	username := strings.TrimSpace(body.Username)
	if username == "" {
		username = "admin"
	}
	// Primary admin password override from WEPAPER_ADMIN_PASSWORD always works for "admin"
	if strings.EqualFold(username, "admin") && s.auth.VerifyPassword(body.Password) {
		claims := auth.Claims{UserID: 1, Username: "admin", DisplayName: "教务管理员", Role: "admin", Subjects: []string{"全学科"}}
		s.auth.SetCookieFor(w, r, claims)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": claims})
		return
	}
	u, err := s.store.GetUserByUsername(r.Context(), username)
	if err != nil || !u.Active || !auth.CheckPassword(body.Password, u.PasswordHash) {
		writeError(w, http.StatusUnauthorized, "账号或密码错误")
		return
	}
	claims := auth.Claims{UserID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role, Subjects: u.Subjects}
	s.auth.SetCookieFor(w, r, claims)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": claims})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Bootstrap & Reset ---

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	questions, err := s.store.ListQuestions(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	papers, err := s.store.ListPapers(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sessions, err := s.store.ListSessions(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	attempts, err := s.store.ListAttempts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	users, _ := s.store.ListUsers(ctx)
	classes, _ := s.store.ListClasses(ctx)
	classrooms, _ := s.store.ListClassrooms(ctx)
	students, _ := s.store.ListStudents(ctx, 0)
	currentUser, _ := s.auth.ClaimsFromRequest(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":       settings,
		"questions":      questions,
		"papers":         papers,
		"sessions":       sessions,
		"attempts":       attempts,
		"users":          users,
		"classes":        classes,
		"classrooms":     classrooms,
		"students":       students,
		"currentUser":    currentUser,
		"typstAvailable": s.compiler.Available(),
	})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetToSeed(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleBackupJSON(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Disposition", `attachment; filename="WePaper_Backup.json"`)
	s.handleBootstrap(w, r)
}

// --- Settings ---

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var st model.Settings
	if err := decodeJSON(r, &st); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := s.store.SaveSettings(r.Context(), st); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// --- Questions ---

func (s *Server) handleListQuestions(w http.ResponseWriter, r *http.Request) {
	qs, err := s.store.ListQuestions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, qs)
}

func (s *Server) handleCreateQuestion(w http.ResponseWriter, r *http.Request) {
	var q model.Question
	if err := decodeJSON(r, &q); err != nil || strings.TrimSpace(q.Content) == "" {
		writeError(w, http.StatusBadRequest, "题干不能为空")
		return
	}
	if q.Difficulty < 1 || q.Difficulty > 5 {
		q.Difficulty = 2
	}
	if err := s.store.CreateQuestion(r.Context(), &q); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, q)
}

func (s *Server) handleBulkCreateQuestions(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Questions []model.Question `json:"questions"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.Questions) == 0 {
		writeError(w, http.StatusBadRequest, "题目列表不能为空")
		return
	}
	created := make([]model.Question, 0, len(body.Questions))
	for i := range body.Questions {
		q := body.Questions[i]
		if strings.TrimSpace(q.Content) == "" {
			continue
		}
		if q.Difficulty < 1 || q.Difficulty > 5 {
			q.Difficulty = 2
		}
		if err := s.store.CreateQuestion(r.Context(), &q); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		created = append(created, q)
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateQuestion(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	var q model.Question
	if err := decodeJSON(r, &q); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	q.ID = id
	if err := s.store.UpdateQuestion(r.Context(), &q); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "试题不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) handleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	if err := s.store.DeleteQuestion(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "试题不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Papers & Typst / PDF Export ---

func (s *Server) handleListPapers(w http.ResponseWriter, r *http.Request) {
	ps, err := s.store.ListPapers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

func (s *Server) handleCreatePaper(w http.ResponseWriter, r *http.Request) {
	var p model.Paper
	if err := decodeJSON(r, &p); err != nil || strings.TrimSpace(p.Title) == "" {
		writeError(w, http.StatusBadRequest, "试卷标题不能为空")
		return
	}
	if p.Duration <= 0 {
		p.Duration = 60
	}
	if p.Layout.PageSize == "" {
		p.Layout.PageSize = "8K"
	}
	if err := s.store.CreatePaper(r.Context(), &p); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePaper(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	var p model.Paper
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	p.ID = id
	if err := s.store.UpdatePaper(r.Context(), &p); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "试卷不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeletePaper(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	if err := s.store.DeletePaper(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "试卷不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleImportPaperPreview parses an uploaded .docx/.txt/.md/.json file or raw text without saving yet.
func (s *Server) handleImportPaperPreview(w http.ResponseWriter, r *http.Request) {
	ct := r.Header.Get("Content-Type")
	var parsed *importer.ParsedPaper
	var err error

	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "文件读取失败")
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, "请选择要导入的试卷文件")
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, 16<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, "读取文件内容失败")
			return
		}
		parsed, err = importer.ParseFile(hdr.Filename, data)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	} else {
		var body struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		}
		if err = decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Text) == "" {
			writeError(w, http.StatusBadRequest, "请粘贴试卷内容")
			return
		}
		parsed = importer.ParsePlainText(body.Text, body.Title)
	}

	writeJSON(w, http.StatusOK, parsed)
}

// handleImportPaperCommit saves all parsed questions into the Question Bank and creates the Paper.
func (s *Server) handleImportPaperCommit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title    string                `json:"title"`
		Subtitle string                `json:"subtitle"`
		Duration int                   `json:"duration"`
		PageSize string                `json:"pageSize"`
		Subject  string                `json:"subject"`
		Items    []importer.ParsedItem `json:"items"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Title) == "" || len(body.Items) == 0 {
		writeError(w, http.StatusBadRequest, "试卷标题与题目列表不能为空")
		return
	}
	if body.Duration <= 0 {
		body.Duration = 120
	}
	if body.PageSize == "" {
		body.PageSize = "8K"
	}

	ctx := r.Context()
	settings, _ := s.store.GetSettings(ctx)
	paperItems := make([]model.PaperItem, 0, len(body.Items))
	createdQuestions := make([]model.Question, 0, len(body.Items))

	for _, it := range body.Items {
		if strings.TrimSpace(it.Content) == "" {
			continue
		}
		tags := it.Tags
		if body.Subject != "" {
			hasSubj := false
			for _, t := range tags {
				if t == body.Subject {
					hasSubj = true
					break
				}
			}
			if !hasSubj {
				tags = append([]string{body.Subject}, tags...)
			}
		}
		q := model.Question{
			Type:       it.Type,
			Content:    it.Content,
			Options:    it.Options,
			Answer:     it.Answer,
			Analysis:   it.Analysis,
			Difficulty: it.Difficulty,
			Tags:       tags,
		}
		if q.Difficulty < 1 || q.Difficulty > 5 {
			q.Difficulty = 2
		}
		if err := s.store.CreateQuestion(ctx, &q); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		createdQuestions = append(createdQuestions, q)
		paperItems = append(paperItems, model.PaperItem{
			QuestionID: q.ID,
			Section:    it.Section,
			Score:      it.Score,
			BlankLines: it.BlankLines,
		})
	}

	p := model.Paper{
		Title:    strings.TrimSpace(body.Title),
		Subtitle: strings.TrimSpace(body.Subtitle),
		Status:   "draft",
		Duration: body.Duration,
		Layout: model.PaperLayout{
			PageSize: body.PageSize, Mode: "student", ShowSeal: true, ShowScoreTable: true, ShowFooter: true, ShowNotice: true,
			SecretMark: settings.DefaultSecret, FontSize: "13px", LineHeight: "1.75", MarginMm: 18, AnswerStyle: "blank",
		},
		Items: paperItems,
	}
	if err := s.store.CreatePaper(ctx, &p); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"paper":     p,
		"questions": createdQuestions,
	})
}

func (s *Server) buildTypstForPaper(r *http.Request) (string, *model.Paper, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return "", nil, errors.New("无效试卷 ID")
	}
	ctx := r.Context()
	p, err := s.store.GetPaper(ctx, id)
	if err != nil {
		return "", nil, err
	}
	qs, err := s.store.ListQuestions(ctx)
	if err != nil {
		return "", nil, err
	}
	qMap := make(map[int64]model.Question, len(qs))
	for _, q := range qs {
		qMap[q.ID] = q
	}
	settings, _ := s.store.GetSettings(ctx)
	variant := r.URL.Query().Get("variant")
	return s.compiler.GenerateSource(*p, qMap, settings, variant), p, nil
}

func (s *Server) handleExportTypst(w http.ResponseWriter, r *http.Request) {
	src, p, err := s.buildTypstForPaper(r)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="WePaper_%d_%s.typ"`, p.ID, p.Layout.PageSize))
	}
	_, _ = w.Write([]byte(src))
}

func (s *Server) handleExportPDF(w http.ResponseWriter, r *http.Request) {
	src, p, err := s.buildTypstForPaper(r)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	pdfBytes, err := s.compiler.CompilePDF(r.Context(), src)
	if err != nil {
		if errors.Is(err, typst.ErrTypstUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "服务端未检测到 typst 引擎，请安装 typst 或使用浏览器打印")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="WePaper_%d_%s.pdf"`, p.ID, p.Layout.PageSize))
	_, _ = w.Write(pdfBytes)
}

// --- Sessions ---

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListSessions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var es model.ExamSession
	if err := decodeJSON(r, &es); err != nil || strings.TrimSpace(es.Title) == "" || strings.TrimSpace(es.AccessCode) == "" {
		writeError(w, http.StatusBadRequest, "场次名称与访问码不能为空")
		return
	}
	if es.Duration <= 0 {
		if p, err := s.store.GetPaper(r.Context(), es.PaperID); err == nil {
			es.Duration = p.Duration
		} else {
			es.Duration = 60
		}
	}
	if err := s.store.CreateSession(r.Context(), &es); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "访问码已被占用，请更换")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, es)
}

func (s *Server) handleUpdateSessionStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil || (body.Status != "active" && body.Status != "closed") {
		writeError(w, http.StatusBadRequest, "无效状态")
		return
	}
	if err := s.store.UpdateSessionStatus(r.Context(), id, body.Status); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	if err := s.store.DeleteSession(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Attempts, Grading & CSV ---

func (s *Server) handleListAttempts(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListAttempts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGradeAttempt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	var body struct {
		ObjectiveScore     *float64           `json:"objectiveScore"`
		OverrideScores     map[string]float64 `json:"overrideScores"`
		SubjectiveScores   map[string]float64 `json:"subjectiveScores"`
		SubjectiveComments map[string]string  `json:"subjectiveComments"`
		GradingStatus      string             `json:"gradingStatus"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	if body.OverrideScores == nil {
		body.OverrideScores = map[string]float64{}
	}
	if body.SubjectiveScores == nil {
		body.SubjectiveScores = map[string]float64{}
	}
	if body.SubjectiveComments == nil {
		body.SubjectiveComments = map[string]string{}
	}
	status := body.GradingStatus
	if status != "pending" && status != "graded" {
		status = "graded"
	}
	if err := s.store.SaveGrading(r.Context(), id, body.ObjectiveScore, body.OverrideScores, body.SubjectiveScores, body.SubjectiveComments, status); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, _ := s.store.GetAttempt(r.Context(), id)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListAttempts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="WePaper_Grades.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM for Excel
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"学号", "姓名", "状态", "提交时间", "客观题", "总分", "切屏次数", "阅卷状态"})
	for _, a := range list {
		sub := ""
		if a.SubmittedAt != nil {
			sub = a.SubmittedAt.Local().Format("2006-01-02 15:04")
		}
		_ = cw.Write([]string{
			a.StudentNo,
			a.StudentName,
			a.Status,
			sub,
			fmt.Sprintf("%.1f", a.ObjectiveScore),
			fmt.Sprintf("%.1f", a.TotalScore()),
			strconv.Itoa(a.SwitchCount),
			a.GradingStatus,
		})
	}
	cw.Flush()
}
