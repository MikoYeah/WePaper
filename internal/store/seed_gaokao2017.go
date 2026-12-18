package store

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/MikoYeah/WePaper/internal/model"
)

const defaultSchoolCrestSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128" width="128" height="128">
  <defs><linearGradient id="crestBg" x1="0%" y1="0%" x2="100%" y2="100%"><stop offset="0%" stop-color="#1E3A5F"/><stop offset="100%" stop-color="#132540"/></linearGradient></defs>
  <circle cx="64" cy="64" r="60" fill="url(#crestBg)"/>
  <circle cx="64" cy="64" r="54" fill="none" stroke="#E8DEC8" stroke-width="1.8" stroke-opacity="0.9"/>
  <circle cx="64" cy="64" r="40" fill="none" stroke="#E8DEC8" stroke-width="1" stroke-dasharray="2.5 2.5" stroke-opacity="0.55"/>
  <circle cx="64" cy="17" r="2.2" fill="#D9A84E"/><circle cx="22" cy="64" r="1.8" fill="#D9A84E"/><circle cx="106" cy="64" r="1.8" fill="#D9A84E"/>
  <g fill="none" stroke="#F8F5EE" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round">
    <path d="M40 50 L64 36 L88 50 Z" fill="#D9A84E" fill-opacity="0.18" stroke="#E8DEC8"/>
    <line x1="47" y1="53" x2="47" y2="70"/><line x1="58" y1="53" x2="58" y2="70"/><line x1="70" y1="53" x2="70" y2="70"/><line x1="81" y1="53" x2="81" y2="70"/>
    <path d="M38 74 Q51 70 64 76 Q77 70 90 74 L90 84 Q77 80 64 86 Q51 80 38 84 Z" fill="#F8F5EE" fill-opacity="0.12"/>
    <line x1="64" y1="76" x2="64" y2="86"/>
  </g>
  <text x="64" y="102" text-anchor="middle" font-family="Georgia, 'Times New Roman', serif" font-size="11" font-weight="700" letter-spacing="2.2" fill="#E8DEC8">ZYU · 1956</text>
