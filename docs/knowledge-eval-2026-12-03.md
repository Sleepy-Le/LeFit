# 知识检索评测报告（阶段 04 返工 C 段）

- 日期：2026-12-03
- 数据集：`knowledge-eval-v1`（SHA256 前 12 位：`cd9bb9ed311a`）
- 数据规模：6 篇文档、24 个分块、34 条 query
- 构造方式：本地 6 篇健身资料按标题/段落切分；人工编写 query，标注期望 `doc_id` 与必须包含的原文片段，运行时映射到具体分块；覆盖动作、伤病、营养、计划。
- 检索表：`kb_chunks_eval_v1`

## 参数

| 参数 | 值 |
|---|---|
| Embedding 模型 | `qwen3.7-text-embedding`，1024 维 |
| 分块 | 目标 800 字，重叠 80 字 |
| 分词 | jieba exact |
| 召回 | 稠密 top 20 + 全文 top 20 |
| 融合 | RRF k=60，取 top 5 |
| 无结果阈值 | 稠密 top1 < 0.35 且全文 top1 ≤ 0 |

## 指标

- **Recall@5：1.0000**
- **MRR：0.9853**
- 无结果 query 准确率：1.0000

### 分类

| 类别 | 用例数 | Recall@5 | MRR |
|---|---:|---:|---:|
| action_guide | 19 | 1.0000 | 0.9737 |
| injury | 5 | 1.0000 | 1.0000 |
| nutrition | 6 | 1.0000 | 1.0000 |
| planning | 4 | 1.0000 | 1.0000 |

## 逐条结果

| # | query | 类别 | 命中 | 首个期望排名 | Recall | Top1 chunk |
|---:|---|---|---:|---:|---:|---|
| 1 | 深蹲时膝盖内扣怎么纠正 | action_guide | 1/1 | 1 | 1.00 | `eval-squat:1:1` |
| 2 | 深蹲脚尖应该朝哪个方向 | action_guide | 1/1 | 1 | 1.00 | `eval-squat:1:0` |
| 3 | 深蹲背部怎么保持 | action_guide | 1/1 | 1 | 1.00 | `eval-squat:1:0` |
| 4 | 深蹲脚跟离地怎么办 | action_guide | 1/1 | 1 | 1.00 | `eval-squat:1:1` |
| 5 | 深蹲初学者每周练几次 | action_guide | 1/1 | 1 | 1.00 | `eval-squat:1:3` |
| 6 | 深蹲每组做多少次 | action_guide | 1/1 | 1 | 1.00 | `eval-squat:1:3` |
| 7 | 深蹲组间休息多久 | action_guide | 1/1 | 2 | 1.00 | `eval-planning:1:1` |
| 8 | 深蹲主要练哪些肌肉 | action_guide | 1/1 | 1 | 1.00 | `eval-squat:1:2` |
| 9 | 卧推肩胛骨怎么放 | action_guide | 1/1 | 1 | 1.00 | `eval-bench:1:0` |
| 10 | 卧推时肩膀前倾怎么办 | action_guide | 1/1 | 1 | 1.00 | `eval-bench:1:1` |
| 11 | 卧推握距多宽 | action_guide | 1/1 | 1 | 1.00 | `eval-bench:1:0` |
| 12 | 卧推手腕保持什么姿势 | action_guide | 1/1 | 1 | 1.00 | `eval-bench:1:0` |
| 13 | 卧推需要保护者吗 | action_guide | 1/1 | 1 | 1.00 | `eval-bench:1:2` |
| 14 | 卧推为什么不要弹震胸口 | action_guide | 1/1 | 1 | 1.00 | `eval-bench:1:1` |
| 15 | 跑步后小腿酸痛怎么缓解 | action_guide | 1/1 | 1 | 1.00 | `eval-running:1:1` |
| 16 | 跑步姿势脚怎么落地 | action_guide | 1/1 | 1 | 1.00 | `eval-running:1:0` |
| 17 | 跑步后拉伸有用吗 | action_guide | 1/1 | 1 | 1.00 | `eval-running:1:1` |
| 18 | 睡眠不足对恢复有什么影响 | action_guide | 1/1 | 1 | 1.00 | `eval-running:1:2` |
| 19 | 同一部位训练后多久可以再练 | action_guide | 1/1 | 1 | 1.00 | `eval-running:1:3` |
| 20 | 跑步膝盖外侧疼怎么办 | injury | 1/1 | 1 | 1.00 | `eval-knee:1:0` |
| 21 | 膝盖疼还能深蹲吗 | injury | 1/1 | 1 | 1.00 | `eval-knee:1:1` |
| 22 | 怀疑半月板损伤还能负重吗 | injury | 1/1 | 1 | 1.00 | `eval-knee:1:2` |
| 23 | 膝盖急性肿胀怎么处理 | injury | 1/1 | 1 | 1.00 | `eval-knee:1:3` |
| 24 | 膝盖肿胀可以马上热敷吗 | injury | 1/1 | 1 | 1.00 | `eval-knee:1:3` |
| 25 | 每天需要多少蛋白质 | nutrition | 1/1 | 1 | 1.00 | `eval-nutrition:1:0` |
| 26 | 减脂期蛋白质要吃多少 | nutrition | 1/1 | 1 | 1.00 | `eval-nutrition:1:0` |
| 27 | 训练前多久吃东西 | nutrition | 1/1 | 1 | 1.00 | `eval-nutrition:1:1` |
| 28 | 训练后多久补充蛋白质 | nutrition | 1/1 | 1 | 1.00 | `eval-nutrition:1:1` |
| 29 | 训练时怎么补水 | nutrition | 1/1 | 1 | 1.00 | `eval-nutrition:1:2` |
| 30 | 素食者怎么补充蛋白质 | nutrition | 1/1 | 1 | 1.00 | `eval-nutrition:1:3` |
| 31 | 每周训练几次比较合适 | planning | 1/1 | 1 | 1.00 | `eval-planning:1:0` |
| 32 | 增肌训练组间休息多久 | planning | 1/1 | 1 | 1.00 | `eval-planning:1:1` |
| 33 | 什么时候可以增加重量 | planning | 1/1 | 1 | 1.00 | `eval-planning:1:2` |
| 34 | 训练计划怎么安排分化 | planning | 1/1 | 1 | 1.00 | `eval-planning:1:3` |

## 无结果 query

| query | 结果 | 返回条数 |
|---|---|---:|
| 今天天气怎么样？ | 通过 | 0 |
| 股票行情 | 通过 | 0 |
| 推荐一部电影 | 通过 | 0 |
| Python 编程 | 通过 | 0 |

## 复现命令

```powershell
cd ai-service
uv run python tests/evals/knowledge_eval.py --table-version eval_v1 --report ../docs/knowledge-eval-2026-12-03.md
```

本报告只记录真实执行结果；参数或数据集变化后必须复跑，不能沿用旧指标。
