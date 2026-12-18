package model

import "time"

type Settings struct {
	OrgType          string   `json:"orgType,omitempty"` // school | enterprise (default school)
	OrgName          string   `json:"orgName"`
	SchoolShortName  string   `json:"schoolShortName,omitempty"`
	SchoolLogo       string   `json:"schoolLogo,omitempty"`
	SchoolStages     []string `json:"schoolStages,omitempty"` // 小学 | 初中 | 高中 | 中职 | 高校 | 机构
	Industry         string   `json:"industry,omitempty"`     // enterprise mode industry
	Campuses         []string `json:"campuses,omitempty"`
	DefaultHeader    string   `json:"defaultHeader"`
	DefaultFooter    string `json:"defaultFooter"`
	DefaultPageSize  string `json:"defaultPageSize"`
	DefaultSecret    string `json:"defaultSecret"`
	DefaultMarginMm  int    `json:"defaultMarginMm"`
	TypstFont        string `json:"typstFont"`
	TypstSize        string `json:"typstSize"`
	DefaultDuration  int    `json:"defaultDuration"`
	SwitchAlertLimit int    `json:"switchAlertLimit"`
	ShowScoreAfter   bool   `json:"showScoreAfter"`
	WebhookURL       string `json:"webhookUrl"`
	VisionAPIURL     string `json:"visionApiUrl,omitempty"`
	VisionAPIKey     string `json:"visionApiKey,omitempty"`
	VisionModel      string `json:"visionModel,omitempty"`
}

