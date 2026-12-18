<div align="center">

# WePaper

**印刷级试卷排版 · 纸质答题卡 OMR 网阅 · 在线机考与实时教室监考一体化系统**

单二进制 Go 服务 + SQLite (WAL) + 服务端 Typst 排版引擎 · 零外部依赖 · 开箱即用 · 支持学校 / 企业双模式

[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![SQLite](https://img.shields.io/badge/SQLite-WAL%20Zero--CGO-003B57?style=flat-square&logo=sqlite&logoColor=white)](https://sqlite.org/)
[![Typst](https://img.shields.io/badge/Typst-Print%20Engine-239DAD?style=flat-square)](https://typst.app/)
[![Binary](https://img.shields.io/badge/Single%20Binary-~12MB-18181B?style=flat-square)](#快速启动)

</div>

<p align="center">
  <img src="docs/screenshots/01-print-studio-dark.png" alt="WePaper 印刷级 8K 双栏排版中心（深色模式）" width="100%" />
</p>

---

## 核心特性

### 1. 印刷级真实试卷排版与所见即所得组卷
- **5 种国内考试真实物理规格**：`8K (389×270mm)`、`A3 (420×297mm)`、`B4 (364×257mm)`、`A4 (210×297mm)`、`16K (184×260mm)`，按真实毫米比例分页渲染，支持左右栏分栏页脚、绝密标、装订密封线、卷首登分表、考生注意事项与相对原子质量表。
- **卷面直接组卷**：直接在真实纸张画布上选题、现场新写、拖拽调序、按题型归类，右侧实时联动「卷面版式」与「双向细目表」。
- **多版本一键切换与导出**：支持学生卷 / 教师讲评卷 / B 卷乱序、独立参考答案与双向细目表导出；支持服务端 **Typst** 毫秒级矢量 PDF 编译、`.typ` 源码下载及浏览器精确 `@page` 打印。
- **全格式录题**：支持完整 **KaTeX** 数学/化学公式、SVG/图片插图、英语听力音频、`.docx` / `.txt` / `.json` 真题导入及 OpenAI 兼容视觉模型拍照识题（OCR）。

<p align="center">
  <img src="docs/screenshots/02-paper-builder.png" alt="所见即所得 8K 真实卷面组卷编辑器" width="100%" />
</p>

### 2. 配套标准网阅纸质答题卡 & 工业级批量 OMR 扫卡
- **自动生成标准网阅答题卡**：内置四角定位黑块、14 位准考证号与条码/二维码区、5 题一组 2B 填涂区、超框无效提醒、语文 800/1000 字作文方格、英语写作横线与解答题黑框。
- **批量 OMR 扫卡与网阅**：纯浏览器端四角定位自动透视纠偏（Homography Deskew）、条码/二维码自动识别考生号与花名册匹配、客观题自动读卡判分、主观题按框自动切图入库进入网阅队列。

<p align="center">
  <img src="docs/screenshots/03-answer-sheet.png" alt="标准网阅纸质答题卡生成与打印" width="100%" />
</p>

### 3. 纯净在线考场 & 教室座位实时监考
- **独立隔离考生端 (`/exam/{访问码}`) & 零泄题设计**：考生端接口严格脱敏，绝不下发标准答案与解析；支持服务端统一计时、逐题增量落库、断网本地暂存与恢复自动补传、字号缩放（`A- / A+`）与三态答题卡。
- **轻量浏览器端防作弊加固**：单设备互踢、可选题序/选项乱序、拦截 `F12`/开发者工具/右键/复制/粘贴/打印、DevTools 开启主动探测上报、背景斜向「姓名 + 学号」防拍屏溯源水印。
- **模拟真实教室座位的实时监考看板**：按机房/教室实际排座矩阵呈现考生实时作答进度、切屏告警红标、未入场/疑似缺考名单，支持全员广播、单人发警告、延时与一键强制收卷。

<table>
  <tr>
    <td width="50%">
      <img src="docs/screenshots/04-online-exam.png" alt="纯净在线考场（考生端）" width="100%" />
      <p align="center"><sub>纯净在线考场（KaTeX 公式 · 溯源水印 · 断点续考）</sub></p>
    </td>
    <td width="50%">
      <img src="docs/screenshots/05-classroom-proctor.png" alt="教室座位实时监考看板" width="100%" />
      <p align="center"><sub>教室座位实时监考看板（实时切屏告警 · 全员广播 · 缺考追踪）</sub></p>
    </td>
  </tr>
</table>

### 4. 分屏流水阅卷、学情诊断与组织权限（学校 / 企业双模式）
- **高效阅卷台**：支持「按卷批阅」与「按题流水批阅」，顶部自带全卷客观题绿/黄判分明细条，主观题支持 `0 / 半分 / 满分` 快捷打分与评语，一键导出 UTF-8 BOM 成绩单 CSV 与高频错题讲评本。
- **学校 / 企业双模式一键切换**：在「设置 → 组织与卷头」内置组织模式切换，一套底层模型同时适配 **高校/中小学**（校徽、学段、校区、院系/年级、行政班、学号、教职工）与 **企业/公司**（企业 Logo、行业、职场、部门、团队、工号、考官/评委），内置 RBAC 权限与 SQLite `VACUUM INTO` 在线原子热备。

<table>
  <tr>
    <td width="50%">
      <img src="docs/screenshots/06-grading-workspace.png" alt="分屏阅卷台与客观题明细条" width="100%" />
      <p align="center"><sub>分屏阅卷与成绩（客观题明细 · 快捷打分 · 流水阅卷）</sub></p>
    </td>
    <td width="50%">
      <img src="docs/screenshots/07-analytics.png" alt="成绩统计与高频错题学情诊断" width="100%" />
      <p align="center"><sub>学情诊断（分数段分布 · 小题得分率 · 一键导出高频错题本）</sub></p>
    </td>
  </tr>
</table>

<p align="center">
  <img src="docs/screenshots/08-org-management.png" alt="多校区教务与组织花名册" width="100%" />
</p>

---

## 快速启动

### 方式一：源码直接运行

```bash
# 本地运行（首次启动自动初始化示例数据库与矢量校徽）
go run ./cmd/wepaper

# 编译本机单二进制（约 12MB，前端资源已内嵌）
make build
./bin/wepaper

# 交叉编译 Linux x86_64 生产单文件（零 CGO 依赖）
make build-linux
```

启动后访问：
- **管理后台**：`http://localhost:8080/`（默认管理员：`admin` / `admin123`）
- **独立考生入口**：`http://localhost:8080/exam/ZYU2026` 或 `http://localhost:8080/exam/LZ2017`

### 方式二：Docker / 服务器部署

仓库 `deploy/` 目录内置生产级部署模板：
- `deploy/Dockerfile`：多阶段构建，内置 `typst` CLI 与思源中文字体（`Noto Serif CJK SC`），开箱支持服务端矢量 PDF 导出；
- `deploy/wepaper.service`：`systemd` 守护进程配置；
- `deploy/nginx.conf`：Nginx 反向代理与 HTTPS 配置模板。

---

## 环境变量

| 变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `WEPAPER_ADDR` | `:8080` | 服务监听地址 |
| `WEPAPER_DB_DSN` | `./data/wepaper.db` | SQLite 数据库文件路径（自动启用 WAL 模式） |
| `WEPAPER_ADMIN_PASSWORD` | `admin123` | 默认管理员初始密码 |
| `WEPAPER_SECRET` | 随机生成 | 无状态 HMAC-SHA256 Cookie 签名密钥（多副本部署必填一致） |
| `WEPAPER_TYPST_BIN` | `typst` | Typst 可执行文件路径（未安装时自动回退浏览器精确打印） |
| `WEPAPER_FONT_DIR` | 空 | 额外字体目录路径（如思源宋体目录） |
| `WEPAPER_TRUST_PROXY` | `false` | 位于 Nginx / Caddy HTTPS 反代后请设为 `true` |

---

## 架构特点

- **单二进制自托管**：Go 标准库 HTTP 路由 + `embed.FS` 内嵌前端 + 纯 Go SQLite（零 CGO），单核 1G 内存轻量服务器即可流畅运行。
- **面向扩容解耦**：无状态签名会话（共享 `WEPAPER_SECRET` 即可水平扩展），持久化层通过 `store.Store` 接口解耦，后续可平滑切换至 PostgreSQL。
- **每日自动热备**：基于 SQLite `VACUUM INTO` 在线原子热备，不阻塞考试交卷，自动保留近 7 份快照并支持后台一键下载 `.db`。
