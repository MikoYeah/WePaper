# WePaper

生产级试卷排版与在线考试系统 —— 单二进制 Go 服务 + SQLite (WAL) + 服务端 Typst 印刷引擎，前端静态内嵌，零依赖自托管，支持横向扩容。

## 核心能力

- **真实物理规格排版**：内置 5 种国内考试真实纸张规格（**8K `389×270mm`**、**A3 `420×297mm`**、**B4 `364×257mm`**、**A4 `210×297mm`**、**16K `184×260mm`**），支持装订密封线、密级标、登分表（含核分人）、考生注意事项、双栏分栏页脚、学生卷/教师讲评卷/B 卷乱序。
- **服务端 Typst 印刷级 PDF 编译**：毫秒级生成矢量 PDF，同时支持下载 `.typ` 源码与浏览器精确 `@page` 尺寸打印。
- **安全隔离的多端在线考试**：
  - 独立考生入口 `/exam/{访问码}`，与管理后台彻底隔离；
  - 考生端接口严格脱敏，**绝不下发标准答案与解析**；
  - 服务端倒计时、逐题增量落库（断网/刷新断点续考）、切屏事件服务端审计、交卷后服务端自动判分客观题。
- **全屏三栏组卷与分屏阅卷**：拖拽调序、按题型归类、实时双向细目表、客观题判分明细条、一键导出 UTF-8 BOM 成绩单 CSV。
- **面向扩容的架构设计**：
  - 无状态 HMAC-SHA256 签名会话（多副本共享 `WEPAPER_SECRET` 即可水平扩展）；
  - `store.Store` 仓储接口解耦持久化层（默认纯 Go SQLite WAL 零 CGO 单文件，可无缝扩展 PostgreSQL）。

## 快速启动

```bash
# 本地开发运行（默认管理员密码 admin123）
WEPAPER_ADMIN_PASSWORD=your_password go run ./cmd/wepaper

# 构建本机二进制
make build

# 交叉编译 Linux x86_64 生产单文件
make build-linux
```

启动后访问：
- 管理后台：`http://localhost:8080/`
- 独立考生入口：`http://localhost:8080/exam/WP2026`

## 环境变量

| 变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `WEPAPER_ADDR` | `:8080` | 监听地址 |
| `WEPAPER_DB_DSN` | `./data/wepaper.db` | SQLite 文件路径 |
| `WEPAPER_ADMIN_PASSWORD` | `admin123` | 管理员登录密码 |
| `WEPAPER_SECRET` | 随机生成 | 无状态 Cookie 签名密钥（多副本部署必填一致） |
| `WEPAPER_TYPST_BIN` | `typst` | Typst 可执行文件路径 |
| `WEPAPER_FONT_DIR` | 空 | 额外字体目录（如思源宋体目录） |
| `WEPAPER_TRUST_PROXY` | `false` | 位于 Nginx/HTTPS 反代后设为 `true` |

## 部署参考

仓库内置 `deploy/wepaper.service`（systemd）、`deploy/nginx.conf`（反向代理）与 `deploy/Dockerfile`（内置 Typst + 思源中文字体）。
