package store

import (
	"context"
	"time"

	"github.com/MikoYeah/WePaper/internal/model"
)

// insertSeedData populates a realistic full-subject 2017 Henan Gaokao (National Volume I)
// dataset covering Chinese, Science Math, English, Science Comprehensive, and Arts Comprehensive.
func (s *SQLiteStore) insertSeedData(ctx context.Context) error {
	defaultSettings := model.Settings{
		OrgName:          "河南省普通高考模拟教研中心",
		DefaultHeader:    "2017年普通高等学校招生全国统一考试（全国Ⅰ卷 · 河南）",
		DefaultFooter:    "机密试卷 · 教研室统一印制",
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

	type qSpec struct {
		q          model.Question
		section    string
		score      float64
		blankLines int
	}

	buildPaper := func(title, subtitle, status string, duration int, pageSize string, specs []qSpec) (*model.Paper, []model.Question, error) {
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
				PageSize: pageSize, Mode: "student", ShowSeal: true, ShowScoreTable: true, ShowFooter: true, ShowNotice: true,
				SecretMark: "绝密★启用前", FontSize: "13px", LineHeight: "1.75", MarginMm: 18, AnswerStyle: "lines",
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
		"2017年普通高等学校招生全国统一考试（河南·全国Ⅰ卷）理科数学",
		"2017年6月7日 · 理科数学（闭卷 · 8K 标准双栏）",
		"locked", 120, "8K", mathSpecs,
	)
	if err != nil {
		return err
	}

	// =========================================================================
	// 2. 2017年河南高考（全国Ⅰ卷）语文（满分 150 分 · 150 分钟）
	// =========================================================================
	chineseSpecs := []qSpec{
		{model.Question{Type: "single", Content: "【论述类文本阅读】关于“气候正义”的理解，下列选项中符合原文意思的一项是（ ）。", Options: []string{"气候正义既是伦理问题，也是关乎全球发展权与生存权的政治经济问题", "气候正义仅针对发达国家的历史碳排放，不涉及发展中国家的未来减排", "气候正义要求所有国家在同一时间承担完全相同的绝对减排量", "气候正义的核心是完全停止工业化进程以恢复自然生态"}, Answer: "A", Analysis: "原文强调气候正义涵盖代际公平、共同但有区别的责任以及发展权与生存权。", Difficulty: 2, Tags: []string{"语文", "现代文阅读", "2017河南高考"}}, "一、现代文阅读", 3, 0},
		{model.Question{Type: "single", Content: "【文言文阅读】对《宋书·谢弘微传》中下列加点词语的相关内容解说，不正确的一项是（ ）。", Options: []string{"“以父爵封”中的“爵”指古代君主对贵戚功臣的封赐等级", "“母忧去职”中的“母忧”指母亲去世，古代官员需丁忧守制", "“义熙初”中的“义熙”是东晋安帝的年号", "“太祖”通常指一个朝代中功绩最卓著的守成之君，而非开国皇帝"}, Answer: "D", Analysis: "“太祖”一般用于开国皇帝的庙号，而非守成之君。", Difficulty: 2, Tags: []string{"语文", "文言文", "2017河南高考"}}, "二、古代诗文阅读", 3, 0},
		{model.Question{Type: "short", Content: "【文言文翻译】把文中画横线的句子翻译成现代汉语：（1）性宽博，无喜愠，末年尝与客弈，局未终而卒。（2）弘微家素贫俭，而所继丰泰，唯受书数千卷，遗财禄秩，一不关豫。", Options: []string{}, Answer: "（1）性情宽厚博大，没有喜怒之色，晚年曾与客人下棋，棋局尚未结束就去世了。（2）谢弘微家中向来贫寒节俭，而所继承的产业丰厚富裕，他只接受了几千卷书，其余遗产俸禄一概不加过问。", Analysis: "采分点：宽博、喜愠、素、丰泰、关豫。", Difficulty: 3, Tags: []string{"语文", "文言翻译", "2017河南高考"}}, "二、古代诗文阅读", 10, 4},
		{model.Question{Type: "short", Content: "【古代诗歌鉴赏】阅读欧阳修《礼部贡院阅进士就试》，赏析“无哗战士衔枚勇，下笔春蚕食叶声”一联的艺术手法与表达效果。", Options: []string{}, Answer: "运用比喻与以动衬静（视听结合）：将安静有序的考场比作衔枚疾进的军营，将考生沙沙作响的书写声比作春蚕食叶，既表现考场肃穆紧张的氛围，又流露出主考官对才俊辈出的欣喜与赞许。", Analysis: "答出比喻、以声衬静及情感态度各得 2 分。", Difficulty: 3, Tags: []string{"语文", "古诗鉴赏", "2017河南高考"}}, "二、古代诗文阅读", 6, 4},
		{model.Question{Type: "fill", Content: "【名篇名句默写】（1）曹操《观沧海》中“____，____”两句描写了海水荡漾、峰峦矗立的壮阔景象。（2）杜牧《阿房宫赋》中以“____，____”告诫后人若不吸取教训将重蹈覆辙。", Options: []string{}, Answer: "水何澹澹；山岛竦峙；后人哀之而不鉴之；亦使后人而复哀后人也", Analysis: "注意“澹”“竦”“峙”“鉴”字形无误。", Difficulty: 2, Tags: []string{"语文", "名句默写", "2017河南高考"}}, "二、古代诗文阅读", 5, 0},
		{model.Question{Type: "single", Content: "【语言文字运用】下列各句中加点成语的使用，全都不正确的一项是（ ）。①比赛过后，教练希望大家重整旗鼓，继续以高昂的士气备战。②这幅画构思巧妙，笔墨淋漓，真是巧夺天工的自然奇观。③他平时不声不响，关键时刻却能一鸣惊人。", Options: []string{"①②", "仅②", "①③", "②③"}, Answer: "B", Analysis: "“巧夺天工”指人工技艺胜过天然，不能形容“自然奇观”。", Difficulty: 2, Tags: []string{"语文", "成语辨析", "2017河南高考"}}, "三、语言文字运用", 3, 0},
		{model.Question{Type: "single", Content: "下列各句中，没有语病的一句是（ ）。", Options: []string{"根据本报和部分出版机构联合开展的调查显示，儿童的阅读启蒙集中在 1–2 岁之间。", "为了培养学生关心他人的美德，我们学校决定组织开展义工服务活动，三个月内要求每名学生完成 20 个小时的义工服务。", "在互联网时代，各领域发展都需要速度更快、成本更低的信息网络，网络提速降费能够带动“互联网+”深入发展。", "面对突然发生的灾难，一个地方抗灾能力的强弱既取决于当地经济实力的雄厚，更取决于政府的应急机制。"}, Answer: "C", Analysis: "A 句式杂糅（根据……显示）；B 语序不当；D 一面对两面（强弱 vs 雄厚）。", Difficulty: 3, Tags: []string{"语文", "病句辨析", "2017河南高考"}}, "三、语言文字运用", 3, 0},
		{model.Question{Type: "short", Content: "【2017年全国Ⅰ卷高考作文】据近期一项对来华留学生的调查，他们较为关注的“中国关键词”有：一带一路、大熊猫、广场舞、中华美食、长城、共享单车、京剧、空气污染、美丽乡村、食品安全、高铁、移动支付。请从中选择两三个关键词来呈现你所认识的中国，写一篇文章帮助外国青年读懂中国。要求选好关键词，使之形成有机的关联；选好角度，明确文体，自拟标题；不要套作，不得抄袭；不少于 800 字。", Options: []string{}, Answer: "【评分标准】一类文（50–60分）：有机关联 2–3 个关键词（如“高铁+移动支付+共享单车”呈现当代中国效率与创新，或“中华美食+美丽乡村+食品安全”辩证呈现传统与治理），立意深刻，结构严谨，语言富有文采。", Analysis: "切忌孤立罗列关键词，需建立内在逻辑联系。", Difficulty: 4, Tags: []string{"语文", "高考作文", "2017河南高考"}}, "四、写作", 60, 12},
	}
	if _, _, err := buildPaper(
		"2017年普通高等学校招生全国统一考试（河南·全国Ⅰ卷）语文",
		"2017年6月7日 · 语文（闭卷 · 8K 标准双栏）",
		"locked", 150, "8K", chineseSpecs,
	); err != nil {
		return err
	}

	// =========================================================================
	// 3. 2017年河南高考（全国Ⅰ卷）英语（满分 150 分 · 120 分钟）
	// =========================================================================
	englishSpecs := []qSpec{
		{model.Question{Type: "single", Content: "【阅读理解 A】Pacific Science Center Guide — Which of the following is true about visiting the Pacific Science Center?", Options: []string{"Visitors can bring their own food into the exhibition halls", "Group reservations are required at least two weeks in advance", "The center is open every day including Thanksgiving", "Parking is completely free for all visitors"}, Answer: "B", Analysis: "Details in the Visitor Information section specify advance group booking.", Difficulty: 2, Tags: []string{"英语", "阅读理解", "2017河南高考"}}, "一、阅读理解", 2, 0},
		{model.Question{Type: "single", Content: "【阅读理解 B】In the story of rescuing the baby owl, why did the author decide to build a wooden nest box?", Options: []string{"To sell it to the local wildlife center", "To give the owlet a safe shelter high in the tree where its parents could still feed it", "To keep the owl indoors as a pet", "To protect the tree from strong winds"}, Answer: "B", Analysis: "The author placed the nest box in the tree so the adult owls could continue feeding the chick.", Difficulty: 2, Tags: []string{"英语", "阅读理解", "2017河南高考"}}, "一、阅读理解", 2, 0},
		{model.Question{Type: "single", Content: "【阅读理解 C】What is the main idea of the passage about jazz music and its cultural impact?", Options: []string{"Jazz has completely lost its audience among young people", "Jazz bridged cultural divides and evolved through constant improvisation", "Jazz originated solely from European classical traditions", "Modern pop music has no connection to jazz"}, Answer: "B", Analysis: "The passage highlights improvisation and cross-cultural exchange in jazz history.", Difficulty: 3, Tags: []string{"英语", "阅读理解", "2017河南高考"}}, "一、阅读理解", 2, 0},
		{model.Question{Type: "single", Content: "【完形填空】While high school does not generally encourage students to explore new aspects of life, college sets the stage for that ____.", Options: []string{"exploration", "competition", "graduation", "examination"}, Answer: "A", Analysis: "Corresponds directly to 'explore new aspects of life' in the first clause.", Difficulty: 2, Tags: []string{"英语", "完形填空", "2017河南高考"}}, "二、语言知识运用", 1.5, 0},
		{model.Question{Type: "fill", Content: "【语法填空】There has been a recent trend in the food service industry toward lower fat content and less salt. This trend, which was started by the medical community as a method of fighting heart disease, has had some unintended side ____ (effect). Fat and salt are very important parts of a diet. They are required ____ (process) the food that we eat.", Options: []string{}, Answer: "effects；to process", Analysis: "some 修饰可数名词复数 effects；be required to do sth. 表“被需要去做某事”。", Difficulty: 2, Tags: []string{"英语", "语法填空", "2017河南高考"}}, "二、语言知识运用", 15, 0},
		{model.Question{Type: "short", Content: "【书面表达】假定你是李华，正在教你的英国朋友 Leslie 学习汉语。请你写封邮件告知下次上课的计划。内容包括：1. 时间和地点；2. 内容：学习唐诗；3. 课前准备：简要了解唐朝的历史。注意：词数 100 左右。", Options: []string{}, Answer: "Dear Leslie, I'm writing to inform you of our next Chinese lesson scheduled for 3:00 p.m. this Friday in the school library. We will learn Tang poetry, one of the greatest treasures of Chinese literature. To help you appreciate the poems better, please read a brief introduction to the history of the Tang Dynasty beforehand. Looking forward to seeing you! Yours, Li Hua", Analysis: "涵盖时间地点、学习唐诗、课前准备三大要点，语言得体连贯。", Difficulty: 3, Tags: []string{"英语", "书面表达", "2017河南高考"}}, "三、写作", 25, 8},
	}
	if _, _, err := buildPaper(
		"2017年普通高等学校招生全国统一考试（河南·全国Ⅰ卷）英语",
		"2017年6月8日 · 英语（闭卷 · 8K 标准双栏）",
		"locked", 120, "8K", englishSpecs,
	); err != nil {
		return err
	}

	// =========================================================================
	// 4. 2017年河南高考（全国Ⅰ卷）理科综合（物理/化学/生物 · 300分 · 150分钟）
	// =========================================================================
	sciSpecs := []qSpec{
		{model.Question{Type: "single", Content: "【生物】细胞间信息交流的方式有多种。在哺乳动物卵巢细胞分泌的雌激素作用于乳腺细胞的过程中，以及精子进入卵细胞的过程中，细胞间信息交流的实现分别依赖于（ ）。", Options: []string{"血液运输，突触传递", "淋巴运输，突触传递", "淋巴运输，胞间连丝传递", "血液运输，细胞间直接接触"}, Answer: "D", Analysis: "雌激素通过体液（血液）运输作用于靶细胞；受精时精子与卵细胞通过细胞膜直接接触识别。", Difficulty: 2, Tags: []string{"生物", "理综", "2017河南高考"}}, "一、生物选择题", 6, 0},
		{model.Question{Type: "single", Content: "【生物】下列关于细胞结构与成分的叙述，错误的是（ ）。", Options: []string{"细胞膜的完整性可用台盼蓝染色法进行检测", "检测氨基酸的含量可用双缩脲试剂进行显色", "若要观察处于细胞分裂中期的染色体可用醋酸洋红液染色", "斐林试剂是含有 $Cu^{2+}$ 的碱性溶液，可被葡萄糖还原成砖红色"}, Answer: "B", Analysis: "双缩脲试剂检测的是肽键（蛋白质），不能检测游离氨基酸。", Difficulty: 2, Tags: []string{"生物", "理综", "2017河南高考"}}, "一、生物选择题", 6, 0},
		{model.Question{Type: "single", Content: "【化学】下列生活用品中主要由合成纤维制造的是（ ）。", Options: []string{"尼龙绳", "宣纸", "羊绒衫", "棉衬衣"}, Answer: "A", Analysis: "尼龙属于合成纤维；宣纸、棉衬衣主要成分为纤维素，羊绒衫主要成分为蛋白质。", Difficulty: 1, Tags: []string{"化学", "理综", "2017河南高考"}}, "二、化学选择题", 6, 0},
		{model.Question{Type: "single", Content: "【化学】设 $N_A$ 为阿伏加德罗常数值。下列有关叙述正确的是（ ）。", Options: []string{"$14\\text{g}$ 乙烯和丙烯混合气体中的氢原子数为 $2N_A$", "$1\\text{mol } N_2$ 与 $4\\text{mol } H_2$ 反应生成的 $NH_3$ 分子数为 $2N_A$", "$1\\text{mol } Fe$ 溶于过量硝酸，电子转移数为 $2N_A$", "标准状况下，$2.24\\text{L } CCl_4$ 含有的共价键数为 $0.4N_A$"}, Answer: "A", Analysis: "乙烯与丙烯最简式均为 $CH_2$，$14\\text{g}$ 含 $1\\text{mol } CH_2$，氢原子数为 $2N_A$。", Difficulty: 3, Tags: []string{"化学", "阿伏加德罗常数", "2017河南高考"}}, "二、化学选择题", 6, 0},
		{model.Question{Type: "single", Content: "【物理】将质量为 $1.00\\text{kg}$ 的模型火箭点火升空，$50\\text{g}$ 燃烧的燃气以大小为 $600\\text{m/s}$ 的速度从火箭喷口在很短时间内喷出。在燃气喷出后的瞬间，火箭的动量大小为（喷出过程中重力和空气阻力可忽略）（ ）。", Options: []string{"$30\\text{kg}\\cdot\\text{m/s}$", "$5.7\\times 10^2\\text{kg}\\cdot\\text{m/s}$", "$6.0\\times 10^2\\text{kg}\\cdot\\text{m/s}$", "$6.3\\times 10^2\\text{kg}\\cdot\\text{m/s}$"}, Answer: "A", Analysis: "动量守恒：$p_{\\text{火箭}} = p_{\\text{燃气}} = 0.05 \\times 600 = 30\\text{kg}\\cdot\\text{m/s}$。", Difficulty: 2, Tags: []string{"物理", "动量守恒", "2017河南高考"}}, "三、物理选择题", 6, 0},
		{model.Question{Type: "multiple", Content: "【物理·多选】在一静止点电荷的电场中，任一点的电势 $\\varphi$ 与该点到点电荷的距离 $r$ 的关系如图所示。电场中四个点 $a,b,c,d$ 的电场强度大小分别为 $E_a,E_b,E_c,E_d$。点 $a$ 到点电荷的距离 $r_a$ 与点 $a$ 的电势 $\\varphi_a$ 已在图中用坐标 $(r_a,\\varphi_a)$ 标出，下列说法正确的是（ ）。", Options: []string{"该点电荷带正电", "$E_a$ 与 $E_b$ 的大小之比为 $4:1$", "将一负试探电荷从 $a$ 移到 $c$，电场力做正功", "沿电场线方向电势逐渐降低"}, Answer: "A,B,D", Analysis: "离点电荷越近电势越高故带正电；负电荷向低电势移动电场力做负功。", Difficulty: 3, Tags: []string{"物理", "静电场", "2017河南高考"}}, "三、物理选择题", 6, 0},
		{model.Question{Type: "short", Content: "【物理计算题】真空中存在电场强度大小为 $E_1$ 的匀强电场，一带电油滴在该电场中竖直向上做匀速直线运动，速度大小为 $v_0$。在油滴处于位置 $A$ 时，将电场强度的大小突然增大到某值，但保持其方向不变。持续一段时间 $t_1$ 后，又突然将电场反向，但保持其大小不变；再持续同样一段时间后，油滴运动到 $B$ 点，速度变为零。求 $A,B$ 两点间的距离。", Options: []string{}, Answer: "先由平衡得 $qE_1=mg$，设增大后电场为 $E_2$，联立匀变速运动位移与速度公式求得 $x_{AB} = \\frac{v_0 t_1}{2} + \\dots$（按运动学分段列式给分）。", Analysis: "考查牛顿第二定律与匀变速直线运动多过程综合分析。", Difficulty: 4, Tags: []string{"物理", "电场与运动", "2017河南高考"}}, "四、非选择题", 20, 6},
		{model.Question{Type: "short", Content: "【化学工艺流程】$Li_4Ti_5O_{12}$ 和 $LiFePO_4$ 都是锂离子电池的电极材料，可利用钛铁矿（主要成分为 $FeTiO_3$，还含有少量 $MgO, SiO_2$ 等杂质）来制备。请写出“酸浸”时 $FeTiO_3$ 与盐酸反应生成 $TiOCl_4^{2-}$ 的离子方程式，并说明滤渣 1 的主要成分。", Options: []string{}, Answer: "离子方程式：$FeTiO_3 + 4H^+ + 4Cl^- = Fe^{2+} + TiOCl_4^{2-} + 2H_2O$；滤渣 1 主要成分为 $SiO_2$。", Analysis: "$SiO_2$ 不与盐酸反应留在滤渣中。", Difficulty: 3, Tags: []string{"化学", "工艺流程", "2017河南高考"}}, "四、非选择题", 15, 5},
	}
	if _, _, err := buildPaper(
		"2017年普通高等学校招生全国统一考试（河南·全国Ⅰ卷）理科综合",
		"2017年6月8日 · 物理 / 化学 / 生物（闭卷 · 8K 标准双栏）",
		"locked", 150, "8K", sciSpecs,
	); err != nil {
		return err
	}

	// =========================================================================
	// 5. 2017年河南高考（全国Ⅰ卷）文科综合（政治/历史/地理 · 300分 · 150分钟）
	// =========================================================================
	artsSpecs := []qSpec{
		{model.Question{Type: "single", Content: "【地理】近年来，我国东部沿海地区工业生产面临“用工荒”局面。根据相关知识，东部沿海地区出现“用工荒”的主要原因不包括（ ）。", Options: []string{"中西部地区承接产业转移，本地就业机会增加", "东部地区生活成本上升，务工净收益下降", "新生代农民工就业观念转变", "东部地区人口自然增长率急剧上升导致劳动力过剩"}, Answer: "D", Analysis: "“用工荒”是劳动力短缺，而非过剩。", Difficulty: 2, Tags: []string{"地理", "文综", "2017河南高考"}}, "一、地理选择题", 4, 0},
		{model.Question{Type: "single", Content: "【政治】甲与乙是互补商品，甲商品具有需求弹性。假定甲的价格下降，其他条件不变，则乙的需求变动图示应表现为（ ）。", Options: []string{"需求曲线向右平移", "需求曲线向左平移", "沿原需求曲线向下移动", "供给曲线向左平移"}, Answer: "A", Analysis: "甲降价导致甲需求量增加，作为互补品的乙在自身价格不变情况下需求增加，需求曲线右移。", Difficulty: 2, Tags: []string{"政治", "经济生活", "2017河南高考"}}, "二、政治选择题", 4, 0},
		{model.Question{Type: "single", Content: "【历史】周灭商之后，推行分封制，如封武王弟康叔于卫，都朝歌（今河南淇县）；封周公长子伯禽于鲁，都奄（今山东曲阜）；封召公奭于燕，都蓟（今北京）。分封（ ）。", Options: []string{"推动了文化的交流与文化认同", "强化了君主专制权力", "实现了王室对地方的直接控制", "确立了贵族世袭特权"}, Answer: "A", Analysis: "分封制将周文化传播到中原及周边地区，增强了华夏文化认同。", Difficulty: 2, Tags: []string{"历史", "古代政治", "2017河南高考"}}, "三、历史选择题", 4, 0},
		{model.Question{Type: "single", Content: "【历史】明前中期，朝廷在饮食器具使用上有一套严格规定，例如官员不得使用玉制器皿等。到明后期，连低级官员乃至普通人家也都使用玉制器皿。这一变化反映了（ ）。", Options: []string{"君主专制统治逐渐加强", "经济发展冲击等级秩序", "市民兴起瓦解传统伦理", "低级官员易染奢靡风气"}, Answer: "B", Analysis: "明后期商品经济繁荣，财富增长冲击了传统礼制等级规范。", Difficulty: 3, Tags: []string{"历史", "明清经济", "2017河南高考"}}, "三、历史选择题", 4, 0},
		{model.Question{Type: "short", Content: "【政治材料题】结合我国消费品供给侧结构性改革材料，运用经济生活知识，说明消费升级如何推动制造业高质量发展。", Options: []string{}, Answer: "①消费对生产具有反作用，消费升级形成新的市场需求，引导制造业调整产品结构与转型升级；②倒逼企业加大研发投入、提升品质与品牌附加值；③催生新业态与新模式，推动供给侧结构性改革。", Analysis: "紧扣消费反作用、企业创新与供给侧改革三点作答。", Difficulty: 3, Tags: []string{"政治", "主观大题", "2017河南高考"}}, "四、综合材料题", 14, 5},
		{model.Question{Type: "short", Content: "【历史论述题】阅读 14–17 世纪中外历史事件简表，从表中提取相互关联的中外历史信息，自拟论题，并结合所学知识予以阐述。（要求：写明论题，中外关联，史论结合）", Options: []string{}, Answer: "【示例论题】15–17世纪新航路开辟推动了东西方经济与文化的交汇。【阐述】新航路开辟后，美洲白银大量流入中国，推动明代一条鞭法与白银货币化；同时传教士来华带来西方天文历法，西学东渐与东学西渐并存。", Analysis: "要求论题明确、中外史实准确关联、逻辑清晰。", Difficulty: 4, Tags: []string{"历史", "开放论述", "2017河南高考"}}, "四、综合材料题", 12, 6},
	}
	if _, _, err := buildPaper(
		"2017年普通高等学校招生全国统一考试（河南·全国Ⅰ卷）文科综合",
		"2017年6月8日 · 政治 / 历史 / 地理（闭卷 · 8K 标准双栏）",
		"locked", 150, "8K", artsSpecs,
	); err != nil {
		return err
	}

	// =========================================================================
	// Default Exam Session bound to 2017 Henan Gaokao Science Math
	// =========================================================================
	sess := model.ExamSession{
		PaperID:    mathPaper.ID,
		Title:      "2017年河南高考理科数学全真模拟考场",
		AccessCode: "HN2017",
		Duration:   120,
		Status:     "active",
		Proctor:    model.ProctorConfig{Fullscreen: true, DetectSwitch: true, DisableCopy: true},
	}
	if err := s.CreateSession(ctx, &sess); err != nil {
		return err
	}

	// Seed 2 realistic candidate attempts on the Math paper
	now := time.Now().UTC()
	subAt := now.Add(-1 * time.Hour)
	a1 := model.Attempt{
		Token: "seed-hn-001", SessionID: sess.ID, PaperID: mathPaper.ID, StudentName: "林致远", StudentNo: "174101001",
		Status: "submitted", StartedAt: subAt.Add(-105 * time.Minute), DeadlineAt: subAt.Add(15 * time.Minute), SubmittedAt: &subAt,
		Answers: map[string]string{
			"1": "A", "2": "B", "3": "B", "4": "C", "5": "D", "6": "C", "7": "B", "8": "D", "9": "A", "10": "D", "11": "A", "12": "B",
			"13": "2√3", "14": "-5", "15": "2√3/3", "16": "3；40",
			"17": "（1）由面积公式化简得 sinB·sinC = 2/3；（2）求得 cosA = 1/2，A = 60°，余弦定理得 b+c = √33，周长为 3+√33。",
		},
		ObjectiveScore: 80, OverrideScores: map[string]float64{}, SubjectiveScores: map[string]float64{}, SubjectiveComments: map[string]string{},
		SwitchCount: 0, ProctorEvents: []model.ProctorEvent{}, GradingStatus: "pending",
	}
	a2 := model.Attempt{
		Token: "seed-hn-002", SessionID: sess.ID, PaperID: mathPaper.ID, StudentName: "陈思琪", StudentNo: "174101002",
		Status: "submitted", StartedAt: subAt.Add(-98 * time.Minute), DeadlineAt: subAt.Add(22 * time.Minute), SubmittedAt: &subAt,
		Answers: map[string]string{
			"1": "A", "2": "D", "3": "B", "4": "C", "5": "C", "6": "C", "7": "B", "8": "D", "9": "B", "10": "D", "11": "B", "12": "B",
			"13": "2√3", "14": "-5", "15": "2", "16": "3；38",
			"17": "（1）sinB·sinC = 2/3；（2）只算出了 A = 60°，后面时间不够没算完。",
		},
		ObjectiveScore: 52.5, OverrideScores: map[string]float64{}, SubjectiveScores: map[string]float64{}, SubjectiveComments: map[string]string{},
		SwitchCount: 2, ProctorEvents: []model.ProctorEvent{{Type: "tab_switch", Timestamp: subAt.Add(-30 * time.Minute)}}, GradingStatus: "pending",
	}
	_ = mathQs
	if err := s.CreateAttempt(ctx, &a1); err != nil {
		return err
	}
	if err := s.CreateAttempt(ctx, &a2); err != nil {
		return err
	}
	return nil
}
