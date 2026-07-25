# 大并发 + 管理前端设计

## 现状问题

1. `http.Client` 默认 Transport，连接池偏小，大并发易抖
2. 无 inflight 限流，上游被打爆时雪崩
3. 无结构化请求记录，无法在前端回看
4. 配置只能改 env 重启

## 目标架构

```text
                    ┌──────── Admin UI (/admin) ────────┐
                    │  配置 / 实时指标 / 审计记录查询      │
                    └───────────────┬───────────────────┘
                                    │
sub2api ──► /v1/* ──► Semaphore(MaxInflight) ──► Upstream Pool ──► NVIDIA
                         │                         │
                         ▼                         ▼
                    Metrics                   Async EventWriter
                         │                         │
                         └──────── SQLite ◄────────┘
```

## 并发模型（高收益）

| 层级 | 策略 |
|---|---|
| 进程 | Go 原生多路复用，无需 worker 进程池硬拆 |
| 入站 | `http.Server` 超时 + 可选 `MaxHeaderBytes` |
| 在途 | **全局信号量 MaxInflight**（默认 256~1024） |
| 上游连接 | 自定义 `Transport`：`MaxConnsPerHost=512`, `MaxIdleConnsPerHost=256`, HTTP/2 |
| 获取信号量 | 带 context：等不到直接 503，快速失败 |
| 日志落库 | **异步 channel**，业务路径不落盘阻塞 |
| 记录策略 | 采样可配：全量 / 仅命中 / 采样率 |

拒绝“无限 goroutine 盲打上游”。  
核心是 **限流 + 连接复用 + 快速失败 + 异步记账**。

## 配置（env + 热更新）

```env
UPSTREAM_BASE_URL=https://integrate.api.nvidia.com/v1
UPSTREAM_TIMEOUT_MS=20000
MAX_INFLIGHT=512
QUEUE_WAIT_MS=0          # 0=不等待，立即 503；>0 可短暂排队
EVENT_BUFFER=10000
EVENT_STORE_PATH=./data/events.db
ADMIN_TOKEN=...
ADMIN_LISTEN 与主服务同端口 /admin
RECORD_MODE=all|hits|sample
RECORD_SAMPLE_RATE=1.0
```

热更新：Admin API 改 runtime config（原子替换），不重启进程。

## 前端（管理台）

单页嵌入二进制（`embed.FS`），不另起 Node 构建链。

页面：
1. **Dashboard**：inflight、QPS、错误率、p95 延迟
2. **Config**：上游 URL、超时、MaxInflight、FailMode、记录策略
3. **Events**：按 path/model/safety/flagged/time 筛选，看脱敏摘要

安全：
- `/admin/*` 需 `ADMIN_TOKEN`
- 事件默认不存完整 prompt（只存 hash + 前 N rune 可选）
- Key 永不落库

## 与 sub2api 关系

- 业务协议不变：透传 key/model，转换格式
- 管理能力是适配层自己的运维面，不侵入 sub2api