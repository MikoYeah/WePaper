package store

import (
	"context"
	"errors"
	"time"

	"github.com/MikoYeah/WePaper/internal/model"
)

var (
	ErrNotFound = errors.New("record not found")
	ErrConflict = errors.New("record conflict")
)

// Store defines the persistence contract.
// SQLite is the default single-binary implementation; PostgreSQL can implement
// this exact interface for multi-node horizontal scaling without touching handlers.
type Store interface {
	Close() error

	// Settings
	GetSettings(ctx context.Context) (model.Settings, error)
	SaveSettings(ctx context.Context, s model.Settings) error

	// Questions
	ListQuestions(ctx context.Context) ([]model.Question, error)
	GetQuestion(ctx context.Context, id int64) (*model.Question, error)
	CreateQuestion(ctx context.Context, q *model.Question) error
	UpdateQuestion(ctx context.Context, q *model.Question) error
	DeleteQuestion(ctx context.Context, id int64) error

	// Papers
	ListPapers(ctx context.Context) ([]model.Paper, error)
	GetPaper(ctx context.Context, id int64) (*model.Paper, error)
	CreatePaper(ctx context.Context, p *model.Paper) error
	UpdatePaper(ctx context.Context, p *model.Paper) error
	DeletePaper(ctx context.Context, id int64) error

	// Exam Sessions
	ListSessions(ctx context.Context) ([]model.ExamSession, error)
	GetSession(ctx context.Context, id int64) (*model.ExamSession, error)
	GetSessionByCode(ctx context.Context, code string) (*model.ExamSession, error)
	CreateSession(ctx context.Context, s *model.ExamSession) error
	UpdateSessionStatus(ctx context.Context, id int64, status string) error
	SetSessionBroadcast(ctx context.Context, id int64, msg string) error
	DeleteSession(ctx context.Context, id int64) error

	// Attempts (Candidate submissions & live state)
	ListAttempts(ctx context.Context) ([]model.Attempt, error)
	GetAttempt(ctx context.Context, id int64) (*model.Attempt, error)
	GetAttemptByToken(ctx context.Context, token string) (*model.Attempt, error)
	FindAttemptByStudent(ctx context.Context, sessionID int64, studentNo string) (*model.Attempt, error)
	CreateAttempt(ctx context.Context, a *model.Attempt) error
	UpdateAttemptAnswers(ctx context.Context, token string, answers map[string]string) error
	AppendProctorEvent(ctx context.Context, token string, ev model.ProctorEvent) (int, error)
	SubmitAttempt(ctx context.Context, a *model.Attempt) error
	SaveGrading(ctx context.Context, id int64, objectiveScore *float64, overrideScores map[string]float64, scores map[string]float64, comments map[string]string, gradingStatus string) error
	RotateAttemptToken(ctx context.Context, id int64, newToken string) error
	TouchAttemptHeartbeat(ctx context.Context, token string) error
	SetAttemptWarning(ctx context.Context, id int64, msg string) error
	ExtendAttemptDeadline(ctx context.Context, id int64, newDeadline time.Time) error
	MarkAttemptForceSubmitted(ctx context.Context, id int64) error

	// Users & RBAC
	ListUsers(ctx context.Context) ([]model.User, error)
	GetUserByUsername(ctx context.Context, username string) (*model.User, error)
	CreateUser(ctx context.Context, u *model.User) error
	UpdateUser(ctx context.Context, u *model.User) error
	DeleteUser(ctx context.Context, id int64) error

	// Classes & Students Roster
	ListClasses(ctx context.Context) ([]model.ClassGroup, error)
	CreateClass(ctx context.Context, c *model.ClassGroup) error
	DeleteClass(ctx context.Context, id int64) error
	ListStudents(ctx context.Context, classID int64) ([]model.Student, error)
	CreateStudent(ctx context.Context, st *model.Student) error
	BulkUpsertStudents(ctx context.Context, classID int64, list []model.Student) (int, error)
	DeleteStudent(ctx context.Context, id int64) error

	// Classrooms (考场教室)
	ListClassrooms(ctx context.Context) ([]model.Classroom, error)
	CreateClassroom(ctx context.Context, r *model.Classroom) error
	DeleteClassroom(ctx context.Context, id int64) error

	// Utility & Snapshots
	BackupToFile(ctx context.Context, dstPath string) error
	ResetToSeed(ctx context.Context) error
}
