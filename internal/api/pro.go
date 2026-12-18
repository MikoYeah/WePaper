package api

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/MikoYeah/WePaper/internal/auth"
	"github.com/MikoYeah/WePaper/internal/importer"
	"github.com/MikoYeah/WePaper/internal/model"
	"github.com/MikoYeah/WePaper/internal/store"
	"github.com/MikoYeah/WePaper/internal/typst"
)

const mediaBaseDir = "./data/media"

var allowedMediaExts = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
	".svg":  "image/svg+xml",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
	".m4a":  "audio/mp4",
	".ogg":  "audio/ogg",
}

// --- Media Upload & Serving ---

func (s *Server) handleMediaUpload(w http.ResponseWriter, r *http.Request) {
	if err := os.MkdirAll(mediaBaseDir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "无法创建媒体目录")
		return
	}

	ct := r.Header.Get("Content-Type")
	var raw []byte
	var ext string

	if strings.HasPrefix(ct, "application/json") {
		var body struct {
			DataURL  string `json:"dataUrl"`
			Filename string `json:"filename"`
		}
		if err := decodeJSON(r, &body); err != nil || body.DataURL == "" {
			writeError(w, http.StatusBadRequest, "缺少图片数据")
			return
		}
		parts := strings.SplitN(body.DataURL, ",", 2)
		if len(parts) != 2 {
			writeError(w, http.StatusBadRequest, "DataURL 格式错误")
			return
		}
		var err error
		raw, err = base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			writeError(w, http.StatusBadRequest, "Base64 解码失败")
			return
		}
		ext = strings.ToLower(filepath.Ext(body.Filename))
		if ext == "" {
			if strings.Contains(parts[0], "png") {
				ext = ".png"
			} else if strings.Contains(parts[0], "webp") {
				ext = ".webp"
			} else {
				ext = ".jpg"
			}
		}
	} else {
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "文件过大或格式错误（上限 16MB）")
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, "缺少上传文件字段 file")
			return
		}
		defer f.Close()
		ext = strings.ToLower(filepath.Ext(hdr.Filename))
		raw, err = io.ReadAll(io.LimitReader(f, 16<<20))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "读取文件失败")
			return
		}
	}

	mimeType, ok := allowedMediaExts[ext]
	if !ok {
		writeError(w, http.StatusBadRequest, "不支持的文件类型（支持 PNG/JPG/WebP/SVG 及 MP3/WAV/M4A/OGG）")
		return
	}
	name := fmt.Sprintf("%d_%s%s", time.Now().UnixMilli(), auth.RandomToken(6), ext)
	dst := filepath.Join(mediaBaseDir, name)
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, "保存文件失败")
		return
	}
	kind := "image"
	if strings.HasPrefix(mimeType, "audio/") {
		kind = "audio"
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"url":  "/media/" + name,
		"name": name,
		"kind": kind,
		"size": len(raw),
	})
}

func (s *Server) handleServeMedia(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("name"))
	if name == "" || name == "." || name == "/" || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	mimeType, ok := allowedMediaExts[ext]
	if !ok {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(mediaBaseDir, name)
	data, err := os.ReadFile(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(data)
}

// --- AI Vision / OCR Exam Photo Import ---

func (s *Server) handleImportOCR(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(24 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "请上传试卷照片（总大小上限 24MB）")
		return
	}
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		if f, hdr, err := r.FormFile("file"); err == nil {
			_ = f.Close()
			files = append(files, hdr)
		}
	}
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, "请至少选择一张试卷照片")
		return
	}

	var images [][]byte
	var mimes []string
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(f, 8<<20))
		_ = f.Close()
		if len(b) == 0 {
			continue
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		mime := allowedMediaExts[ext]
		if !strings.HasPrefix(mime, "image/") {
			mime = "image/jpeg"
		}
		images = append(images, b)
		mimes = append(mimes, mime)
	}

	settings, _ := s.store.GetSettings(r.Context())
	parsed, err := importer.ExtractPaperFromImages(r.Context(), importer.VisionConfig{
		APIURL: settings.VisionAPIURL,
		APIKey: settings.VisionAPIKey,
		Model:  settings.VisionModel,
	}, images, mimes)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, parsed)
}

// --- OMR Scanned Paper Submission (creates a real Attempt with subjective crops!) ---

