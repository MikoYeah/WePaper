package importer

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/MikoYeah/WePaper/internal/model"
)

type ParsedItem struct {
	Section    string   `json:"section"`
	Type       string   `json:"type"`
	Content    string   `json:"content"`
	Options    []string `json:"options"`
	Answer     string   `json:"answer"`
	Analysis   string   `json:"analysis"`
	Score      float64  `json:"score"`
	BlankLines int      `json:"blankLines"`
	Difficulty int      `json:"difficulty"`
	Tags       []string `json:"tags"`
}

type ParsedPaper struct {
	Title    string       `json:"title"`
	Subtitle string       `json:"subtitle"`
	Duration int          `json:"duration"`
	PageSize string       `json:"pageSize"`
	Items    []ParsedItem `json:"items"`
}

// ParseFile inspects file extension (.docx, .json, .txt, .md) and parses into a structured paper.
func ParseFile(filename string, data []byte) (*ParsedPaper, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".docx":
		text, err := extractDocxText(data)
		if err != nil {
			return nil, fmt.Errorf("解析 Word (.docx) 失败: %w", err)
		}
		return ParsePlainText(text, strings.TrimSuffix(filepath.Base(filename), ext)), nil
	case ".json":
		return parsePaperJSON(data)
	default:
		return ParsePlainText(string(data), strings.TrimSuffix(filepath.Base(filename), ext)), nil
	}
}

// extractDocxText reads word/document.xml inside a .docx zip archive and extracts paragraphs cleanly.
func extractDocxText(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return "", fmt.Errorf("未在 .docx 中找到 word/document.xml")
	}
	rc, err := docFile.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()

	dec := xml.NewDecoder(rc)
	var lines []string
	var cur strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "br" || t.Name.Local == "cr" {
				lines = append(lines, cur.String())
				cur.Reset()
			} else if t.Name.Local == "tab" {
				cur.WriteString("  ")
			}
		case xml.EndElement:
			if t.Name.Local == "p" {
				lines = append(lines, cur.String())
				cur.Reset()
			}
		case xml.CharData:
			cur.Write(t)
		}
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return strings.Join(lines, "\n"), nil
}

func parsePaperJSON(data []byte) (*ParsedPaper, error) {
	var pp ParsedPaper
	if err := json.Unmarshal(data, &pp); err == nil && len(pp.Items) > 0 {
		if pp.Duration <= 0 {
			pp.Duration = 120
		}
		if pp.PageSize == "" {
			pp.PageSize = "8K"
		}
		return &pp, nil
	}
	// Also support WePaper backup bundle (pick first paper + its questions)
	var bundle struct {
		Questions []model.Question `json:"questions"`
		Papers    []model.Paper    `json:"papers"`
	}
	if err := json.Unmarshal(data, &bundle); err == nil && len(bundle.Papers) > 0 {
		qMap := map[int64]model.Question{}
		for _, q := range bundle.Questions {
			qMap[q.ID] = q
		}
		p := bundle.Papers[0]
		out := &ParsedPaper{Title: p.Title, Subtitle: p.Subtitle, Duration: p.Duration, PageSize: p.Layout.PageSize}
		for _, it := range p.Items {
			q, ok := qMap[it.QuestionID]
			if !ok {
				continue
			}
			out.Items = append(out.Items, ParsedItem{
				Section: it.Section, Type: q.Type, Content: q.Content, Options: q.Options,
				Answer: q.Answer, Analysis: q.Analysis, Score: it.Score, BlankLines: it.BlankLines,
				Difficulty: q.Difficulty, Tags: q.Tags,
			})
		}
		return out, nil
	}
	return nil, fmt.Errorf("无法识别的 JSON 试卷格式")
}

var (
	reSection    = regexp.MustCompile(`^([一二三四五六七八九十]+[、.．]|第[一二三四五六七八九十]+部分)\s*(.+)`)
	reQuestionNo = regexp.MustCompile(`^(\d{1,3})[\.、．]\s*(.+)`)
	reScoreTag   = regexp.MustCompile(`[（(](\d+(?:\.\d+)?)\s*分[）)]`)
	reDuration   = regexp.MustCompile(`(\d{2,3})\s*分钟`)
	reInlineOpt  = regexp.MustCompile(`(?:^|\s)([A-F])[\.、．]\s*`)
	reAnswerLine = regexp.MustCompile(`^(?:【?参考答案】?|【?标准答案】?|【?答案】?)\s*[：:]?\s*(.*)$`)
	reAnalLine   = regexp.MustCompile(`^(?:【?试题解析】?|【?答案解析】?|【?解析】?)\s*[：:]?\s*(.*)$`)
)

