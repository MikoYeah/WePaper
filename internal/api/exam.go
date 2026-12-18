package api

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/MikoYeah/WePaper/internal/auth"
	"github.com/MikoYeah/WePaper/internal/model"
	"github.com/MikoYeah/WePaper/internal/store"
)

// handleExamInfo returns public session metadata for the candidate entry screen.
func (s *Server) handleExamInfo(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	sess, err := s.store.GetSessionByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "考试访问码无效")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	paper, err := s.store.GetPaper(r.Context(), sess.PaperID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "关联试卷不存在")
		return
	}
	settings, _ := s.store.GetSettings(r.Context())
	var totalScore float64
	for _, it := range paper.Items {
		totalScore += it.Score
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId":     sess.ID,
		"title":         sess.Title,
		"paperTitle":    paper.Title,
		"accessCode":    sess.AccessCode,
		"duration":      sess.Duration,
		"status":        sess.Status,
		"proctor":       sess.Proctor,
		"questionCount": len(paper.Items),
		"totalScore":      totalScore,
		"orgType":         settings.OrgType,
		"orgName":         settings.OrgName,
		"schoolShortName": settings.SchoolShortName,
		"schoolLogo":      settings.SchoolLogo,
	})
}

// handleExamStart creates or resumes a candidate attempt and returns sanitized questions (no answers!).
func (s *Server) handleExamStart(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var body struct {
		StudentName string `json:"studentName"`
		StudentNo   string `json:"studentNo"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.StudentName) == "" || strings.TrimSpace(body.StudentNo) == "" {
		writeError(w, http.StatusBadRequest, "请填写姓名与学号")
		return
	}

	ctx := r.Context()
	sess, err := s.store.GetSessionByCode(ctx, code)
	if err != nil {
		writeError(w, http.StatusNotFound, "考试访问码无效")
		return
	}
	if sess.Status != "active" {
		writeError(w, http.StatusForbidden, "该考试场次已关闭")
		return
	}
	paper, err := s.store.GetPaper(ctx, sess.PaperID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "试卷加载失败")
		return
	}

	// Resume existing attempt for same session + studentNo (supports refresh / reconnect)
	attempt, err := s.store.FindAttemptByStudent(ctx, sess.ID, body.StudentNo)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		now := time.Now().UTC()
		attempt = &model.Attempt{
			Token:       auth.RandomToken(20),
			SessionID:   sess.ID,
			PaperID:     paper.ID,
			StudentName: strings.TrimSpace(body.StudentName),
			StudentNo:   strings.TrimSpace(body.StudentNo),
			Status:      "in_progress",
			StartedAt:   now,
			DeadlineAt:  now.Add(time.Duration(sess.Duration) * time.Minute),
			Answers:     map[string]string{},
			GradingStatus: "pending",
		}
		if err := s.store.CreateAttempt(ctx, attempt); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else if attempt.Status == "submitted" {
		writeJSON(w, http.StatusOK, map[string]any{
			"alreadySubmitted": true,
			"objectiveScore":   attempt.ObjectiveScore,
			"submittedAt":      attempt.SubmittedAt,
		})
		return
	} else {
		// Single-device kick: rotate token on re-login so any previous device is automatically logged out
		newTok := auth.RandomToken(20)
		if err := s.store.RotateAttemptToken(ctx, attempt.ID, newTok); err == nil {
			attempt.Token = newTok
		}
	}

	// Build strictly sanitized question list (NO Answer, NO Analysis!)
	qs, err := s.store.ListQuestions(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	qMap := make(map[int64]model.Question, len(qs))
	for _, q := range qs {
		qMap[q.ID] = q
	}
	pubQuestions := make([]model.PublicQuestion, 0, len(paper.Items))
	for idx, it := range paper.Items {
		q, ok := model.ResolveQuestion(it, qMap, idx)
		if !ok {
			continue
		}
		pubQuestions = append(pubQuestions, model.PublicQuestion{
			ID:         q.ID,
			Type:       q.Type,
			Content:    q.Content,
			Options:    q.Options,
			Section:    it.Section,
			Score:      it.Score,
			BlankLines: it.BlankLines,
			AudioURL:   q.AudioURL,
			AudioLimit: q.AudioLimit,
		})
	}

	remainingSec := int(time.Until(attempt.DeadlineAt).Seconds())
	if remainingSec < 0 {
		remainingSec = 0
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"token":        attempt.Token,
		"studentName":  attempt.StudentName,
		"studentNo":    attempt.StudentNo,
		"paperTitle":   paper.Title,
		"proctor":      sess.Proctor,
		"answers":      attempt.Answers,
		"switchCount":  attempt.SwitchCount,
		"remainingSec": remainingSec,
		"questions":    pubQuestions,
	})
}

// handleExamSaveAnswer performs incremental per-question persistence.
func (s *Server) handleExamSaveAnswer(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	var body struct {
		QuestionID int64  `json:"questionId"`
		Answer     string `json:"answer"`
	}
	if err := decodeJSON(r, &body); err != nil || body.QuestionID <= 0 {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	ctx := r.Context()
	attempt, err := s.store.GetAttemptByToken(ctx, token)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{
			"kicked": true,
			"error":  "您的准考证号已在另一台设备登录，当前考场已自动下线",
		})
		return
	}
	if attempt.Status != "in_progress" {
		writeError(w, http.StatusConflict, "答卷已提交，无法修改")
		return
	}
	attempt.Answers[strconv.FormatInt(body.QuestionID, 10)] = body.Answer
	if err := s.store.UpdateAttemptAnswers(ctx, token, attempt.Answers); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "savedAt": time.Now().UTC()})
}

// handleExamProctorEvent records anti-cheat events (tab switches, copy attempts, etc.).
func (s *Server) handleExamProctorEvent(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	var body struct {
		Type string `json:"type"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Type == "" {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	cnt, err := s.store.AppendProctorEvent(r.Context(), token, model.ProctorEvent{
		Type:      body.Type,
		Timestamp: time.Now().UTC(),
	})
	if err != nil {
		writeError(w, http.StatusNotFound, "答题会话不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"switchCount": cnt})
}

// handleExamSubmit grades objective questions server-side and finalizes the attempt.
func (s *Server) handleExamSubmit(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	var body struct {
		Answers map[string]string `json:"answers"`
	}
	_ = decodeJSON(r, &body)

	ctx := r.Context()
	attempt, err := s.store.GetAttemptByToken(ctx, token)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{
			"kicked": true,
			"error":  "您的准考证号已在另一台设备登录，当前考场已自动下线",
		})
		return
	}
	if attempt.Status == "submitted" {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"objectiveScore": attempt.ObjectiveScore,
			"gradingStatus":  attempt.GradingStatus,
		})
		return
	}
	for k, v := range body.Answers {
		attempt.Answers[k] = v
	}

	paper, err := s.store.GetPaper(ctx, attempt.PaperID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "试卷加载失败")
		return
	}
	qs, err := s.store.ListQuestions(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	qMap := make(map[int64]model.Question, len(qs))
	for _, q := range qs {
		qMap[q.ID] = q
	}

	var objScore float64
	hasShort := false
	for idx, it := range paper.Items {
		q, ok := model.ResolveQuestion(it, qMap, idx)
		if !ok {
			continue
		}
		if q.Type == "short" {
			hasShort = true
			continue
		}
		u := normalizeAnswer(attempt.Answers[strconv.FormatInt(q.ID, 10)])
		a := normalizeAnswer(q.Answer)
		if u == "" {
			continue
		}
		if q.Type == "multiple" {
			if sameCommaSet(u, a) {
				objScore += it.Score
			}
		} else if q.Type == "fill" {
			// Support multi-blank partial credit split by '；' or ';'
			uParts := splitBlanks(u)
			aParts := splitBlanks(a)
			if len(aParts) > 1 {
				matched := 0
				for i, exp := range aParts {
					if i < len(uParts) && uParts[i] == exp {
						matched++
					}
				}
				if matched > 0 {
					objScore += float64(int((it.Score*float64(matched)/float64(len(aParts)))*10+0.5)) / 10
				}
			} else if u == a {
				objScore += it.Score
			}
		} else if u == a {
			objScore += it.Score
		}
	}

	now := time.Now().UTC()
	attempt.SubmittedAt = &now
	attempt.ObjectiveScore = objScore
	attempt.Status = "submitted"
	if hasShort {
		attempt.GradingStatus = "pending"
	} else {
		attempt.GradingStatus = "graded"
	}

	if err := s.store.SubmitAttempt(ctx, attempt); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"objectiveScore": attempt.ObjectiveScore,
		"gradingStatus":  attempt.GradingStatus,
	})
}

func splitBlanks(s string) []string {
	s = strings.ReplaceAll(s, "；", ";")
	parts := strings.Split(s, ";")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

func sameCommaSet(a, b string) bool {
	sa := splitClean(a)
	sb := splitClean(b)
	if len(sa) != len(sb) {
		return false
	}
	for i := range sa {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}

func splitClean(s string) []string {
	parts := strings.Split(s, ",")
	seen := map[string]struct{}{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			if _, ok := seen[p]; !ok {
				seen[p] = struct{}{}
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out
}
