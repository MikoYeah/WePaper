package api

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"github.com/MikoYeah/WePaper/internal/auth"
	"github.com/MikoYeah/WePaper/internal/store"
	"github.com/MikoYeah/WePaper/internal/typst"
)

type Server struct {
	store    store.Store
	auth     *auth.Manager
	compiler *typst.Compiler
	webFS    fs.FS
}

func NewServer(st store.Store, am *auth.Manager, comp *typst.Compiler, webFS fs.FS) *Server {
	return &Server{
		store:    st,
		auth:     am,
		compiler: comp,
		webFS:    webFS,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Health check (for load balancers / K8s probes)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":         "ok",
			"typstAvailable": s.compiler.Available(),
		})
	})

	// Auth endpoints
	mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)

	// Admin endpoints (protected)
	mux.HandleFunc("GET /api/bootstrap", s.requireAdmin(s.handleBootstrap))
	mux.HandleFunc("GET /api/backup.json", s.requireAdmin(s.handleBackupJSON))
	mux.HandleFunc("POST /api/reset", s.requireAdmin(s.handleReset))

	mux.HandleFunc("GET /api/settings", s.requireAdmin(s.handleGetSettings))
	mux.HandleFunc("PUT /api/settings", s.requireAdmin(s.handleSaveSettings))

	mux.HandleFunc("GET /api/questions", s.requireAdmin(s.handleListQuestions))
	mux.HandleFunc("POST /api/questions", s.requireAdmin(s.handleCreateQuestion))
	mux.HandleFunc("POST /api/questions/bulk", s.requireAdmin(s.handleBulkCreateQuestions))
	mux.HandleFunc("PUT /api/questions/{id}", s.requireAdmin(s.handleUpdateQuestion))
	mux.HandleFunc("DELETE /api/questions/{id}", s.requireAdmin(s.handleDeleteQuestion))

	mux.HandleFunc("GET /api/papers", s.requireAdmin(s.handleListPapers))
	mux.HandleFunc("POST /api/papers", s.requireAdmin(s.handleCreatePaper))
	mux.HandleFunc("POST /api/papers/import/preview", s.requireAdmin(s.handleImportPaperPreview))
	mux.HandleFunc("POST /api/papers/import/commit", s.requireAdmin(s.handleImportPaperCommit))
	mux.HandleFunc("PUT /api/papers/{id}", s.requireAdmin(s.handleUpdatePaper))
	mux.HandleFunc("DELETE /api/papers/{id}", s.requireAdmin(s.handleDeletePaper))
	mux.HandleFunc("GET /api/papers/{id}/typst", s.requireAdmin(s.handleExportTypst))
	mux.HandleFunc("GET /api/papers/{id}/pdf", s.requireAdmin(s.handleExportPDF))
	mux.HandleFunc("GET /api/papers/{id}/answersheet/typst", s.requireAdmin(s.handleExportAnswerSheetTypst))
	mux.HandleFunc("GET /api/papers/{id}/answersheet/pdf", s.requireAdmin(s.handleExportAnswerSheetPDF))
	mux.HandleFunc("GET /api/papers/{id}/analytics", s.requireAdmin(s.handlePaperAnalytics))

	// Media upload & public serving (images for stems/OMR crops, audio for listening)
	mux.HandleFunc("POST /api/media/upload", s.requireAdmin(s.handleMediaUpload))
	mux.HandleFunc("GET /media/{name}", s.handleServeMedia)

	// Vision / OCR exam photo import & OMR scanned answer-sheet submission
	mux.HandleFunc("POST /api/import/ocr", s.requireAdmin(s.handleImportOCR))
	mux.HandleFunc("POST /api/omr/submit", s.requireAdmin(s.handleOMRSubmit))

	// Users & RBAC (Admin only for mutations)
	mux.HandleFunc("GET /api/users", s.requireAdmin(s.handleListUsers))
	mux.HandleFunc("GET /api/users/export.csv", s.requireAdmin(s.handleExportUsersCSV))
	mux.HandleFunc("POST /api/users/import", s.requireRole("admin", s.handleBulkImportUsers))
	mux.HandleFunc("POST /api/users", s.requireRole("admin", s.handleCreateUser))
	mux.HandleFunc("PUT /api/users/{id}", s.requireRole("admin", s.handleUpdateUser))
	mux.HandleFunc("DELETE /api/users/{id}", s.requireRole("admin", s.handleDeleteUser))

	// Classes, Classrooms & Students Roster
	mux.HandleFunc("GET /api/classes", s.requireAdmin(s.handleListClasses))
	mux.HandleFunc("POST /api/classes", s.requireAdmin(s.handleCreateClass))
	mux.HandleFunc("DELETE /api/classes/{id}", s.requireAdmin(s.handleDeleteClass))
	mux.HandleFunc("GET /api/classrooms", s.requireAdmin(s.handleListClassrooms))
	mux.HandleFunc("POST /api/classrooms", s.requireAdmin(s.handleCreateClassroom))
	mux.HandleFunc("DELETE /api/classrooms/{id}", s.requireAdmin(s.handleDeleteClassroom))
	mux.HandleFunc("GET /api/classrooms/export.csv", s.requireAdmin(s.handleExportClassroomsCSV))
	mux.HandleFunc("GET /api/students", s.requireAdmin(s.handleListStudents))
	mux.HandleFunc("GET /api/students/export.csv", s.requireAdmin(s.handleExportStudentsCSV))
	mux.HandleFunc("POST /api/students", s.requireAdmin(s.handleCreateStudent))
	mux.HandleFunc("POST /api/students/import", s.requireAdmin(s.handleBulkImportStudents))
	mux.HandleFunc("DELETE /api/students/{id}", s.requireAdmin(s.handleDeleteStudent))

	// SQLite Automated Hot Backups
	mux.HandleFunc("GET /api/backups", s.requireAdmin(s.handleListBackups))
	mux.HandleFunc("POST /api/backups/now", s.requireAdmin(s.handleCreateBackupNow))
	mux.HandleFunc("GET /api/backups/{name}", s.requireAdmin(s.handleDownloadBackup))

	mux.HandleFunc("GET /api/sessions", s.requireAdmin(s.handleListSessions))
	mux.HandleFunc("POST /api/sessions", s.requireAdmin(s.handleCreateSession))
	mux.HandleFunc("GET /api/sessions/{id}/monitor", s.requireAdmin(s.handleSessionMonitor))
	mux.HandleFunc("POST /api/sessions/{id}/broadcast", s.requireAdmin(s.handleSessionBroadcast))
	mux.HandleFunc("GET /api/sessions/{id}/report.csv", s.requireAdmin(s.handleExportSessionReportCSV))
	mux.HandleFunc("POST /api/sessions/{id}/force-submit-all", s.requireAdmin(s.handleForceSubmitAll))
	mux.HandleFunc("PATCH /api/sessions/{id}/status", s.requireAdmin(s.handleUpdateSessionStatus))
	mux.HandleFunc("DELETE /api/sessions/{id}", s.requireAdmin(s.handleDeleteSession))

	mux.HandleFunc("GET /api/attempts", s.requireAdmin(s.handleListAttempts))
	mux.HandleFunc("PUT /api/attempts/{id}/grade", s.requireAdmin(s.handleGradeAttempt))
	mux.HandleFunc("POST /api/attempts/{id}/warn", s.requireAdmin(s.handleWarnAttempt))
	mux.HandleFunc("POST /api/attempts/{id}/extend", s.requireAdmin(s.handleExtendAttempt))
	mux.HandleFunc("POST /api/attempts/{id}/force-submit", s.requireAdmin(s.handleForceSubmitAttempt))
	mux.HandleFunc("GET /api/attempts/export.csv", s.requireAdmin(s.handleExportCSV))

	// Public Candidate Exam API (strictly sanitized — never returns answers/analysis)
	mux.HandleFunc("GET /api/exam/{code}", s.handleExamInfo)
	mux.HandleFunc("POST /api/exam/{code}/start", s.handleExamStart)
	mux.HandleFunc("POST /api/exam/attempts/{token}/heartbeat", s.handleExamHeartbeat)
	mux.HandleFunc("PATCH /api/exam/attempts/{token}/answer", s.handleExamSaveAnswer)
	mux.HandleFunc("POST /api/exam/attempts/{token}/proctor", s.handleExamProctorEvent)
	mux.HandleFunc("POST /api/exam/attempts/{token}/submit", s.handleExamSubmit)

	// Frontend routes
	mux.HandleFunc("GET /exam/{code}", s.serveWebFile("exam.html"))
	mux.HandleFunc("GET /exam", s.serveWebFile("exam.html"))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		s.serveWebFile("index.html")(w, r)
	})

	return securityHeaders(mux)
}

func (s *Server) serveWebFile(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(s.webFS, name)
		if err != nil {
			http.Error(w, "asset not found", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(data)
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.IsAuthenticated(r) {
			writeError(w, http.StatusUnauthorized, "未登录或会话已过期")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireRole(role string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := s.auth.ClaimsFromRequest(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "未登录或会话已过期")
			return
		}
		if claims.Role != role && claims.Role != "admin" {
			writeError(w, http.StatusForbidden, "当前账号无此操作权限")
			return
		}
		next(w, r)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4<<20))
	return dec.Decode(dst)
}

func normalizeAnswer(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}