type Question struct {
	ID         int64     `json:"id"`
	Type       string    `json:"type"` // single | multiple | true_false | fill | short
	Content    string    `json:"content"`
	Options    []string  `json:"options"`
	Answer     string    `json:"answer"`
	Analysis   string    `json:"analysis"`
	Difficulty int       `json:"difficulty"` // 1..5
	Tags       []string  `json:"tags"`
	AudioURL   string    `json:"audioUrl,omitempty"`
	AudioLimit int       `json:"audioLimit,omitempty"` // 0 = unlimited
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// PublicQuestion is the sanitized version sent to candidates (never contains Answer or Analysis).
type PublicQuestion struct {
	ID         int64    `json:"id"`
	Type       string   `json:"type"`
	Content    string   `json:"content"`
	Options    []string `json:"options"`
	Section    string   `json:"section"`
	Score      float64  `json:"score"`
	BlankLines int      `json:"blankLines"`
	AudioURL   string   `json:"audioUrl,omitempty"`
	AudioLimit int      `json:"audioLimit,omitempty"`
}

type PaperLayout struct {
	PageSize       string `json:"pageSize"`       // 8K | A3 | B4 | A4 | 16K
	Mode           string `json:"mode"`           // student | teacher
	ShowSeal       bool   `json:"showSeal"`
	ShowScoreTable bool   `json:"showScoreTable"`
	ShowFooter     bool   `json:"showFooter"`
	ShowNotice      bool   `json:"showNotice"`
	NoticeText      string `json:"noticeText,omitempty"`
	ExtraHeaderNote string `json:"extraHeaderNote,omitempty"` // e.g., 可能用到的相对原子质量
	SecretMark      string `json:"secretMark"`
	FontSize       string `json:"fontSize"`
	LineHeight     string `json:"lineHeight"`
	MarginMm       int    `json:"marginMm"`
	AnswerStyle    string `json:"answerStyle"` // lines | blank | grid
}

type PaperItem struct {
	QuestionID  int64     `json:"questionId"`
	Section     string    `json:"section"`
	Score       float64   `json:"score"`
	BlankLines  int       `json:"blankLines"`
	AnswerStyle string    `json:"answerStyle,omitempty"` // "" (inherit) | none | blank | lines | grid
	Inline      *Question `json:"inline,omitempty"`      // Paper-local override or paper-only question
}

// ResolveQuestion returns the effective Question for a PaperItem (local Inline takes precedence over bank).
func ResolveQuestion(it PaperItem, qMap map[int64]Question, fallbackIdx int) (Question, bool) {
	if it.Inline != nil {
		q := *it.Inline
		if q.ID == 0 {
			if it.QuestionID != 0 {
				q.ID = it.QuestionID
			} else {
				q.ID = -int64(fallbackIdx + 1)
			}
		}
		return q, true
	}
	q, ok := qMap[it.QuestionID]
	return q, ok
}

type Paper struct {
	ID        int64       `json:"id"`
	Title     string      `json:"title"`
	Subtitle  string      `json:"subtitle"`
	Status    string      `json:"status"` // draft | review | locked | archived
	Duration  int         `json:"duration"`
	Layout    PaperLayout `json:"layout"`
	Items     []PaperItem `json:"items"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
}

type ProctorConfig struct {
	Fullscreen       bool `json:"fullscreen"`
	DetectSwitch     bool `json:"detectSwitch"`
	DisableCopy      bool `json:"disableCopy"`
	ShuffleQuestions bool `json:"shuffleQuestions"` // default false
	ShuffleOptions   bool `json:"shuffleOptions"`   // default false
	SingleDevice     bool `json:"singleDevice"`     // kick previous device on re-login
}

type ExamSession struct {
	ID           int64         `json:"id"`
	PaperID      int64         `json:"paperId"`
	ClassID      int64         `json:"classId,omitempty"`
	ClassroomID  int64         `json:"classroomId,omitempty"`
	Title        string        `json:"title"`
	AccessCode   string        `json:"accessCode"`
	Duration     int           `json:"duration"` // minutes
	Status       string        `json:"status"`   // active | closed
	Proctor      ProctorConfig `json:"proctor"`
	BroadcastMsg string        `json:"broadcastMsg,omitempty"`
	CreatedAt    time.Time     `json:"createdAt"`
}

type ProctorEvent struct {
	Type      string    `json:"type"` // tab_switch | exit_fullscreen | copy_attempt
	Timestamp time.Time `json:"timestamp"`
}

type Attempt struct {
	ID                 int64              `json:"id"`
	Token              string             `json:"token,omitempty"`
	SessionID          int64              `json:"sessionId"`
	PaperID            int64              `json:"paperId"`
	StudentName        string             `json:"studentName"`
	StudentNo          string             `json:"studentNo"`
	Status             string             `json:"status"` // in_progress | submitted
	StartedAt          time.Time          `json:"startedAt"`
	DeadlineAt         time.Time          `json:"deadlineAt"`
	SubmittedAt        *time.Time         `json:"submittedAt,omitempty"`
	Answers            map[string]string  `json:"answers"`
	ObjectiveScore     float64            `json:"objectiveScore"`
	OverrideScores     map[string]float64 `json:"overrideScores"`
	SubjectiveScores   map[string]float64 `json:"subjectiveScores"`
	SubjectiveComments map[string]string  `json:"subjectiveComments"`
	SwitchCount        int                `json:"switchCount"`
	ProctorEvents      []ProctorEvent     `json:"proctorEvents"`
	GradingStatus      string             `json:"gradingStatus"` // pending | graded
	Source             string             `json:"source,omitempty"`     // online | paper_scan
	ScanImages         map[string]string  `json:"scanImages,omitempty"` // qID -> cropped image URL
	LastHeartbeat      *time.Time         `json:"lastHeartbeat,omitempty"`
	WarningMsg         string             `json:"warningMsg,omitempty"`
	ForceSubmitted     bool               `json:"forceSubmitted,omitempty"`
}

type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"displayName"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`     // admin | teacher | grader
	Subjects     []string  `json:"subjects"` // e.g., ["数学","理综"]
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"createdAt"`
}

type ClassGroup struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Grade       string    `json:"grade"`
	Campus      string    `json:"campus,omitempty"`
	HeadTeacher string    `json:"headTeacher"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Classroom struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Campus      string    `json:"campus,omitempty"`
	Building    string    `json:"building"`
	Capacity    int       `json:"capacity"`
	SeatsPerRow int       `json:"seatsPerRow"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Student struct {
	ID        int64     `json:"id"`
	ClassID   int64     `json:"classId"`
	StudentNo string    `json:"studentNo"`
	Name      string    `json:"name"`
	Gender    string    `json:"gender"`
	CreatedAt time.Time `json:"createdAt"`
}

type QuestionStat struct {
	QuestionID int64   `json:"questionId"`
	Num        int     `json:"num"`
	Type       string  `json:"type"`
	Section    string  `json:"section"`
	Content    string  `json:"content"`
	MaxScore   float64 `json:"maxScore"`
	AvgScore   float64 `json:"avgScore"`
	Accuracy   float64 `json:"accuracy"` // 0..100
	WrongCount int     `json:"wrongCount"`
}

type ScoreBucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type PaperAnalytics struct {
	PaperID       int64          `json:"paperId"`
	PaperTitle    string         `json:"paperTitle"`
	FullScore     float64        `json:"fullScore"`
	AttemptCount  int            `json:"attemptCount"`
	AvgScore      float64        `json:"avgScore"`
	MaxScore      float64        `json:"maxScore"`
	MinScore      float64        `json:"minScore"`
	PassRate      float64        `json:"passRate"`      // >= 60%
	ExcellentRate float64        `json:"excellentRate"` // >= 85%
	Buckets       []ScoreBucket  `json:"buckets"`
	QuestionStats []QuestionStat `json:"questionStats"`
}

func (a *Attempt) TotalScore() float64 {
	total := a.ObjectiveScore
	for _, s := range a.SubjectiveScores {
		total += s
	}
	return total
}