func (s *Server) handleOMRSubmit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PaperID     int64             `json:"paperId"`
		SessionID   int64             `json:"sessionId"`
		StudentName string            `json:"studentName"`
		StudentNo   string            `json:"studentNo"`
		Answers     map[string]string `json:"answers"`
		ScanImages  map[string]string `json:"scanImages"`
	}
	if err := decodeJSON(r, &body); err != nil || body.PaperID <= 0 || strings.TrimSpace(body.StudentName) == "" {
		writeError(w, http.StatusBadRequest, "请填写试卷与考生姓名")
		return
	}

	ctx := r.Context()
	paper, err := s.store.GetPaper(ctx, body.PaperID)
	if err != nil {
		writeError(w, http.StatusNotFound, "试卷不存在")
		return
	}

	// Ensure a valid ExamSession exists for this paper (reuse existing or auto-create a Paper-Scan session)
	sessionID := body.SessionID
	if sessionID <= 0 {
		sessions, _ := s.store.ListSessions(ctx)
		for _, es := range sessions {
			if es.PaperID == paper.ID {
				sessionID = es.ID
				break
			}
		}
		if sessionID <= 0 {
			es := model.ExamSession{
				PaperID:    paper.ID,
				Title:      paper.Title + "（纸质扫卡场次）",
				AccessCode: "OMR" + strings.ToUpper(auth.RandomToken(2)),
				Duration:   paper.Duration,
				Status:     "closed",
			}
			if err := s.store.CreateSession(ctx, &es); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			sessionID = es.ID
		}
	}

	allQs, _ := s.store.ListQuestions(ctx)
	qMap := make(map[int64]model.Question, len(allQs))
	for _, q := range allQs {
		qMap[q.ID] = q
	}

	if body.Answers == nil {
		body.Answers = map[string]string{}
	}
	var objScore float64
	hasSubj := false
	for idx, it := range paper.Items {
		q, ok := model.ResolveQuestion(it, qMap, idx)
		if !ok {
			continue
		}
		if q.Type == "short" {
			hasSubj = true
			continue
		}
		got := body.Answers[strconv.FormatInt(q.ID, 10)]
		if gradeObjective(q, got) {
			objScore += it.Score
		}
	}

	now := time.Now().UTC()
	gradingStatus := "graded"
	if hasSubj {
		gradingStatus = "pending"
	}
	stNo := strings.TrimSpace(body.StudentNo)
	if stNo == "" {
		stNo = "OMR-" + auth.RandomToken(3)
	}
	att := model.Attempt{
		Token:              "omr-" + auth.RandomToken(12),
		SessionID:          sessionID,
		PaperID:            paper.ID,
		StudentName:        strings.TrimSpace(body.StudentName),
		StudentNo:          stNo,
		Status:             "submitted",
		StartedAt:          now,
		DeadlineAt:         now,
		SubmittedAt:        &now,
		Answers:            body.Answers,
		ObjectiveScore:     objScore,
		OverrideScores:     map[string]float64{},
		SubjectiveScores:   map[string]float64{},
		SubjectiveComments: map[string]string{},
		ProctorEvents:      []model.ProctorEvent{},
		GradingStatus:      gradingStatus,
		Source:             "paper_scan",
		ScanImages:         body.ScanImages,
	}
	if err := s.store.CreateAttempt(ctx, &att); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, att)
}

// --- Paper Analytics (分数段 / 小题得分率 / 错题诊断) ---

