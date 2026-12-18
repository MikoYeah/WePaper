package typst

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/MikoYeah/WePaper/internal/model"
)

type AnswerSheetOptions struct {
	ExamNoDigits int  // 10 | 12 | 14
	EssayChars   int  // 800 | 1000
	EnglishLines int  // 12 | 14 | 16
	ShowWarn     bool // top/bottom out-of-bounds warning
}

// GenerateAnswerSheetTypst compiles a Paper into a print-ready Chinese Gaokao OMR Answer Sheet .typ source
// with 4-corner alignment fiducials, barcode box, absent mark, 5-item OMR bubble blocks,
// subjective black frames, Chinese essay grids, and English writing lines.
func GenerateAnswerSheetTypst(paper model.Paper, qMap map[int64]model.Question, settings model.Settings, variant string, opt AnswerSheetOptions) string {
	if opt.ExamNoDigits <= 0 {
		opt.ExamNoDigits = 14
	}
	if opt.EssayChars <= 0 {
		opt.EssayChars = 800
	}
	if opt.EnglishLines <= 0 {
		opt.EnglishLines = 14
	}

	l := paper.Layout
	spec, ok := PaperSpecs[l.PageSize]
	if !ok {
		spec = PaperSpecs["8K"]
	}
	margin := l.MarginMm
	if margin <= 0 {
		margin = 16
	}
	font := settings.TypstFont
	if font == "" {
		font = "Noto Serif CJK SC"
	}

	items := make([]model.PaperItem, len(paper.Items))
	copy(items, paper.Items)
	if strings.EqualFold(variant, "B") {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}

	var b strings.Builder
	b.WriteString("// WePaper Print-Grade OMR Answer Sheet — Typst Source\n")
	b.WriteString(fmt.Sprintf("// Paper: %s (%s %dmm x %dmm)\n\n", paper.Title, l.PageSize, spec.WidthMm, spec.HeightMm))
	b.WriteString(fmt.Sprintf(`#set page(
  width: %dmm,
  height: %dmm,
  columns: %d,
  margin: (top: %dmm, bottom: %dmm, left: %dmm, right: %dmm),
  background: {
    place(top + left, dx: 4mm, dy: 4mm, rect(width: 4mm, height: 4mm, fill: black))
    place(top + right, dx: -4mm, dy: 4mm, rect(width: 4mm, height: 4mm, fill: black))
    place(bottom + left, dx: 4mm, dy: -4mm, rect(width: 4mm, height: 4mm, fill: black))
    place(bottom + right, dx: -4mm, dy: -4mm, rect(width: 4mm, height: 4mm, fill: black))
  },
  footer: context align(center, text(size: 8.5pt, fill: luma(80))[
    %s答题卡 第 #counter(page).display() 页（共 #counter(page).final().first() 页）
  ])
)
#set text(font: ("%s", "Songti SC", "SimSun"), size: 9.5pt, lang: "zh")
#set columns(gutter: 14mm)

`, spec.WidthMm, spec.HeightMm, spec.Columns, margin, margin, margin, margin, escapeTypst(paper.Title), font))

	// 1. Header block
	sub := paper.Subtitle
	if sub == "" {
		sub = settings.DefaultHeader
	}
	b.WriteString(fmt.Sprintf("#align(center)[\n  #text(size: 11.5pt, weight: \"bold\")[%s]\n  #v(2pt)\n  #text(size: 16pt, weight: \"bold\")[%s 答题卡]\n]\n#v(4pt)\n",
		escapeTypst(sub), escapeTypst(paper.Title)))

	// Candidate info + Barcode
	b.WriteString(fmt.Sprintf(`#grid(
  columns: (1.45fr, 1fr),
  gutter: 3mm,
  box(stroke: 0.9pt + black, inset: 5pt, width: 100%%)[
    姓　　名 #box(width: 68%%, stroke: (bottom: 0.6pt + black))[] #v(5pt)
    准考证号（%d 位）：#box(width: 64%%, stroke: (bottom: 0.6pt + black))[] #v(5pt)
    考场号 #box(width: 14mm, stroke: (bottom: 0.6pt + black))[] #h(8pt) 座位号 #box(width: 12mm, stroke: (bottom: 0.6pt + black))[]
  ],
  stack(spacing: 2mm,
    box(stroke: (paint: luma(80), thickness: 0.8pt, dash: "dashed"), inset: 6pt, width: 100%%, align(center)[
      #text(weight: "bold")[贴 条 形 码 区] \
      #text(size: 7.5pt, fill: luma(80))[正面朝上，切勿贴出虚线方框]
    ]),
    box(stroke: 0.9pt + black, inset: 4pt, width: 100%%)[
      #text(size: 8pt, weight: "bold")[缺考标记 □] #h(4pt) #text(size: 7pt, fill: luma(80))[考生禁填，监考员2B铅笔填涂]
    ]
  )
)
#v(4pt)
`, opt.ExamNoDigits))

	// Resolve numbered questions
	type numItem struct {
		n  int
		it model.PaperItem
		q  model.Question
	}
	var objItems, nonObjItems []numItem
	qNum := 1
	for idx, it := range items {
		q, ok := model.ResolveQuestion(it, qMap, idx)
		if !ok {
			continue
		}
		ni := numItem{n: qNum, it: it, q: q}
		qNum++
		if q.Type == "single" || q.Type == "multiple" || q.Type == "true_false" {
			objItems = append(objItems, ni)
		} else {
			nonObjItems = append(nonObjItems, ni)
		}
	}

	// 2. Objective OMR Bubble Grid
	if len(objItems) > 0 {
		b.WriteString(fmt.Sprintf("#box(stroke: 0.9pt + black, inset: 6pt, width: 100%%)[\n  #text(size: 9pt, weight: \"bold\")[一、选择题（请用 2B 铅笔填涂，共 %d 小题）]\n  #v(4pt)\n  #grid(columns: (1fr, 1fr, 1fr), gutter: 5pt,\n", len(objItems)))
		for i := 0; i < len(objItems); i += 5 {
			end := i + 5
			if end > len(objItems) {
				end = len(objItems)
			}
			b.WriteString("    [")
			for _, x := range objItems[i:end] {
				if x.q.Type == "true_false" {
					b.WriteString(fmt.Sprintf("%02d [T] [F] \\\n", x.n))
				} else {
					b.WriteString(fmt.Sprintf("%02d [A] [B] [C] [D] \\\n", x.n))
				}
			}
			b.WriteString("],\n")
		}
		b.WriteString("  )\n]\n#v(5pt)\n")
	}

	// 3. Non-Choice Subjective Boxes
	reEssay := regexp.MustCompile(`写作|作文|不少于\s*800|自拟标题`)
	reEnglish := regexp.MustCompile(`书面表达|词数\s*100|假定你是|Dear\b|写一封信|邮件`)

	if len(nonObjItems) > 0 {
		b.WriteString("#text(size: 9pt, weight: \"bold\")[非选择题（请用 0.5 毫米黑色签字笔在各题目的答题区域内作答）]\n#v(4pt)\n")
	}

	for _, x := range nonObjItems {
		if x.q.Type == "fill" {
			b.WriteString(fmt.Sprintf("#box(stroke: 0.9pt + black, inset: 6pt, width: 100%%)[#text(weight: \"bold\")[%d.] #box(width: 82%%, stroke: (bottom: 0.6pt + black))[]]\n#v(4pt)\n", x.n))
			continue
		}
		style := x.it.AnswerStyle
		if style == "" {
			hint := x.it.Section + " " + x.q.Content + " " + strings.Join(x.q.Tags, " ")
			if reEssay.MatchString(hint) {
				style = "grid"
			} else if reEnglish.MatchString(hint) {
				style = "lines"
			} else {
				style = "blank"
			}
		}

		switch style {
		case "grid":
			rows := opt.EssayChars / 20
			b.WriteString(fmt.Sprintf("#box(stroke: 0.9pt + black, inset: 5pt, width: 100%%)[\n  #text(weight: \"bold\")[%d. 作文（标准方格稿纸 %d 字）]\n  #v(4pt)\n", x.n, opt.EssayChars))
			for r := 0; r < rows; r++ {
				b.WriteString("  #grid(columns: (1fr,) * 20, stroke: 0.4pt + luma(100), " + strings.Repeat("box(height: 6.5mm)[],", 20) + ")\n  #v(1.2mm)\n")
			}
			b.WriteString("]\n#v(4pt)\n")
		case "lines":
			lines := opt.EnglishLines
			if x.it.BlankLines > lines {
				lines = x.it.BlankLines
			}
			b.WriteString(fmt.Sprintf("#box(stroke: 0.9pt + black, inset: 6pt, width: 100%%)[\n  #text(weight: \"bold\")[%d. 书面表达（共 %d 行）]\n  #v(4pt)\n", x.n, lines))
			for r := 0; r < lines; r++ {
				b.WriteString("  #line(length: 100%, stroke: 0.5pt + luma(80))\n  #v(5.5mm)\n")
			}
			b.WriteString("]\n#v(4pt)\n")
		default:
			hMm := x.it.BlankLines * 8
			if hMm < 36 {
				hMm = 36
			}
			if hMm > 85 {
				hMm = 85
			}
			b.WriteString(fmt.Sprintf("#box(stroke: 0.9pt + black, inset: 6pt, width: 100%%, height: %dmm)[#text(weight: \"bold\")[%d.]]\n#v(4pt)\n", hMm, x.n))
		}
	}

	return b.String()
}