</svg>`

func ensureDefaultSchoolCrest() {
	p := filepath.Join("./data/media", "school_crest.svg")
	if _, err := os.Stat(p); err == nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte(defaultSchoolCrestSVG), 0o644)
}

// insertSeedData populates a realistic full-subject 2017 Henan Gaokao (National Volume I)
// dataset covering Chinese, Science Math, English, Science Comprehensive, and Arts Comprehensive.
func (s *SQLiteStore) insertSeedData(ctx context.Context) error {
	ensureDefaultSchoolCrest()
	defaultSettings := model.Settings{
		OrgType:          "school",
		OrgName:          "中原大学",
		SchoolShortName:  "中原大学",
		SchoolLogo:       "/media/school_crest.svg",
		SchoolStages:     []string{"高校/本科"},
		Campuses:         []string{"主校区（科学大道）", "南校区（大学路）", "东校区（郑东新区）"},
		DefaultHeader:    "中原大学 2026-2027 学年第一学期期末考试试卷",
		DefaultFooter:    "中原大学教务处印制 · 严禁携带试卷离场",
		DefaultPageSize:  "8K",
		DefaultSecret:    "绝密★启用前",
		DefaultMarginMm:  18,
		TypstFont:        "Noto Serif CJK SC",
		TypstSize:        "10.5pt",
		DefaultDuration:  120,
		SwitchAlertLimit: 3,
		ShowScoreAfter:   true,
		WebhookURL:       "",
	}
	if err := s.SaveSettings(ctx, defaultSettings); err != nil {
		return err
	}

	const gaokaoNotice = "1．答卷前，考生务必将自己的姓名、准考证号填写在答题卡上。\n2．回答选择题时，选出每小题答案后，用铅笔把答题卡上对应题目的答案标号涂黑，如需改动，用橡皮擦干净后，再选涂其它答案标号。回答非选择题时，将答案写在答题卡上，写在本试卷上无效。\n3．考试结束后，将本试卷和答题卡一并交回。"

	buildPaper := func(title, subtitle, status string, duration int, pageSize, extraNote string, specs []qSpec) (*model.Paper, []model.Question, error) {
		items := make([]model.PaperItem, 0, len(specs))
		qs := make([]model.Question, 0, len(specs))
		for _, sp := range specs {
			q := sp.q
			if err := s.CreateQuestion(ctx, &q); err != nil {
				return nil, nil, err
			}
			qs = append(qs, q)
			items = append(items, model.PaperItem{
				QuestionID: q.ID,
				Section:    sp.section,
				Score:      sp.score,
				BlankLines: sp.blankLines,
			})
		}
		p := model.Paper{
			Title:    title,
			Subtitle: subtitle,
			Status:   status,
			Duration: duration,
			Layout: model.PaperLayout{
				PageSize: pageSize, Mode: "student", ShowSeal: false, ShowScoreTable: false, ShowFooter: true, ShowNotice: true,
				NoticeText: gaokaoNotice, ExtraHeaderNote: extraNote,
				SecretMark: "绝密★启用前", FontSize: "13px", LineHeight: "1.75", MarginMm: 18, AnswerStyle: "blank",
			},
			Items: items,
		}
		if err := s.CreatePaper(ctx, &p); err != nil {
			return nil, nil, err
		}
		return &p, qs, nil
	}

	// =========================================================================
	// 1. 2017年河南高考（全国Ⅰ卷）理科数学（满分 150 分 · 120 分钟）
	// =========================================================================
	mathSpecs := []qSpec{
		{model.Question{Type: "single", Content: "已知集合 $A=\\{x|x<1\\}$，$B=\\{x|3^x<1\\}$，则（ ）。", Options: []string{"$A \\cap B = \\{x|x<0\\}$", "$A \\cup B = R$", "$A \\cup B = \\{x|x>1\\}$", "$A \\cap B = \\emptyset$"}, Answer: "A", Analysis: "由 $3^x<1$ 得 $x<0$，故 $B=\\{x|x<0\\}$，从而 $A \\cap B=\\{x|x<0\\}$。", Difficulty: 1, Tags: []string{"数学", "集合", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "如图，正方形 $ABCD$ 内的图形来自中国古代的太极图。正方形内切圆中的黑色部分和白色部分关于正方形的中心成中心对称。在正方形内随机取一点，则此点取自黑色部分的概率是（ ）。", Options: []string{"$\\frac{1}{4}$", "$\\frac{\\pi}{8}$", "$\\frac{1}{2}$", "$\\frac{\\pi}{4}$"}, Answer: "B", Analysis: "设正方形边长为 $2$，面积为 $4$，内切圆半径为 $1$，黑色部分占内切圆面积一半即 $\\frac{\\pi}{2}$，概率为 $\\frac{\\pi}{8}$。", Difficulty: 2, Tags: []string{"数学", "几何概型", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "设有下面四个命题：$p_1$：若复数 $z$ 满足 $\\frac{1}{z} \\in R$，则 $z \\in R$；$p_2$：若复数 $z$ 满足 $z^2 \\in R$，则 $z \\in R$；$p_3$：若复数 $z_1,z_2$ 满足 $z_1 z_2 \\in R$，则 $z_1 = \\overline{z_2}$；$p_4$：若复数 $z \\in R$，则 $\\overline{z} \\in R$。其中的真命题为（ ）。", Options: []string{"$p_1, p_3$", "$p_1, p_4$", "$p_2, p_3$", "$p_2, p_4$"}, Answer: "B", Analysis: "$p_1$ 与 $p_4$ 为真；取 $z=i$ 可证 $p_2$ 假，取 $z_1=1,z_2=2$ 可证 $p_3$ 假。", Difficulty: 2, Tags: []string{"数学", "复数", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "记 $S_n$ 为等差数列 $\\{a_n\\}$ 的前 $n$ 项和。若 $a_4+a_5=24$，$S_6=48$，则 $\\{a_n\\}$ 的公差为（ ）。", Options: []string{"$1$", "$2$", "$4$", "$8$"}, Answer: "C", Analysis: "由 $2a_1+7d=24$ 且 $6a_1+15d=48$，消去 $a_1$ 解得 $d=4$。", Difficulty: 2, Tags: []string{"数学", "数列", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "函数 $f(x)$ 在 $(-\\infty,+\\infty)$ 单调递减，且为奇函数。若 $f(1)=-1$，则满足 $-1 \\le f(x-2) \\le 1$ 的 $x$ 的取值范围是（ ）。", Options: []string{"$[-2,2]$", "$[-1,1]$", "$[0,4]$", "$[1,3]$"}, Answer: "D", Analysis: "奇函数得 $f(-1)=1$，结合单调递减得 $-1 \\le x-2 \\le 1$，即 $1 \\le x \\le 3$。", Difficulty: 2, Tags: []string{"数学", "函数性质", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "$(1+\\frac{1}{x^2})(1+x)^6$ 展开式中 $x^2$ 的系数为（ ）。", Options: []string{"$15$", "$20$", "$30$", "$35$"}, Answer: "C", Analysis: "由 $1 \\cdot C_6^2 + \\frac{1}{x^2} \\cdot C_6^4 x^4 = (15+15)x^2 = 30x^2$。", Difficulty: 2, Tags: []string{"数学", "二项式定理", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "某多面体的三视图中，正视图与侧视图均为边长为 $2$ 的正方形，俯视图为正方形及其一条对角线，则该多面体各面中面积最大的值为（ ）。", Options: []string{"$2$", "$4$", "$2\\sqrt{2}$", "$2\\sqrt{3}$"}, Answer: "B", Analysis: "还原为正方体切割体，最大面为边长 $2$ 的正方形，面积为 $4$。", Difficulty: 3, Tags: []string{"数学", "立体几何", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "已知曲线 $C_1: y=\\cos x$，$C_2: y=\\sin(2x+\\frac{2\\pi}{3})$，则下面结论正确的是（ ）。", Options: []string{"把 $C_1$ 上各点横坐标伸长到原来的 $2$ 倍，再向右平移 $\\frac{\\pi}{6}$", "把 $C_1$ 上各点横坐标伸长到原来的 $2$ 倍，再向左平移 $\\frac{\\pi}{12}$", "把 $C_1$ 上各点横坐标缩短到原来的 $\\frac{1}{2}$，再向右平移 $\\frac{\\pi}{6}$", "把 $C_1$ 上各点横坐标缩短到原来的 $\\frac{1}{2}$，再向左平移 $\\frac{\\pi}{12}$"}, Answer: "D", Analysis: "$C_1: y=\\sin(x+\\frac{\\pi}{2})$，横坐标缩半得 $y=\\sin(2x+\\frac{\\pi}{2})$，再左移 $\\frac{\\pi}{12}$ 得 $y=\\sin(2x+\\frac{2\\pi}{3})$。", Difficulty: 3, Tags: []string{"数学", "三角函数", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "已知 $F$ 为抛物线 $C: y^2=4x$ 的焦点，过 $F$ 作两条互相垂直的直线 $l_1,l_2$，分别交 $C$ 于 $A,B$ 与 $D,E$，则 $|AB|+|DE|$ 的最小值为（ ）。", Options: []string{"$16$", "$14$", "$12$", "$10$"}, Answer: "A", Analysis: "设倾斜角为 $\\theta$，则 $|AB|+|DE|=\\frac{4}{\\sin^2\\theta}+\\frac{4}{\\cos^2\\theta} \\ge 16$。", Difficulty: 4, Tags: []string{"数学", "圆锥曲线", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "设 $x,y,z$ 为正数，且 $2^x=3^y=5^z$，则（ ）。", Options: []string{"$2x<3y<5z$", "$5z<2x<3y$", "$3y<5z<2x$", "$3y<2x<5z$"}, Answer: "D", Analysis: "令 $2^x=3^y=5^z=k>1$，比较 $\\frac{2}{\\ln 2},\\frac{3}{\\ln 3},\\frac{5}{\\ln 5}$ 得 $3y<2x<5z$。", Difficulty: 4, Tags: []string{"数学", "指对数比较", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "几位大学生响应国家的创业号召，开发了一款应用软件。为激发大家学习数学的兴趣，他们推出了“解数学题获取软件激活码”的活动。激活码规则为将数列各项按 $1,2,4,8,\\dots$ 之和编码，那么第 $100$ 项对应的和为（ ）。", Options: []string{"$440$", "$442$", "$444$", "$446$"}, Answer: "A", Analysis: "按二进制分组求和定位第 100 项，计算得 $440$。", Difficulty: 5, Tags: []string{"数学", "数列创新", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "single", Content: "已知 $\\triangle ABC$ 的内角 $A,B,C$ 的对边分别为 $a,b,c$，若 $2\\sin B\\cos C = \\sin A$，则 $\\triangle ABC$ 一定是（ ）。", Options: []string{"直角三角形", "等腰三角形", "等边三角形", "钝角三角形"}, Answer: "B", Analysis: "由 $\\sin A=\\sin(B+C)=\\sin B\\cos C+\\cos B\\sin C$ 得 $\\sin(B-C)=0$，故 $B=C$。", Difficulty: 2, Tags: []string{"数学", "解三角形", "2017河南高考"}}, "一、选择题", 5, 0},
		{model.Question{Type: "fill", Content: "已知向量 $\\vec{a},\\vec{b}$ 的夹角为 $60^\\circ$，$|\\vec{a}|=2$，$|\\vec{b}|=1$，则 $|\\vec{a}+2\\vec{b}| =$ ____。", Options: []string{}, Answer: "2√3", Analysis: "$|\\vec{a}+2\\vec{b}|^2 = 4 + 4 + 4 \\times 2 \\times 1 \\times \\frac{1}{2} = 12$，开方得 $2\\sqrt{3}$。", Difficulty: 2, Tags: []string{"数学", "平面向量", "2017河南高考"}}, "二、填空题", 5, 0},
		{model.Question{Type: "fill", Content: "设 $x,y$ 满足约束条件 $x+2y \\le 1$，$2x+y \\ge -1$，$x-y \\le 0$，则 $z=3x-2y$ 的最小值为 ____。", Options: []string{}, Answer: "-5", Analysis: "可行域顶点中 $(-1,1)$ 使 $z=3(-1)-2(1)=-5$ 最小。", Difficulty: 2, Tags: []string{"数学", "线性规划", "2017河南高考"}}, "二、填空题", 5, 0},
		{model.Question{Type: "fill", Content: "已知双曲线 $C: \\frac{x^2}{a^2}-\\frac{y^2}{b^2}=1$ ($a>0,b>0$) 的右顶点为 $A$，以 $A$ 为圆心，$b$ 为半径作圆 $A$，圆 $A$ 与双曲线 $C$ 的一条渐近线交于 $M,N$ 两点。若 $\\angle MAN=60^\\circ$，则 $C$ 的离心率为 ____。", Options: []string{}, Answer: "2√3/3", Analysis: "圆心到渐近线距离 $d=\\frac{ab}{c}=\\frac{\\sqrt{3}}{2}b$，解得 $e=\\frac{c}{a}=\\frac{2\\sqrt{3}}{3}$。", Difficulty: 4, Tags: []string{"数学", "双曲线", "2017河南高考"}}, "二、填空题", 5, 0},
		{model.Question{Type: "fill", Content: "若等差数列 $\\{a_n\\}$ 满足 $a_1=2$，$a_3=8$，则公差 $d =$ ____，前 5 项和 $S_5 =$ ____。", Options: []string{}, Answer: "3；40", Analysis: "$d=\\frac{8-2}{2}=3$，$S_5=5\\times 2+\\frac{5\\times 4}{2}\\times 3=40$。", Difficulty: 2, Tags: []string{"数学", "数列", "2017河南高考"}}, "二、填空题", 5, 0},
		{model.Question{Type: "short", Content: "$\\triangle ABC$ 的内角 $A,B,C$ 的对边分别为 $a,b,c$。已知 $\\triangle ABC$ 的面积为 $\\frac{a^2}{3\\sin A}$。（1）求 $\\sin B \\sin C$；（2）若 $6\\cos B\\cos C=1$，$a=3$，求 $\\triangle ABC$ 的周长。", Options: []string{}, Answer: "（1）$\\sin B\\sin C = \\frac{2}{3}$；（2）周长为 $3+\\sqrt{33}$。", Analysis: "（1）由面积公式 $\\frac{1}{2}bc\\sin A=\\frac{a^2}{3\\sin A}$ 结合正弦定理化简；（2）结合 $\\cos(B+C)=-\\cos A$ 求得 $A=\\frac{\\pi}{3}$，再由余弦定理求 $b+c=\\sqrt{33}$。", Difficulty: 3, Tags: []string{"数学", "解三角形", "2017河南高考"}}, "三、解答题", 12, 6},
		{model.Question{Type: "short", Content: "在四棱锥 $P-ABCD$ 中，$AB \\parallel CD$，且 $\\angle BAP = \\angle CDP = 90^\\circ$。（1）证明：平面 $PAB \\perp$ 平面 $PAD$；（2）若 $PA=PD=AB=DC$，$\\angle APD=90^\\circ$，求二面角 $A-PB-C$ 的余弦值。", Options: []string{}, Answer: "（1）由 $AB \\perp PA$ 且 $AB \\perp PD$ 证 $AB \\perp$ 平面 $PAD$；（2）余弦值为 $-\\frac{\\sqrt{3}}{3}$。", Analysis: "建立空间直角坐标系，分别求平面 $PAB$ 与平面 $PBC$ 的法向量夹角。", Difficulty: 3, Tags: []string{"数学", "立体几何", "2017河南高考"}}, "三、解答题", 12, 6},
		{model.Question{Type: "short", Content: "为了监控某种零件的一条生产线的生产过程，检验员每天从该生产线上随机抽取 $16$ 个零件，并测量其尺寸（单位：cm）。根据长期生产经验，可以认为这条生产线正常状态下生产的零件尺寸服从正态分布 $N(\\mu,\\sigma^2)$。（1）假设生产状态正常，记 $X$ 表示一天内抽取的 $16$ 个零件中尺寸在 $(\\mu-3\\sigma,\\mu+3\\sigma)$ 之外的零件数，求 $P(X \\ge 1)$ 及 $E(X)$；（2）判断当日生产线是否需要停机检修。", Options: []string{}, Answer: "（1）$P(X \\ge 1) \\approx 0.0422$，$E(X)=0.0432$；（2）出现 $3\\sigma$ 之外零件属于小概率事件，建议停机检修。", Analysis: "利用正态分布 $3\\sigma$ 原则与二项分布公式 $B(16, 0.0027)$ 求解。", Difficulty: 3, Tags: []string{"数学", "概率统计", "2017河南高考"}}, "三、解答题", 12, 6},
		{model.Question{Type: "short", Content: "已知椭圆 $C: \\frac{x^2}{a^2}+\\frac{y^2}{b^2}=1$ ($a>b>0$)，四点 $P_1(1,1)$，$P_2(0,1)$，$P_3(-1,\\frac{\\sqrt{3}}{2})$，$P_4(1,-\\frac{\\sqrt{3}}{2})$ 中恰有三点在椭圆 $C$ 上。（1）求 $C$ 的方程；（2）设直线 $l$ 不经过 $P_2$ 点且与 $C$ 相交于 $A,B$ 两点，若直线 $P_2A$ 与 $P_2B$ 的斜率和为 $-1$，证明：$l$ 过定点。", Options: []string{}, Answer: "（1）$\\frac{x^2}{4}+y^2=1$；（2）直线 $l$ 恒过定点 $(2,-1)$。", Analysis: "对称性知 $P_3,P_4$ 同时在椭圆上，结合 $P_2(0,1)$ 得 $b=1,a=2$；第二问设直线方程联立韦达定理。", Difficulty: 5, Tags: []string{"数学", "椭圆与解析几何", "2017河南高考"}}, "三、解答题", 12, 7},
		{model.Question{Type: "short", Content: "已知函数 $f(x) = ae^{2x}+(a-2)e^x-x$。（1）讨论 $f(x)$ 的单调性；（2）若 $f(x)$ 有两个零点，求 $a$ 的取值范围。", Options: []string{}, Answer: "（1）$a \\le 0$ 时在 $R$ 上单调递减；$a>0$ 时在 $(-\\infty,-\\ln(2a))$ 递减，在 $(-\\ln(2a),+\\infty)$ 递增；（2）$a \\in (0,1)$。", Analysis: "求导因式分解得 $f'(x)=(2ae^x-1)(e^x+1)$，分类讨论极小值符号即可。", Difficulty: 5, Tags: []string{"数学", "导数压轴", "2017河南高考"}}, "三、解答题", 12, 7},
		{model.Question{Type: "short", Content: "【选修 4-4 坐标系与参数方程】在直角坐标系 $xOy$ 中，曲线 $C$ 的参数方程为 $x=3\\cos\\theta, y=\\sin\\theta$（$\\theta$ 为参数），直线 $l$ 的参数方程为 $x=a+4t, y=1-t$（$t$ 为参数）。（1）若 $a=-1$，求 $C$ 与 $l$ 的交点坐标；（2）若 $C$ 上的点到 $l$ 距离的最大值为 $\\sqrt{17}$，求 $a$。", Options: []string{}, Answer: "（1）$(3,0)$ 与 $(-\\frac{21}{25}, \\frac{24}{25})$；（2）$a=8$ 或 $a=-16$。", Analysis: "消参化为椭圆 $\\frac{x^2}{9}+y^2=1$ 与直线 $x+4y-4-a=0$，利用辅助角公式求点到直线最大距离。", Difficulty: 3, Tags: []string{"数学", "参数方程", "2017河南高考"}}, "四、选考题", 10, 5},
	}
	mathPaper, mathQs, err := buildPaper(
		"理科数学",
		"河南省 2017 年普通高等学校招生全国统一考试",
		"locked", 120, "8K", "", mathSpecs,
	)
	if err != nil {
		return err
	}

	// 2. 语文（22题 · 满分 150 分 · 150 分钟）
	if _, _, err := buildPaper(
		"语  文",
		"河南省 2017 年普通高等学校招生全国统一考试",
		"locked", 150, "8K", "", gaokao2017ChineseSpecs(),
	); err != nil {
		return err
	}

	// 3. 英语（39题 · 满分 150 分 · 120 分钟）
	if _, _, err := buildPaper(
		"英  语",
		"河南省 2017 年普通高等学校招生全国统一考试",
		"locked", 120, "8K", "", gaokao2017EnglishSpecs(),
	); err != nil {
		return err
	}

	// 4. 理科综合能力测试（35题 · 满分 300 分 · 150 分钟）
	sciPaper, _, err := buildPaper(
		"理科综合能力测试",
		"河南省 2017 年普通高等学校招生全国统一考试",
		"locked", 150, "8K", "可能用到的相对原子质量：H 1  C 12  N 14  O 16  S 32  Cl 35.5  K 39  Ti 48  Fe 56  I 127", gaokao2017ScienceSpecs(),
	)
	if err != nil {
		return err
	}

	// 5. 文科综合能力测试（43题 · 满分 300 分 · 150 分钟）
	if _, _, err := buildPaper(
		"文科综合能力测试",
		"河南省 2017 年普通高等学校招生全国统一考试",
		"locked", 150, "8K", "", gaokao2017ArtsSpecs(),
	); err != nil {
		return err
	}

	// =========================================================================
	// Default Exam Sessions bound to University Classes & Standard Classrooms
	// =========================================================================
	var classID1, classID3, roomID1, roomID3 int64
	if classes, err := s.ListClasses(ctx); err == nil {
		if len(classes) > 0 {
			classID1 = classes[0].ID
		}
		if len(classes) > 2 {
			classID3 = classes[2].ID
		}
	}
	if rooms, err := s.ListClassrooms(ctx); err == nil {
		if len(rooms) > 0 {
			roomID1 = rooms[0].ID
		}
		if len(rooms) > 2 {
			roomID3 = rooms[2].ID
		}
	}

	sess := model.ExamSession{
		PaperID:     mathPaper.ID,
		ClassID:     classID3,
		ClassroomID: roomID1,
		Title:       "中原大学 2026-2027 第一学期 · 数学基础能力水平测试（A卷）",
		AccessCode:  "ZYU2026",
		Duration:    120,
		Status:      "active",
		Proctor:     model.ProctorConfig{Fullscreen: true, DetectSwitch: true, DisableCopy: true, SingleDevice: true},
	}
	if err := s.CreateSession(ctx, &sess); err != nil {
		return err
	}

	sessSci := model.ExamSession{
		PaperID:     sciPaper.ID,
		ClassID:     classID1,
		ClassroomID: roomID3,
		Title:       "中原大学 2026-2027 第一学期 · 理工综合素养机考场次",
		AccessCode:  "LZ2017",
		Duration:    150,
		Status:      "active",
		Proctor:     model.ProctorConfig{Fullscreen: false, DetectSwitch: true, DisableCopy: true, SingleDevice: true},
	}
	if err := s.CreateSession(ctx, &sessSci); err != nil {
		return err
	}

	// Seed realistic university student attempts on the Math session
	now := time.Now().UTC()
	subAt := now.Add(-1 * time.Hour)
	a1 := model.Attempt{
		Token: "seed-zyu-001", SessionID: sess.ID, PaperID: mathPaper.ID, StudentName: "顾承泽", StudentNo: "202302010101",
		Status: "submitted", StartedAt: subAt.Add(-105 * time.Minute), DeadlineAt: subAt.Add(15 * time.Minute), SubmittedAt: &subAt,
		Answers: map[string]string{
			"1": "A", "2": "B", "3": "B", "4": "C", "5": "D", "6": "C", "7": "B", "8": "D", "9": "A", "10": "D", "11": "A", "12": "B",
			"13": "2√3", "14": "-5", "15": "2√3/3", "16": "3；40",
			"17": "（1）由面积公式化简得 sinB·sinC = 2/3；（2）求得 cosA = 1/2，A = 60°，余弦定理得 b+c = √33，周长为 3+√33。",
		},
		ObjectiveScore: 80, OverrideScores: map[string]float64{}, SubjectiveScores: map[string]float64{"17": 12}, SubjectiveComments: map[string]string{"17": "步骤严谨，推导完整。"},
		SwitchCount: 0, ProctorEvents: []model.ProctorEvent{}, GradingStatus: "graded",
	}
	a2 := model.Attempt{
		Token: "seed-zyu-002", SessionID: sess.ID, PaperID: mathPaper.ID, StudentName: "苏清禾", StudentNo: "202302010102",
		Status: "submitted", StartedAt: subAt.Add(-98 * time.Minute), DeadlineAt: subAt.Add(22 * time.Minute), SubmittedAt: &subAt,
		Answers: map[string]string{
			"1": "A", "2": "D", "3": "B", "4": "C", "5": "C", "6": "C", "7": "B", "8": "D", "9": "B", "10": "D", "11": "B", "12": "B",
			"13": "2√3", "14": "-5", "15": "2", "16": "3；38",
			"17": "（1）sinB·sinC = 2/3；（2）只算出了 A = 60°，后面时间不够没算完。",
		},
		ObjectiveScore: 52.5, OverrideScores: map[string]float64{}, SubjectiveScores: map[string]float64{}, SubjectiveComments: map[string]string{},
		SwitchCount: 2, ProctorEvents: []model.ProctorEvent{{Type: "tab_switch", Timestamp: subAt.Add(-30 * time.Minute)}}, GradingStatus: "pending",
	}
	a3 := model.Attempt{
		Token: "seed-zyu-003", SessionID: sess.ID, PaperID: mathPaper.ID, StudentName: "叶知秋", StudentNo: "202302010103",
		Status: "submitted", StartedAt: subAt.Add(-112 * time.Minute), DeadlineAt: subAt.Add(8 * time.Minute), SubmittedAt: &subAt,
		Answers: map[string]string{
			"1": "A", "2": "B", "3": "B", "4": "C", "5": "D", "6": "C", "7": "B", "8": "D", "9": "A", "10": "D", "11": "A", "12": "B",
			"13": "2√3", "14": "-5", "15": "2√3/3", "16": "3；40",
			"17": "（1）利用正弦定理与面积公式得 sinBsinC=2/3；（2）余弦定理联立得 b+c=√33，故周长为 3+√33。",
		},
		ObjectiveScore: 75, OverrideScores: map[string]float64{}, SubjectiveScores: map[string]float64{}, SubjectiveComments: map[string]string{},
		SwitchCount: 0, ProctorEvents: []model.ProctorEvent{}, GradingStatus: "pending",
	}
	_ = mathQs
	if err := s.CreateAttempt(ctx, &a1); err != nil {
		return err
	}
	if err := s.CreateAttempt(ctx, &a2); err != nil {
		return err
	}
	return s.CreateAttempt(ctx, &a3)
}
