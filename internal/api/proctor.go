package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MikoYeah/WePaper/internal/model"
)

// handleExamHeartbeat updates candidate online presence, checks single-device kick,
// and delivers live proctor warnings / force-submit / deadline extensions.
func (s *Server) handleExamHeartbeat(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	att, err := s.store.GetAttemptByToken(r.Context(), token)
	if err != nil {
		// Token no longer exists -> rotated by another device (single-device kick!)
		writeJSON(w, http.StatusConflict, map[string]any{
			"kicked": true,
			"error":  "您的准考证号已在另一台设备登录，当前考场已自动下线",
		})
		return
	}
	_ = s.store.TouchAttemptHeartbeat(r.Context(), token)
	sess, _ := s.store.GetSession(r.Context(), att.SessionID)
	broadcastMsg := ""
	if sess != nil {
		broadcastMsg = sess.BroadcastMsg
	}
	rem := int(time.Until(att.DeadlineAt).Seconds())
	if rem < 0 {
		rem = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"status":         att.Status,
		"forceSubmitted": att.ForceSubmitted,
		"objectiveScore": att.ObjectiveScore,
		"remainingSec":   rem,
		"warningMsg":     att.WarningMsg,
		"broadcastMsg":   broadcastMsg,
	})
}

// handleSessionMonitor returns a live classroom snapshot for the Proctor Dashboard.
func (s *Server) handleSessionMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效场次 ID")
		return
	}
	ctx := r.Context()
	sess, err := s.store.GetSession(ctx, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "考试场次不存在")
		return
	}
	paper, err := s.store.GetPaper(ctx, sess.PaperID)
	if err != nil {
		writeError(w, http.StatusNotFound, "关联试卷不存在")
		return
	}
	allAtts, err := s.store.ListAttempts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	type seatInfo struct {
		ID             int64                `json:"id"`
		StudentName    string               `json:"studentName"`
		StudentNo      string               `json:"studentNo"`
		Status         string               `json:"status"` // in_progress | submitted
		Online         bool                 `json:"online"`
		AnsweredCount  int                  `json:"answeredCount"`
		TotalQuestions int                  `json:"totalQuestions"`
		RemainingSec   int                  `json:"remainingSec"`
		SwitchCount    int                  `json:"switchCount"`
		ProctorEvents  []model.ProctorEvent `json:"proctorEvents"`
		ObjectiveScore float64              `json:"objectiveScore"`
		WarningMsg     string               `json:"warningMsg"`
		ForceSubmitted bool                 `json:"forceSubmitted"`
		StartedAt      time.Time            `json:"startedAt"`
		SubmittedAt    *time.Time           `json:"submittedAt,omitempty"`
	}

	now := time.Now().UTC()
	seats := make([]seatInfo, 0)
	inProgressN, submittedN, alertN, onlineN := 0, 0, 0, 0
	for _, a := range allAtts {
		if a.SessionID != sess.ID {
			continue
		}
		ansN := 0
		for _, v := range a.Answers {
			if strings.TrimSpace(v) != "" {
				ansN++
			}
		}
		rem := int(time.Until(a.DeadlineAt).Seconds())
		if rem < 0 {
			rem = 0
		}
		online := a.Status == "in_progress" && ((a.LastHeartbeat != nil && now.Sub(*a.LastHeartbeat) <= 22*time.Second) || now.Sub(a.StartedAt) <= 22*time.Second)
		if a.Status == "submitted" {
			submittedN++
		} else {
			inProgressN++
			if online {
				onlineN++
			}
		}
		if a.SwitchCount > 0 {
			alertN++
		}
		seats = append(seats, seatInfo{
			ID:             a.ID,
			StudentName:    a.StudentName,
			StudentNo:      a.StudentNo,
			Status:         a.Status,
			Online:         online,
			AnsweredCount:  ansN,
			TotalQuestions: len(paper.Items),
			RemainingSec:   rem,
			SwitchCount:    a.SwitchCount,
			ProctorEvents:  a.ProctorEvents,
			ObjectiveScore: a.ObjectiveScore,
			WarningMsg:     a.WarningMsg,
			ForceSubmitted: a.ForceSubmitted,
			StartedAt:      a.StartedAt,
			SubmittedAt:    a.SubmittedAt,
		})
	}

	absent := make([]model.Student, 0)
	if sess.ClassID > 0 {
		seenNo := map[string]bool{}
		for _, s := range seats {
			seenNo[s.StudentNo] = true
		}
		roster, _ := s.store.ListStudents(ctx, sess.ClassID)
		for _, st := range roster {
			if !seenNo[st.StudentNo] {
				absent = append(absent, st)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"session":        sess,
		"paperTitle":     paper.Title,
		"questionCount":  len(paper.Items),
		"absentStudents": absent,
		"stats": map[string]int{
			"total":      len(seats),
			"inProgress": inProgressN,
			"online":     onlineN,
			"submitted":  submittedN,
			"alerts":     alertN,
			"absent":     len(absent),
		},
		"seats": seats,
	})
}

func (s *Server) handleWarnAttempt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效答卷 ID")
		return
	}
	var body struct {
		Message string `json:"message"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.Message) == "" {
		writeError(w, http.StatusBadRequest, "请输入警告内容")
		return
	}
	if err := s.store.SetAttemptWarning(r.Context(), id, strings.TrimSpace(body.Message)); err != nil {
		writeError(w, http.StatusNotFound, "答卷不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleExtendAttempt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效答卷 ID")
		return
	}
	var body struct {
		Minutes int `json:"minutes"`
	}
	_ = decodeJSON(r, &body)
	if body.Minutes <= 0 {
		body.Minutes = 10
	}
	att, err := s.store.GetAttempt(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "答卷不存在")
		return
	}
	base := att.DeadlineAt
	if base.Before(time.Now().UTC()) {
		base = time.Now().UTC()
	}
	newDeadline := base.Add(time.Duration(body.Minutes) * time.Minute)
	if err := s.store.ExtendAttemptDeadline(r.Context(), id, newDeadline); err != nil {
		writeError(w, http.StatusBadRequest, "仅可为进行中的考卷延时")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deadlineAt": newDeadline})
}

func (s *Server) forceSubmitOne(ctx context.Context, att *model.Attempt) error {
	if att.Status == "submitted" {
		return nil
	}
	paper, qMap, _, err := s.loadPaperContext(ctx, att.PaperID)
	if err != nil {
		return err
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
		if gradeObjective(q, att.Answers[strconv.FormatInt(q.ID, 10)]) {
			objScore += it.Score
		}
	}
	now := time.Now().UTC()
	att.SubmittedAt = &now
	att.ObjectiveScore = objScore
	att.GradingStatus = "graded"
	if hasSubj {
		att.GradingStatus = "pending"
	}
	if err := s.store.SubmitAttempt(ctx, att); err != nil {
		return err
	}
	return s.store.MarkAttemptForceSubmitted(ctx, att.ID)
}

func (s *Server) handleForceSubmitAttempt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效答卷 ID")
		return
	}
	att, err := s.store.GetAttempt(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "答卷不存在")
		return
	}
	if err := s.forceSubmitOne(r.Context(), att); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "objectiveScore": att.ObjectiveScore})
}

func (s *Server) handleForceSubmitAll(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效场次 ID")
		return
	}
	ctx := r.Context()
	allAtts, err := s.store.ListAttempts(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	count := 0
	for i := range allAtts {
		if allAtts[i].SessionID == id && allAtts[i].Status == "in_progress" {
			if err := s.forceSubmitOne(ctx, &allAtts[i]); err == nil {
				count++
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "forceSubmitted": count})
}
