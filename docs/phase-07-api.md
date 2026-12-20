# 阶段 07 API 说明

规范性来源：`00`、`01 §01.3.3`、`07`、`07A`。本文件记录实际实现的公开接口、Go→Python 内部契约与新增错误码；错误码登记见 `docs/error-codes.md`。

阶段 14 兼容原独立调用，增加可选训练关联、报告时间线、可比趋势及训练组导入，详见[阶段 14 接口](phase-14-acceptance.md#api)。`set_index` 从 0 开始，每组的 `rep_index` 从 1 开始，`seq` 在会话内从 1 递增。侧面俯卧撑的两种事件均拒绝 `flare_elbow`。

## 1. 用户端

### 1.1 当前规则配置

`GET /api/v1/pose/rule-configs/current?action_type=squat`

返回已发布版本：

```json
{
  "id": 1,
  "action_type": "squat",
  "version": "squat-v1",
  "status": "published",
  "published_at": "2026-12-04T15:57:25+08:00",
  "created_by": null,
  "created_at": "2026-12-04T15:57:25+08:00",
  "config": {
    "schema_version": 1,
    "action_type": "squat",
    "display_name": "深蹲",
    "view": { "recommended": "front", "hint": "建议正面偏 30–45°" },
    "setup": { "visibility_min": 0.6, "hold_seconds": 3, "frame_margin": 0.05 },
    "counting": { "up_angle": 160, "down_angle": 110, "consecutive_frames": 3 },
    "depth_threshold_angle": 100,
    "abandon_after_ms": 8000,
    "rules": {
      "knee_valgus": { "severity": "high", "frames": 4, "threshold_ratio": 0.35, "message": "..." }
    }
  }
}
```

没有已发布版本返回 `409 POSE_RULE_CONFIG_NOT_FOUND`。

### 1.2 创建会话

`POST /api/v1/pose/sessions`

```json
{ "action_type": "squat", "view_angle": "front" }
```

平板支撑：

```json
{ "action_type": "plank", "view_angle": "side", "planned_duration_ms": 60000 }
```

- `action_type`：`squat` / `pushup` / `plank`。
- `view_angle`：`front` / `side` / `top`。
- `planned_duration_ms` 仅平板支撑使用，10000–600000，缺省 60000；其他动作忽略。
- 服务端按当前 published 配置写入 `rule_version`；返回 `session`，含完整 `rule_config`。

### 1.3 增量上报

`POST /api/v1/pose/sessions/:id/events`

```json
{
  "seq": 1,
  "set_index": 0,
  "reps": [
    {
      "rep_index": 1,
      "min_angle": 95.2,
      "duration_ms": 1200,
      "hit_high": false,
      "issue_codes": ["shallow_depth"]
    }
  ],
  "issues": [
    {
      "code": "knee_valgus",
      "severity": "high",
      "started_at_ms": 18320,
      "duration_frames": 4,
      "rep_index": 1
    }
  ],
  "valid_duration_ms": 5000,
  "abandoned": 0
}
```

- 按 `(session_id, seq)` 幂等：同 seq 同请求摘要返回 `duplicate=true`，摘要不同返回 `409 POSE_EVENT_SEQ_CONFLICT`。
- 按 `(session_id, set_index, rep_index)` 幂等落 `pose_rep_events`。
- 会话结束/超时返回 `409 POSE_SESSION_NOT_ACTIVE`。
- 平板支撑不接受 `reps`。
- `issue.code` 必须存在于会话 `rule_version` 配置中，`severity` 必须与该规则一致。

### 1.4 结束与报告

- `POST /api/v1/pose/sessions/:id/finish`：结束并生成报告；重复调用返回同一报告。
- `GET /api/v1/pose/sessions/:id`
- `GET /api/v1/pose/sessions?action_type=&page=&size=`
- `GET /api/v1/pose/reports?action_type=&page=&size=`
- `GET /api/v1/pose/reports/:id`

报告包含动作、视角、`rule_version`、时长、组/次数或有效时长、`abandoned_count`、问题统计、质量分及三项明细、`data_status`、AI 点评与模型名。`degraded` 或分母为零时 `quality_score=null`。

## 2. 管理端

- `GET /api/v1/admin/pose/rule-configs?action_type=&status=`
- `GET /api/v1/admin/pose/rule-configs/:id`
- `POST /api/v1/admin/pose/rule-configs`：`{"version":"squat-v2","config":{...}}`
- `PUT /api/v1/admin/pose/rule-configs/:id`：仅草稿
- `POST /api/v1/admin/pose/rule-configs/:id/publish`：发布并归档旧 published

版本号必须为 `{action}-v{n}`。服务端校验 07A.5.1 五项范围与 07A.4–07A.5 固定常量；已发布/已归档版本不可修改。管理端不提供用户姿态明细浏览。

## 3. Go → Python 内部契约

1. `POST /internal/v1/knowledge/search`（已有）：Go 以 `"{动作中文名} 动作要点 常见错误"` 查询，`top_k=5`。
2. `POST /internal/v1/pose/comment`（新增）：

```json
{
  "request_id": "uuid",
  "user_id": 1,
  "action_type": "squat",
  "view_angle": "front",
  "rule_version": "squat-v1",
  "stats": { "action_type": "squat", "quality_score": 86.5, "data_status": "complete" },
  "profile": { "experience_level": "beginner", "goal": "fat_loss" },
  "action_points": [
    { "title": "深蹲", "section_path": "动作要点", "text": "膝盖与脚尖方向一致。" }
  ]
}
```

返回：

```json
{
  "comment": {
    "summary": "本次深蹲整体稳定。",
    "main_issues": ["第 2 组出现膝内扣"],
    "suggestions": ["降低重量并放慢下蹲速度"],
    "next_session_advice": "下次先做 2 组徒手深蹲热身。"
  },
  "model": "deepseek-chat"
}
```

- Python 不直接查询 MySQL；只使用 Go 传入的统计、档案摘要与动作要点。
- `main_issues` / `suggestions` 由 schema 限制最多 2 条；超限返回 `AI_INVALID_OUTPUT`。
- AI 点评失败或知识检索失败不阻断结束：报告保存统计与质量分，`ai_comment=null`，前端明确显示“点评暂不可用”。
- `degraded` 报告不调用 AI 点评。

## 4. 新增错误码

见 `docs/error-codes.md`：2038–2044。AI 失败复用 3002–3004。

## 5. 数据模型补充

07A.10 未显式列出 `pose_event_batches`，但 `(session_id, seq)` 幂等与缺口检测需要持久化序号。实际表：

- `pose_event_batches`：`session_id`、`seq`、`set_index`、`payload_sha256`、`valid_duration_ms`、`rep_count`、`issue_count`、`abandoned_count`，唯一键 `(session_id, seq)`。
- 07A.10 的 `pose_rep_events`、`pose_issue_events` 字段保持不变；重复批次在事务内直接命中批次表，不会重复插入事件。