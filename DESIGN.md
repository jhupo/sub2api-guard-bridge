# 最终设计（已实现骨架）

## 决策

1. **提示词审计上游形态**：Nemotron Safety Guard v3（JSON/行文本）
2. **内容审核上游形态**：Nemotron 3.5 Content Safety（行文本/JSON）
3. **模型名不写死**：只写死 Profile 解析器
4. **语言**：Go + Docker
5. **失败默认**：`safe`（上游/英伟达返回错误时默认放行，并标记为 `fail_open`；需拒绝改 `FAIL_MODE=reject`）
6. **端口**：容器内监听 `:8000`，docker 对外发布 `18000`（`18000:8000`）

## 映射

```text
PROMPT_PROFILE=safety_guard_v3
  -> BuildMessages(v3 system+taxonomy)
  -> Parse JSON/lines
  -> render Qwen 2 lines

MODERATION_PROFILE=content_safety_35
  -> BuildMessages(3.5 schema)
  -> Parse lines/JSON
  -> render OpenAI moderations scores
```

## 扩展点

- 新增 Profile：实现 `profile.Profile` 接口并注册
- 双上游独立 base/key/model
- `auto` profile 多解析器兜底