// ParsePlainText parses real Chinese exam papers from plain text / markdown / docx-extracted text.
func ParsePlainText(raw, fallbackTitle string) *ParsedPaper {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := strings.Split(raw, "\n")

	out := &ParsedPaper{
		Title:    strings.TrimSpace(fallbackTitle),
		Duration: 120,
		PageSize: "8K",
		Items:    []ParsedItem{},
	}
	if out.Title == "" {
		out.Title = "导入的新试卷"
	}

	curSection := "一、单项选择题"
	var cur *ParsedItem
	seenFirstItem := false

	flush := func() {
		if cur == nil {
			return
		}
		cur.Content = strings.TrimSpace(cur.Content)
		cur.Answer = strings.TrimSpace(cur.Answer)
		cur.Analysis = strings.TrimSpace(cur.Analysis)
		if cur.Content == "" {
			cur = nil
			return
		}
		// Infer question type accurately
		sec := cur.Section
		if len(cur.Options) == 2 && containsStr(cur.Options, "正确") && containsStr(cur.Options, "错误") {
			cur.Type = "true_false"
		} else if len(cur.Options) >= 2 {
			ansClean := strings.ReplaceAll(strings.ToUpper(cur.Answer), ",", "")
			ansClean = strings.ReplaceAll(ansClean, " ", "")
			if len(ansClean) >= 2 && isAllLetters(ansClean) {
				cur.Type = "multiple"
			} else if strings.Contains(sec, "多选") {
				cur.Type = "multiple"
			} else {
				cur.Type = "single"
			}
		} else if strings.Contains(sec, "判断") || cur.Answer == "正确" || cur.Answer == "错误" || cur.Answer == "对" || cur.Answer == "错" {
			cur.Type = "true_false"
			cur.Options = []string{"正确", "错误"}
			if cur.Answer == "对" {
				cur.Answer = "正确"
			} else if cur.Answer == "错" {
				cur.Answer = "错误"
			}
		} else if strings.Contains(cur.Content, "___") || strings.Contains(sec, "填空") || strings.Contains(sec, "默写") {
			cur.Type = "fill"
		} else {
			cur.Type = "short"
			if cur.BlankLines == 0 {
				cur.BlankLines = 5
			}
		}
		if cur.Score <= 0 {
			switch cur.Type {
			case "short":
				cur.Score = 12
			default:
				cur.Score = 5
			}
		}
		if cur.Difficulty == 0 {
			cur.Difficulty = 2
		}
		if cur.Tags == nil {
			cur.Tags = []string{"导入试卷"}
		}
		out.Items = append(out.Items, *cur)
		cur = nil
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}

		// Detect duration anywhere in header
		if !seenFirstItem {
			if m := reDuration.FindStringSubmatch(line); len(m) == 2 {
				if d, err := strconv.Atoi(m[1]); err == nil && d >= 15 && d <= 300 {
					out.Duration = d
				}
			}
		}

		// Section header?
		if m := reSection.FindStringSubmatch(line); len(m) > 0 {
			flush()
			seenFirstItem = true
			curSection = strings.TrimSpace(reScoreTag.ReplaceAllString(line, ""))
			continue
		}

		// Question start (1. / 1、)?
		if m := reQuestionNo.FindStringSubmatch(line); len(m) == 3 {
			flush()
			seenFirstItem = true
			body := strings.TrimSpace(m[2])
			var score float64
			if sm := reScoreTag.FindStringSubmatch(body); len(sm) == 2 {
				score, _ = strconv.ParseFloat(sm[1], 64)
				body = strings.TrimSpace(reScoreTag.ReplaceAllString(body, ""))
			}
			cur = &ParsedItem{
				Section: curSection,
				Content: body,
				Options: []string{},
				Score:   score,
				Tags:    []string{"导入试卷"},
			}
			continue
		}

		// Header lines before first section/question
		if !seenFirstItem {
			if out.Title == "导入的新试卷" || out.Title == fallbackTitle {
				out.Title = line
			} else if out.Subtitle == "" {
				out.Subtitle = line
			}
			continue
		}

		if cur == nil {
			continue
		}

		// Answer line?
		if m := reAnswerLine.FindStringSubmatch(line); len(m) == 2 {
			cur.Answer = strings.TrimSpace(m[1])
			continue
		}
		// Analysis line?
		if m := reAnalLine.FindStringSubmatch(line); len(m) == 2 {
			cur.Analysis = strings.TrimSpace(m[1])
			continue
		}
		// Option line(s)? Supports both single-option-per-line and multi-options-on-same-line (A. 1  B. 2  C. 3  D. 4)
		if opts := extractOptionsFromLine(line); len(opts) > 0 {
			cur.Options = append(cur.Options, opts...)
			continue
		}

		// Continuation of previous field
		if cur.Analysis != "" {
			cur.Analysis += "\n" + line
		} else if cur.Answer != "" {
			cur.Answer += " " + line
		} else {
			cur.Content += "\n" + line
		}
	}
	flush()

	return out
}

func extractOptionsFromLine(line string) []string {
	if !regexp.MustCompile(`^[A-F][\.、．]\s*`).MatchString(line) {
		return nil
	}
	locs := reInlineOpt.FindAllStringSubmatchIndex(line, -1)
	if len(locs) == 0 {
		return nil
	}
	out := make([]string, 0, len(locs))
	for i, loc := range locs {
		start := loc[1]
		end := len(line)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		val := strings.TrimSpace(line[start:end])
		if val != "" {
			out = append(out, val)
		}
	}
	return out
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if strings.TrimSpace(s) == target {
			return true
		}
	}
	return false
}

func isAllLetters(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < 'A' || r > 'F' {
			return false
		}
	}
	return true
}