func (s *Server) handlePaperAnalytics(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效试卷 ID")
		return
	}
	ctx := r.Context()
	paper, err := s.store.GetPaper(ctx, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "试卷不存在")
		return
	}
	allQs, _ := s.store.ListQuestions(ctx)
	qMap := make(map[int64]model.Question, len(allQs))
	for _, q := range allQs {
		qMap[q.ID] = q
	}
	allAttempts, _ := s.store.ListAttempts(ctx)
	var attempts []model.Attempt
	for _, a := range allAttempts {
		if a.PaperID == paper.ID && a.Status == "submitted" {
			attempts = append(attempts, a)
		}
	}

	var fullScore float64
	for _, it := range paper.Items {
		fullScore += it.Score
	}

	out := model.PaperAnalytics{
		PaperID:       paper.ID,
		PaperTitle:    paper.Title,
		FullScore:     fullScore,
		AttemptCount:  len(attempts),
		Buckets:       []model.ScoreBucket{{Label: "<60%"}, {Label: "60-69%"}, {Label: "70-79%"}, {Label: "80-89%"}, {Label: "≥90%"}},
		QuestionStats: make([]model.QuestionStat, 0, len(paper.Items)),
	}

	if len(attempts) > 0 {
		var sum float64
		minS := math.MaxFloat64
		maxS := -1.0
		passN, excN := 0, 0
		for _, a := range attempts {
			tot := a.ObjectiveScore
			for _, v := range a.SubjectiveScores {
				tot += v
			}
			sum += tot
			if tot > maxS {
				maxS = tot
			}
			if tot < minS {
				minS = tot
			}
			pct := 0.0
			if fullScore > 0 {
				pct = tot / fullScore * 100
			}
			if pct >= 60 {
				passN++
			}
			if pct >= 85 {
				excN++
			}
			switch {
			case pct < 60:
				out.Buckets[0].Count++
			case pct < 70:
				out.Buckets[1].Count++
			case pct < 80:
				out.Buckets[2].Count++
			case pct < 90:
				out.Buckets[3].Count++
			default:
				out.Buckets[4].Count++
			}
		}
		out.AvgScore = math.Round((sum/float64(len(attempts)))*10) / 10
		out.MaxScore = math.Round(maxS*10) / 10
		out.MinScore = math.Round(minS*10) / 10
		out.PassRate = math.Round(float64(passN)/float64(len(attempts))*1000) / 10
		out.ExcellentRate = math.Round(float64(excN)/float64(len(attempts))*1000) / 10
	}

	for idx, it := range paper.Items {
		q, ok := model.ResolveQuestion(it, qMap, idx)
		if !ok {
			continue
		}
		qKey := strconv.FormatInt(q.ID, 10)
		var scoreSum float64
		wrongN := 0
		for _, a := range attempts {
			var sc float64
			if q.Type == "short" {
				sc = a.SubjectiveScores[qKey]
			} else if ov, exists := a.OverrideScores[qKey]; exists {
				sc = ov
			} else if gradeObjective(q, a.Answers[qKey]) {
				sc = it.Score
			}
			scoreSum += sc
			if sc < it.Score*0.6 {
				wrongN++
			}
		}
		avg := 0.0
		acc := 0.0
		if len(attempts) > 0 {
			avg = math.Round((scoreSum/float64(len(attempts)))*10) / 10
			if it.Score > 0 {
				acc = math.Round((avg/it.Score)*1000) / 10
			}
		}
		out.QuestionStats = append(out.QuestionStats, model.QuestionStat{
			QuestionID: q.ID,
			Num:        idx + 1,
			Type:       q.Type,
			Section:    it.Section,
			Content:    q.Content,
			MaxScore:   it.Score,
			AvgScore:   avg,
			Accuracy:   acc,
			WrongCount: wrongN,
		})
	}

	writeJSON(w, http.StatusOK, out)
}

// --- Answer Sheet Typst & PDF Export ---

func (s *Server) handleExportAnswerSheetTypst(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效试卷 ID")
		return
	}
	paper, qMap, settings, err := s.loadPaperContext(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "试卷不存在")
		return
	}
	opt := parseAnswerSheetOpts(r)
	src := typst.GenerateAnswerSheetTypst(*paper, qMap, settings, r.URL.Query().Get("variant"), opt)
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="WePaper_%d_AnswerSheet.typ"`, paper.ID))
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(src))
}

func (s *Server) handleExportAnswerSheetPDF(w http.ResponseWriter, r *http.Request) {
	if !s.compiler.Available() {
		writeError(w, http.StatusServiceUnavailable, "服务器未安装 Typst CLI，请使用浏览器打印导出答题卡 PDF")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效试卷 ID")
		return
	}
	paper, qMap, settings, err := s.loadPaperContext(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "试卷不存在")
		return
	}
	src := typst.GenerateAnswerSheetTypst(*paper, qMap, settings, r.URL.Query().Get("variant"), parseAnswerSheetOpts(r))
	pdfBytes, err := s.compiler.CompilePDF(r.Context(), src)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="WePaper_%d_AnswerSheet.pdf"`, paper.ID))
	_, _ = w.Write(pdfBytes)
}

func parseAnswerSheetOpts(r *http.Request) typst.AnswerSheetOptions {
	digits, _ := strconv.Atoi(r.URL.Query().Get("digits"))
	essay, _ := strconv.Atoi(r.URL.Query().Get("essayChars"))
	lines, _ := strconv.Atoi(r.URL.Query().Get("englishLines"))
	return typst.AnswerSheetOptions{
		ExamNoDigits: digits,
		EssayChars:   essay,
		EnglishLines: lines,
		ShowWarn:     true,
	}
}

