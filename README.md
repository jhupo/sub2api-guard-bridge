# sub2api-guard-bridge

sub2api 安全审计适配层：把 **NVIDIA Safety Guard / Content Safety** 的返回，转换成 sub2api 需要的格式。

- 提示词审计：`/v1/chat/completions` → Qwen3Guard 两行格式
- 内容审核：`/v1/moderations` → OpenAI Moderations 结构
- 上游 Key / Model **透传**（来自 sub2api），本服务只改 Base URL
- 内置并发治理、管理后台、审计记录

仓库：https://github.com/jhupo/sub2api-guard-bridge

## 架构

```text
sub2api  --(key/model/text)-->  guard-bridge  --(NVIDIA chat)-->  integrate.api.nvidia.com
   ^                               |
   |                               +-- 并发限流 / metrics / events /admin
   +-------- Qwen2lines / moderations JSON --------+
```

## sub2api 节点填写

### 提示词审计

| 字段 | 值 |
|---|---|
| Base URL | `http://127.0.0.1:8000` |
| API Key | 英伟达 `nvapi-...` |
| Model | `nvidia/llama-3.1-nemotron-safety-guard-8b-v3` |

### 内容审核

| 字段 | 值 |
|---|---|
| Base URL | `http://127.0.0.1:8000` |
| API Key | 英伟达 `nvapi-...` |
| Model | `nvidia/nemotron-3.5-content-safety` |

> 适配层不写死 key/model；只按模型名选择解析 profile。

## 快速启动

### Docker

```bash
cp deploy/.env.example deploy/.env
# 必须先设置至少 16 个字符的 ADMIN_TOKEN
docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d --build
```

### 本地

```bash
# Windows PowerShell
$env:UPSTREAM_BASE_URL="https://integrate.api.nvidia.com/v1"
$env:UPSTREAM_TIMEOUT_MS="2500"
$env:MAX_INFLIGHT="512"
$env:ADMIN_TOKEN="replace-with-a-unique-secret"
go run ./cmd/server
```

健康检查：`GET /healthz`

## 管理后台

- URL：`http://127.0.0.1:8000/admin`
- 鉴权：启动前必须显式设置至少 16 个字符的 `ADMIN_TOKEN`
- 功能：Dashboard / 热更新配置 / 审计事件

Admin API：

- `GET /admin/api/metrics`
- `GET|PUT /admin/api/config`
- `GET /admin/api/events`

## 配置

| 变量 | 默认 | 说明 |
|---|---|---|
| `LISTEN_ADDR` | `:8000` | 监听地址 |
| `UPSTREAM_BASE_URL` | `https://integrate.api.nvidia.com/v1` | 上游 NVIDIA base |
| `UPSTREAM_TIMEOUT_MS` | `2500` | 上游超时；需小于 sub2api 节点超时（默认 3000ms） |
| `MAX_INFLIGHT` | `512` | 在途请求上限 |
| `QUEUE_WAIT_MS` | `0` | 满载排队；0=立即 503 |
| `PROMPT_PROFILE` | `safety_guard_v3` | 提示词默认 profile |
| `MODERATION_PROFILE` | `content_safety_35` | 内容审核默认 profile |
| `FAIL_MODE` | `reject` | `reject` / `safe` |
| `RECORD_MODE` | `all` | `all` / `hits` / `off` |
| `RECORD_PREVIEW_RUNES` | `120` | 事件预览长度 |
| `EVENT_STORE_PATH` | `./data/events.jsonl` | 事件落盘 |
| `EVENT_RING_SIZE` | `5000` | 内存环大小 |
| `EVENT_STORE_MAX_BYTES` | `104857600` | 单个事件日志文件上限（字节），默认 100 MiB |
| `EVENT_STORE_MAX_FILES` | `5` | 事件日志保留文件总数（包含当前文件） |
| `ADMIN_TOKEN` | 无 | 必填，至少 16 个字符 |

## 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/healthz` | 健康检查 |
| GET | `/readyz` | 就绪检查 |
| GET | `/v1/models` | 模型列表 |
| POST | `/v1/chat/completions` | 提示词审计（Qwen 两行） |
| POST | `/v1/moderations` | 内容审核（OpenAI 结构） |

## 项目结构

```text
cmd/server/          入口
internal/
  concurrency/       在途限流
  config/            环境配置
  handlers/          HTTP 业务与 admin
  metrics/           指标
  profile/           上游 profile 解析
  render/            下游格式渲染
  runtime/           热配置/运行时
  server/            路由与超时
  store/             事件存储
  upstream/          NVIDIA 客户端
  web/               管理页 embed
deploy/              Docker 部署
```

## 开发

```bash
go test ./...
go build -o bin/guard-bridge ./cmd/server
```

## 设计说明

- `DESIGN.md`：协议适配
- `DESIGN_SCALE.md`：并发与前端运维面
