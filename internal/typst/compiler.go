package typst

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MikoYeah/WePaper/internal/model"
)

var ErrTypstUnavailable = errors.New("typst binary not found on server")

type PaperSpec struct {
	WidthMm  int
	HeightMm int
	Columns  int
}

var PaperSpecs = map[string]PaperSpec{
	"8K":  {WidthMm: 389, HeightMm: 270, Columns: 2},
	"A3":  {WidthMm: 420, HeightMm: 297, Columns: 2},
	"B4":  {WidthMm: 364, HeightMm: 257, Columns: 2},
	"A4":  {WidthMm: 210, HeightMm: 297, Columns: 1},
	"16K": {WidthMm: 184, HeightMm: 260, Columns: 1},
}

type Compiler struct {
	BinPath string
	FontDir string
}

func NewCompiler(binPath, fontDir string) *Compiler {
	if binPath == "" {
		binPath = "typst"
	}
	return &Compiler{BinPath: binPath, FontDir: fontDir}
}

func (c *Compiler) Available() bool {
	_, err := exec.LookPath(c.BinPath)
	return err == nil
}

// GenerateSource builds authentic Chinese exam Typst markup with exact physical mm dimensions.
func (c *Compiler) GenerateSource(paper model.Paper, qMap map[int64]model.Question, settings model.Settings, variant string) string {
	l := paper.Layout
	spec, ok := PaperSpecs[l.PageSize]
	if !ok {
		spec = PaperSpecs["8K"]
	}
	margin := l.MarginMm
	if margin < 10 || margin > 35 {
		margin = 18
	}
	leftMargin := margin
	if l.ShowSeal {
		leftMargin += 14
	}
	font := settings.TypstFont
	if font == "" {
		font = "Noto Serif CJK SC"
	}
	fontSize := settings.TypstSize
	if fontSize == "" {
		fontSize = "10.5pt"
	}
	isTeacher := l.Mode == "teacher"

	items := make([]model.PaperItem, len(paper.Items))
	copy(items, paper.Items)
	if strings.EqualFold(variant, "B") {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}

	type secGroup struct {
		Name  string
		Items []model.PaperItem
		Total float64
	}
	var sections []secGroup
	secIdx := map[string]int{}
	var grandTotal float64
	for _, it := range items {
		grandTotal += it.Score
		idx, exists := secIdx[it.Section]
		if !exists {
			idx = len(sections)
			secIdx[it.Section] = idx
			sections = append(sections, secGroup{Name: it.Section})
		}
		sections[idx].Items = append(sections[idx].Items, it)
		sections[idx].Total += it.Score
	}

	var b strings.Builder
	colStr := ""
	if spec.Columns == 2 {
		colStr = ", columns: 2"
	}
	footerCfg := ""
	if l.ShowFooter {
		footerCfg = fmt.Sprintf(`, footer: context align(center)[#text(size: 8.5pt, fill: luma(110))[%s · 第 #counter(page).display("1 / 1", both: true) 页]]`, escapeTypst(paper.Title))
	}
	bgCfg := ""
	if l.ShowSeal {
		bgCfg = `, background: place(left + horizon, dx: 7mm)[#rotate(-90deg, reflow: true)[#text(size: 8.5pt, fill: luma(90))[学校：________ 班级：______ 姓名：______ 考号：________  ┄┄ 装 ┄┄ 订 ┄┄ 线 ┄┄ 内 ┄┄ 不 ┄┄ 要 ┄┄ 答 ┄┄ 题 ┄┄]]]`
	}

	fmt.Fprintf(&b, "#set page(width: %dmm, height: %dmm%s, margin: (left: %dmm, right: %dmm, top: %dmm, bottom: %dmm)%s%s)\n",
		spec.WidthMm, spec.HeightMm, colStr, leftMargin, margin, margin, margin, footerCfg, bgCfg)
	fmt.Fprintf(&b, "#set text(font: (\"%s\", \"Noto Serif SC\", \"Songti SC\", \"SimSun\"), size: %s, lang: \"zh\")\n", escapeTypst(font), fontSize)
	b.WriteString("#set par(leading: 0.78em)\n\n")

	// Header block (placed at top across columns if double-column)
	var header strings.Builder
	if l.SecretMark != "" {
		fmt.Fprintf(&header, "#align(left)[#text(size: 9pt, weight: \"bold\")[%s]]\n", escapeTypst(l.SecretMark))
	}
	title := paper.Title
	if strings.EqualFold(variant, "B") {
		title += "（B 卷）"
	}
	fmt.Fprintf(&header, "#align(center)[#text(size: 16pt, weight: \"bold\")[%s]]\n", escapeTypst(title))
	sub := paper.Subtitle
	if sub == "" {
		sub = settings.DefaultHeader
	}
	if isTeacher {
		sub += " · 【教师讲评卷】"
	}
	fmt.Fprintf(&header, "#align(center)[#text(size: 9.5pt, fill: luma(70))[%s]]\n", escapeTypst(sub))
	fmt.Fprintf(&header, "#align(center)[#text(size: 9pt, fill: luma(90))[满分 %g 分  |  考试时间 %d 分钟  |  %s]]\n", grandTotal, paper.Duration, escapeTypst(settings.OrgName))

	if l.ShowScoreTable && !isTeacher && len(sections) > 0 {
		cols := len(sections) + 3
		header.WriteString("#v(4pt)\n#align(center)[#table(\n")
		fmt.Fprintf(&header, "  columns: %d,\n  stroke: 0.6pt + black,\n  inset: 5pt,\n", cols)
		header.WriteString("  [题号], ")
		for _, sec := range sections {
			short := strings.Split(sec.Name, "、")[0]
			fmt.Fprintf(&header, "[%s], ", escapeTypst(short))
		}
		header.WriteString("[总分], [核分人],\n  [得分], ")
		for range sections {
			header.WriteString("[ ], ")
		}
		header.WriteString("[ ], [ ],\n)]\n")
	}

	if l.ShowNotice && !isTeacher {
		notice := l.NoticeText
		if notice == "" {
			notice = fmt.Sprintf("1. 答题前请将姓名、考号填写清楚。2. 请用黑色签字笔规范作答。3. 本卷满分 %g 分，时长 %d 分钟。", grandTotal, paper.Duration)
		}
		fmt.Fprintf(&header, "#v(4pt)\n#block(width: 100%%, inset: (y: 4pt))[#text(size: 8.5pt)[*注意事项：* #linebreak() %s]]\n", strings.ReplaceAll(escapeTypst(notice), "\n", " #linebreak() "))
	}
	if l.ExtraHeaderNote != "" {
		fmt.Fprintf(&header, "#v(2pt)\n#align(left)[#text(size: 8.5pt)[%s]]\n", escapeTypst(l.ExtraHeaderNote))
	}
	header.WriteString("#v(4pt)\n#line(length: 100%, stroke: 0.9pt)\n#v(6pt)\n")

	if spec.Columns == 2 {
		b.WriteString("#place(top + center, scope: \"parent\", float: true)[\n")
		b.WriteString(header.String())
		b.WriteString("]\n\n")
	} else {
		b.WriteString(header.String())
		b.WriteString("\n")
	}

	qNum := 1
	for _, sec := range sections {
		fmt.Fprintf(&b, "#v(6pt)\n#block(breakable: false)[#text(size: 11pt, weight: \"bold\")[%s（共 %g 分）]]\n#v(3pt)\n", escapeTypst(sec.Name), sec.Total)
		for idx, it := range sec.Items {
			q, ok := model.ResolveQuestion(it, qMap, idx)
			if !ok {
				continue
			}
			b.WriteString("#block(breakable: false)[\n")
			fmt.Fprintf(&b, "  *%d.* （%g分）%s\n", qNum, it.Score, convertMathToTypst(q.Content))
			qNum++

			if len(q.Options) > 0 {
				if q.Type == "true_false" {
					b.WriteString("  #v(2pt)\n  #h(1.2em) ")
					for _, opt := range q.Options {
						fmt.Fprintf(&b, "（  ）%s #h(2em) ", escapeTypst(opt))
					}
					b.WriteString("\n")
				} else {
					b.WriteString("  #v(2pt)\n  #grid(columns: (1fr, 1fr), row-gutter: 4pt, column-gutter: 12pt,\n")
					for i, opt := range q.Options {
						fmt.Fprintf(&b, "    [#h(1em)*%c.* %s],\n", 'A'+i, convertMathToTypst(opt))
					}
					b.WriteString("  )\n")
				}
			}

			if !isTeacher && it.BlankLines > 0 && l.AnswerStyle != "none" && l.AnswerStyle != "" {
				if l.AnswerStyle == "blank" {
					fmt.Fprintf(&b, "  #v(%dmm)\n", it.BlankLines*8)
				} else if l.AnswerStyle == "lines" {
					for k := 0; k < it.BlankLines; k++ {
						b.WriteString("  #v(14pt)\n  #line(length: 100%, stroke: 0.4pt + luma(180))\n")
					}
				} else {
					fmt.Fprintf(&b, "  #v(%dmm)\n", it.BlankLines*8)
				}
			}

			if isTeacher {
				fmt.Fprintf(&b, "  #v(3pt)\n  #block(fill: rgb(\"#FDF5F4\"), stroke: (left: 2pt + rgb(\"#B93829\")), inset: 6pt, width: 100%%)[#text(size: 9pt)[*参考答案：*%s #linebreak() *解析：*%s]]\n",
					convertMathToTypst(q.Answer), convertMathToTypst(q.Analysis))
			}

			b.WriteString("]\n#v(6pt)\n")
		}
	}

	return b.String()
}