// --- Users & RBAC Handlers ---

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username    string   `json:"username"`
		DisplayName string   `json:"displayName"`
		Password    string   `json:"password"`
		Role        string   `json:"role"`
		Subjects    []string `json:"subjects"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Username) == "" || strings.TrimSpace(body.Password) == "" {
		writeError(w, http.StatusBadRequest, "请填写账号与初始密码")
		return
	}
	u := model.User{
		Username:     strings.TrimSpace(body.Username),
		DisplayName:  strings.TrimSpace(body.DisplayName),
		PasswordHash: auth.HashPassword(body.Password),
		Role:         body.Role,
		Subjects:     body.Subjects,
		Active:       true,
	}
	if u.DisplayName == "" {
		u.DisplayName = u.Username
	}
	if err := s.store.CreateUser(r.Context(), &u); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "该账号已存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效用户 ID")
		return
	}
	var body struct {
		DisplayName string   `json:"displayName"`
		Password    string   `json:"password"`
		Role        string   `json:"role"`
		Subjects    []string `json:"subjects"`
		Active      bool     `json:"active"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	u := model.User{
		ID:          id,
		DisplayName: strings.TrimSpace(body.DisplayName),
		Role:        body.Role,
		Subjects:    body.Subjects,
		Active:      body.Active,
	}
	if strings.TrimSpace(body.Password) != "" {
		u.PasswordHash = auth.HashPassword(body.Password)
	}
	if err := s.store.UpdateUser(r.Context(), &u); err != nil {
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效用户 ID")
		return
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		writeError(w, http.StatusBadRequest, "无法删除默认管理员或用户不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- Classes & Students Roster Handlers ---

func (s *Server) handleListClasses(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListClasses(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateClass(w http.ResponseWriter, r *http.Request) {
	var c model.ClassGroup
	if err := decodeJSON(r, &c); err != nil || strings.TrimSpace(c.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写班级名称")
		return
	}
	if err := s.store.CreateClass(r.Context(), &c); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "班级名称已存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleDeleteClass(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效班级 ID")
		return
	}
	if err := s.store.DeleteClass(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "班级不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListStudents(w http.ResponseWriter, r *http.Request) {
	classID, _ := strconv.ParseInt(r.URL.Query().Get("classId"), 10, 64)
	list, err := s.store.ListStudents(r.Context(), classID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateStudent(w http.ResponseWriter, r *http.Request) {
	var st model.Student
	if err := decodeJSON(r, &st); err != nil || st.ClassID <= 0 || strings.TrimSpace(st.StudentNo) == "" || strings.TrimSpace(st.Name) == "" {
		writeError(w, http.StatusBadRequest, "请填写班级、准考证号与姓名")
		return
	}
	if err := s.store.CreateStudent(r.Context(), &st); err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "该准考证号/学号已存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, st)
}

func (s *Server) handleBulkImportStudents(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClassID int64  `json:"classId"`
		Text    string `json:"text"` // CSV or TSV lines: studentNo,name,gender
	}
	if err := decodeJSON(r, &body); err != nil || body.ClassID <= 0 || strings.TrimSpace(body.Text) == "" {
		writeError(w, http.StatusBadRequest, "请选择班级并粘贴学生名单")
		return
	}
	var list []model.Student
	for _, rawLine := range strings.Split(strings.ReplaceAll(body.Text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "学号") || strings.HasPrefix(line, "准考证号") {
			continue
		}
		sep := ","
		if strings.Contains(line, "\t") {
			sep = "\t"
		} else if !strings.Contains(line, ",") && strings.Contains(line, " ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				gender := ""
				if len(fields) >= 3 {
					gender = fields[2]
				}
				list = append(list, model.Student{StudentNo: fields[0], Name: fields[1], Gender: gender})
			}
			continue
		}
		cols := strings.Split(line, sep)
		if len(cols) >= 2 {
			gender := ""
			if len(cols) >= 3 {
				gender = strings.TrimSpace(cols[2])
			}
			list = append(list, model.Student{
				StudentNo: strings.TrimSpace(cols[0]),
				Name:      strings.TrimSpace(cols[1]),
				Gender:    gender,
			})
		}
	}
	n, err := s.store.BulkUpsertStudents(r.Context(), body.ClassID, list)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": n})
}

func (s *Server) handleDeleteStudent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效学生 ID")
		return
	}
	if err := s.store.DeleteStudent(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "学生不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) loadPaperContext(ctx context.Context, paperID int64) (*model.Paper, map[int64]model.Question, model.Settings, error) {
	paper, err := s.store.GetPaper(ctx, paperID)
	if err != nil {
		return nil, nil, model.Settings{}, err
	}
	allQs, err := s.store.ListQuestions(ctx)
	if err != nil {
		return nil, nil, model.Settings{}, err
	}
	qMap := make(map[int64]model.Question, len(allQs))
	for _, q := range allQs {
		qMap[q.ID] = q
	}
	settings, _ := s.store.GetSettings(ctx)
	return paper, qMap, settings, nil
}

func gradeObjective(q model.Question, rawGot string) bool {
	got := normalizeAnswer(rawGot)
	exp := normalizeAnswer(q.Answer)
	if got == "" || exp == "" {
		return false
	}
	if q.Type == "fill" {
		gParts := strings.Split(strings.ReplaceAll(got, ";", "；"), "；")
		eParts := strings.Split(strings.ReplaceAll(exp, ";", "；"), "；")
		if len(gParts) != len(eParts) {
			return false
		}
		for i := range eParts {
			if strings.TrimSpace(gParts[i]) != strings.TrimSpace(eParts[i]) {
				return false
			}
		}
		return true
	}
	return got == exp
}
