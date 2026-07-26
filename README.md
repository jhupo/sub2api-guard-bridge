# sub2api-guard-bridge

[![CI](https://github.com/jhupo/sub2api-guard-bridge/actions/workflows/ci.yml/badge.svg)](https://github.com/jhupo/sub2api-guard-bridge/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

sub2api 安全审计适配层：把 **NVIDIA Safety Guard / Content Safety** 模型的返回，转换成 sub2api 需要的格式，并附带一个控制台风格的管理后台与实时分析仪表盘。

- **提示词审计**：`/v1/chat/completions` → Qwen3Guard 两行格式
- **内容审核**：`/v1/moderations` → OpenAI Moderations 结构
- 上游 Key / Model **透传**（来自 sub2api），本服务只改 Base URL
- 内置并发治理、fail-open 可观测、分钟级分析、审计落盘、会话式管理后台

仓库：https://github.com/jhupo/sub2api-guard-bridge

## 架构

```text
sub2api  --(key/model/text)-->  guard-bridge  --(NVIDIA chat)-->  integrate.api.nvidia.com
   ^                               |
   |                               +-- 并发限流 / metrics / stats / events / admin SPA
   +-------- Qwen2lines / moderations JSON --------+
```

后端是纯 Go（仅标准库，无 CGO），管理后台是 React 19 + TypeScript + Vite + Tailwind + shadcn/ui 的单页应用，构建后通过 `go:embed` 打进同一个二进制，运行时无外部资源依赖。

## 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go 1.22+（标准库）、`net/http`、`go:embed` |
| 前端 | React 19 · TypeScript · Vite 8 · Tailwind CSS 4 · shadcn/ui + Radix · TanStack Query · React Hook Form · Zod · Recharts |
| 部署 | 多阶段 Docker（Node 构建 SPA → Go 交叉编译 → Alpine 运行时）、docker compose |

## sub2api 节点填写

### 提示词审计

| 字段 | 值 |
|---|---|
| Base URL | `http://127.0.0.1:18000` |
| API Key | 英伟达 `nvapi-...` |
| Model | `nvidia/llama-3.1-nemotron-safety-guard-8b-v3` |

### 内容审核

| 字段 | 值 |
|---|---|
| Base URL | `http://127.0.0.1:18000` |
| API Key | 英伟达 `nvapi-...` |
| Model | `nvidia/nemotron-3.5-content-safety` |

> 适配层不写死 key/model；只按模型名选择解析 profile。

### ⚠️ 对接关键（经 sub2api 源码核对，不遵守会 404/401）

这两项是 sub2api 的**两个独立功能**（提示词审计 = 安全审计端点；内容审核 = 内容审计配置），需分别配置。核对 sub2api 源码后有三条硬性要求：

1. **Base URL 必须是 bridge 根，且不要带 `/v1`。** sub2api 的内容审核走 `JoinPath(base, "/v1/moderations")` 且**不剥** `/v1`——填 `http://bridge:18000/v1` 会变成 `/v1/v1/moderations` 直接 404。填 `http://bridge:18000` 时两条路径都能正确解析（提示词审计 → `/v1/chat/completions`，内容审核 → `/v1/moderations`）。
2. **两个端点都必须配置非空的英伟达 Key。** bridge 要求 Bearer 令牌（缺失返回 401），并将其透传给英伟达；sub2api 只在配置了 token/apiKey 时才发 `Authorization` 头。
3. **内容审核的 Base URL 和 Model 必须显式覆盖默认值**（sub2api 默认指向 `https://api.openai.com` + `omni-moderation-latest`，不改就打不到 bridge）。

### 判定映射（供调阈值参考）

- 提示词审计输出为 Qwen3Guard 两行格式，sub2api 直接解析 `Safety` / `Categories`。
- 内容审核：sub2api **忽略响应里的 `flagged` 字段**，改用它自己的每类别阈值比对 `category_scores` 自行判定。bridge 保证**任何 `unsafe` 判定的分数都越过 sub2api 全部默认阈值**（最高为 harassment 0.98）。
- `controversial`（需注意）判定的分数**低于** sub2api 默认阈值，因此默认**不会**被 sub2api 拦截（视为提示而非阻断）。若需拦截 controversial，请在 sub2api 侧调低对应类别阈值。

## 快速启动

### Docker（推荐）

镜像内部会依次构建 SPA、交叉编译 Go、打包进 Alpine，无需本地装 Node/Go：

```bash
cp deploy/.env.example deploy/.env
# 必须先设置至少 16 个字符的 ADMIN_TOKEN
docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d --build
```

docker 对外发布 `18000`（映射到容器内 `8000`）。若 sub2api 与本服务在**同一台宿主的不同容器**里，sub2api 用宿主网关访问（如 `http://172.17.0.1:18000`）或把两者放进同一 docker 网络后用 `http://sub2api-guard-bridge:8000`；公网宿主建议后者或加防火墙。

### 本地开发

后端：

```bash
# Windows PowerShell
$env:UPSTREAM_BASE_URL="https://integrate.api.nvidia.com/v1"
$env:ADMIN_TOKEN="replace-with-a-unique-secret-token"
go run ./cmd/server
```

前端（热重载，代理到本地后端）：

```bash
cd web
npm ci
npm run dev   # http://localhost:5173，/admin/api 代理到 :8000
```

生产构建（产物写入 `internal/web/dist`，供 `go:embed`）：

```bash
cd web && npm run build
cd .. && go build -o bin/guard-bridge ./cmd/server
```

健康检查：`GET /healthz`

## 管理后台

- URL：`http://127.0.0.1:18000/admin`
- 鉴权：启动前必须显式设置至少 16 个字符的 `ADMIN_TOKEN`
- 登录换取**服务端会话**（随机 id、12 小时过期、登出即撤销），而非静态令牌 cookie
- 三个页面：
  - **仪表盘**：并发/QPS/延迟/成功率指标卡，审核判定分钟级趋势图，命中分类 TopN，fail-open 告警
  - **审计日志**：多维过滤 + 详情抽屉，自动刷新
  - **设置**：运行时配置热更新（Zod 前端校验，后端为最终权威）

Admin API（需鉴权，凭 cookie 或 `X-Admin-Session` / `X-Admin-Token` 头）：

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/admin/api/login` | 令牌换会话（含登录限速） |
| POST | `/admin/api/logout` | 撤销当前会话 |
| GET | `/admin/api/session` | 会话状态 |
| GET | `/admin/api/metrics` | 累计指标快照 |
| GET | `/admin/api/stats?minutes=N` | 分钟级时序 + 聚合（1–1440） |
| GET/PUT | `/admin/api/config` | 读取 / 热更新配置 |
| GET | `/admin/api/events` | 审计事件（支持 path/model/safety/ok/flagged 过滤） |

## 安全模型（fail-open）

`FAIL_MODE=safe`（默认）时，上游不可用会**放行**请求并返回 `safe`。这类请求未经真实审核，因此被单独标记为 `fail_open`：

- 指标中单独计数（**不**计入成功率）
- 审计日志中 safety 记为 `fail_open` 并附上游错误（错误信息经脱敏，剥离疑似凭据）
- 即使 `RECORD_MODE=hits` 也始终落盘
- 仪表盘顶部有专门的告警行

需要"上游挂掉即拒绝"的场景请设 `FAIL_MODE=reject`。

## 配置

| 变量 | 默认 | 说明 |
|---|---|---|
| `LISTEN_ADDR` | `:8000` | 容器内部监听地址；docker 对外发布为 `18000`（见 compose 的 `18000:8000`） |
| `UPSTREAM_BASE_URL` | `https://integrate.api.nvidia.com/v1` | 上游 NVIDIA base |
| `UPSTREAM_TIMEOUT_MS` | `2500` | 上游超时；需小于 sub2api 节点超时（默认 3000ms） |
| `MAX_INFLIGHT` | `512` | 在途请求上限，超出返回 503 |
| `QUEUE_WAIT_MS` | `0` | 满载排队；0=立即 503 |
| `PROMPT_PROFILE` | `safety_guard_v3` | 提示词默认 profile |
| `MODERATION_PROFILE` | `content_safety_35` | 内容审核默认 profile |
| `FAIL_MODE` | `safe` | `safe`（上游不可用时放行）/ `reject`（拒绝） |
| `RECORD_MODE` | `all` | `all` / `hits`（仅命中、错误与 fail-open）/ `off` |
| `RECORD_PREVIEW_RUNES` | `120` | 事件预览保留字符数；0=不留原文 |
| `MODERATION_SCORE_UNSAFE` | `1.0` | 内容审核：unsafe 判定编码成的 `category_scores` 分数 |
| `MODERATION_SCORE_CONTROVERSIAL` | `0.5` | controversial 判定的分数（默认低于 sub2api 阈值） |
| `MODERATION_SCORE_SAFE` | `0.0` | safe 判定的分数下限；需满足 safe ≤ controversial ≤ unsafe |
| `EVENT_STORE_PATH` | `./data/events.jsonl` | 事件落盘路径 |
| `EVENT_RING_SIZE` | `5000` | 内存环大小（≤200000） |
| `EVENT_STORE_MAX_BYTES` | `104857600` | 单个事件日志文件上限（字节），默认 100 MiB |
| `EVENT_STORE_MAX_FILES` | `5` | 事件日志保留文件总数（含当前文件） |
| `ADMIN_TOKEN` | 无 | 必填，至少 16 个字符 |

非法的数值型环境变量会**直接导致启动失败**，而不是静默回退默认值。

## 网关接口

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` `/readyz` | 健康 / 就绪检查（不泄露上游拓扑） |
| GET | `/v1/models` | 模型列表 |
| POST | `/v1/chat/completions` | 提示词审计（Qwen 两行） |
| POST | `/v1/moderations` | 内容审核（OpenAI 结构） |

## 项目结构

```text
cmd/server/          入口（版本注入、优雅停机）
internal/
  concurrency/       在途限流（原子 CAS，可热调）
  config/            环境配置与校验
  handlers/          HTTP 网关 + admin API + 会话/限速
  metrics/           累计指标（含 fail-open）
  profile/           上游 profile 解析与类别归一化
  render/            下游格式渲染（Qwen / OpenAI）
  runtime/           热配置、会话存储、统计集成
  server/            路由、超时、安全响应头 / CSP
  stats/             分钟级分析聚合器
  store/             审计事件环 + JSONL 轮转
  upstream/          NVIDIA 客户端
  web/               go:embed SPA + history fallback
web/                 React + Vite 管理后台
deploy/              多阶段 Dockerfile、compose、.env 示例
.github/workflows/   CI（go vet/test、web build、docker build）
```

## 开发

```bash
go vet ./... && go test -race ./...      # 后端
cd web && npm run build                   # 前端（typecheck + build）
```

贡献指南见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 设计说明

- `DESIGN.md`：协议适配
- `DESIGN_SCALE.md`：并发与运维面

## License

[MIT](LICENSE)