// CompilePDF executes the server-side typst binary to produce a print-ready PDF byte slice.
func (c *Compiler) CompilePDF(ctx context.Context, source string) ([]byte, error) {
	if !c.Available() {
		return nil, ErrTypstUnavailable
	}

	tmpDir, err := os.MkdirTemp("", "wepaper-typst-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "paper.typ")
	outPath := filepath.Join(tmpDir, "paper.pdf")
	if err := os.WriteFile(inPath, []byte(source), 0o600); err != nil {
		return nil, err
	}

	execCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	args := []string{"compile"}
	if c.FontDir != "" {
		args = append(args, "--font-path", c.FontDir)
	}
	args = append(args, inPath, outPath)

	cmd := exec.CommandContext(execCtx, c.BinPath, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("typst compile failed: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return os.ReadFile(outPath)
}

var mathSpanRe = regexp.MustCompile(`\$([^$]+)\$`)

func convertMathToTypst(input string) string {
	// Split by $...$ so text outside math is escaped and math inside is lightly adapted for Typst.
	var out strings.Builder
	last := 0
	for _, loc := range mathSpanRe.FindAllStringSubmatchIndex(input, -1) {
		out.WriteString(escapeTypst(input[last:loc[0]]))
		expr := input[loc[2]:loc[3]]
		out.WriteString("$")
		out.WriteString(latexExprToTypst(expr))
		out.WriteString("$")
		last = loc[1]
	}
	out.WriteString(escapeTypst(input[last:]))
	return out.String()
}

var fracRe = regexp.MustCompile(`\\frac\{([^}]+)\}\{([^}]+)\}`)
var sqrtRe = regexp.MustCompile(`\\sqrt\{([^}]+)\}`)

func latexExprToTypst(expr string) string {
	s := fracRe.ReplaceAllString(expr, "($1)/($2)")
	s = sqrtRe.ReplaceAllString(s, "sqrt($1)")
	replacer := strings.NewReplacer(
		`\times`, `times`,
		`\div`, `div`,
		`\pm`, `plus.minus`,
		`\le`, `<=`,
		`\ge`, `>=`,
		`\neq`, `!=`,
		`\in`, `in`,
		`\log`, `log`,
		`\{`, `{`,
		`\}`, `}`,
	)
	return replacer.Replace(s)
}

func escapeTypst(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`#`, `\#`,
		`*`, `\*`,
		`_`, `\_`,
		`<`, `\<`,
		`>`, `\>`,
		`@`, `\@`,
		`$`, `\$`,
	)
	return replacer.Replace(s)
}
