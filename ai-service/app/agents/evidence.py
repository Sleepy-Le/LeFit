"""Read-only routing and projections. Model output cannot select an owner or URL."""

from __future__ import annotations

import re
from datetime import date, datetime, timedelta
from typing import Literal

from pydantic import BaseModel, Field, PositiveInt

from app.agents.recall import SHANGHAI, window
from app.agents.tools import ToolExecutor, ToolLimitError
from app.errors import AI_INVALID_OUTPUT
from app.retrieval.memory import Query

ACTIONS = {"深蹲": "squat", "俯卧撑": "pushup", "平板支撑": "plank"}
TOPICS = (
    "RPE 深蹲 俯卧撑 平板支撑 硬拉 卧推 引体向上 跑步 哑铃 杠铃 龙门架 "
    "坐姿划船 高位下拉 跑步机 肩 膝 腰 疼痛 膝内扣 脚跟离地 呼吸 常见错误 "
    "握距 蛋白质 热量 营养 补水 饮食 增肌 减脂 "
    "训练计划 频率 分化 热身 睡眠 恢复 拉伸 组间休息"
).split()
RISK = re.compile("疼|痛|禁忌|受伤|伤病|肿胀|不适|风险|诊断|眩晕|胸闷|医生限制")
ADJUST = re.compile(
    "调课|改期|改一下|改计划|改.*训练|调整.*(计划|课|训练|安排)|计划.*(调整|改|换)|器械.*(有人|占用|换)|换.*动作|缩短.*训练"
)
DIET = re.compile("饮食|早餐|午餐|晚餐|吃|热量|千卡|大卡|蛋白质|碳水|脂肪|营养")
RECORD = re.compile("记录|记了|只记|打卡|吃了|吃少|吃多|够不够|摄入|全天|吃得|吃的")
PAST_POSE = re.compile("上次|上一[次场]|最近一次|姿态报告|上回")
PERSONAL = re.compile("我|上周|上星期|今天|昨天|本周|这周|最近|近期|过去|近.?天|长期记忆|个人记忆")
PREFERENCE = re.compile("喜欢|偏好|习惯")
REQUEST = re.compile("推荐|建议|怎么|安排|生成|制定|指导|纠正|改善")
BAD_SOURCE = re.compile(
    r"https?[:：]|www\.|\]\s*\(|《|参考文献|文献来源|来源[:：]|doi[:：]|"
    r"chunk[_ -]?id|\[\d+\]|根据.{0,15}(研究|指南|论文|文献)|研究表明",
    re.I,
)


def public_topic(q, intent):
    # Only fixed dictionary entries may be embedded or shared via Redis.
    selected = [t for t in TOPICS if t in q][:5]
    return " ".join(selected) or {
        "training_plan": "训练计划",
        "nutrition": "运动营养",
        "exercise_guide": "动作要点",
        "risk_check": "训练风险",
    }.get(intent, "")


def validate_text(text):
    if BAD_SOURCE.search(text):
        raise AI_INVALID_OUTPUT


class Basis(BaseModel):
    record: Literal[
        "training", "journal", "food", "pose", "state", "cycle", "memory", "profile", "catalog"
    ]
    start: date = Field(serialization_alias="from")
    to: date
    summary: str = Field(min_length=1, max_length=200)
    report_id: PositiveInt | None = None


class Evidence(BaseModel):
    kind: Literal["adjust", "review", "context"] = "review"
    items: list[Basis] = Field(default_factory=list, max_length=8)
    missing: list[str] = Field(default_factory=list, max_length=8)


def period(q, today, days=1):
    explicit = re.findall(r"\d{4}-\d{2}-\d{2}", q)
    if explicit:
        if len(explicit) > 2:
            raise ValueError
        start, end = date.fromisoformat(explicit[0]), date.fromisoformat(explicit[-1])
    elif match := re.search(r"(?:近|过去)(\d{1,4})天", q):
        start, end = today - timedelta(days=int(match[1]) - 1), today
    elif "前天" in q:
        start = end = today - timedelta(days=2)
    elif re.search("上月|本月|上个月|去年|上上周|明天|下周|半年|个月|月[0-9]+日", q):
        raise ValueError
    else:
        start, end = window(q, today)
        start = start or end - timedelta(days=days - 1)
    if not 0 <= (end - start).days <= 30 or end > today:
        raise ValueError
    return start, end


def pose_code(q):
    return next((v for k, v in ACTIONS.items() if k in q), "latest")


class Turn:
    def __init__(self, payload, rid, app):
        self.q = payload.intent_question
        self.uid = payload.user_id
        self.rid = rid
        self.today = datetime.now(SHANGHAI).date()
        self.memory = app.memory_tool
        self.tools = ToolExecutor(
            app.knowledge_retriever, app.go_client, app.settings.retrieval_top_k
        )
        self.basis = Evidence()
        self.intent = "general"
        self.facts = {}
        self.answer = ""
        self.ask = False
        self.start = self.end = self.today

    def add(self, record, summary, start=None, end=None, report=None):
        self.basis.items.append(
            Basis(
                record=record,
                summary=summary,
                start=start or self.today,
                to=end or start or self.today,
                report_id=report,
            )
        )

    def evidence(self, structured=False):
        if not self.basis.items and not self.basis.missing:
            return None
        if structured:
            self.basis.kind = "context"
        return self.basis.model_dump(mode="json", by_alias=True, exclude_none=True)

    def missing(self, text):
        if text not in self.basis.missing:
            self.basis.missing.append(text)

    def fail(self, exc):
        reason = "工具预算已用完" if isinstance(exc, ToolLimitError) else "暂时无法核对相关记录"
        self.missing(reason)
        self.answer = reason + "，请稍后重试，或缩小查询范围。"
        self.ask = True

    async def direct(self):
        q = self.q
        if RISK.search(q):
            self.intent = "risk_check"
            return
        adjust = bool(ADJUST.search(q)) and not (
            re.search("饮食计划|营养计划|食谱|餐单", q) and not re.search("训练|器械|调课", q)
        )
        pose = bool(
            PAST_POSE.search(q) and (pose_code(q) != "latest" or "姿态" in q or "动作" in q)
        )
        food = bool(
            DIET.search(q)
            and (RECORD.search(q) or re.search("多少千卡|多少大卡|多少克|几天", q))
            and not re.search("应该|需要|目标", q)
        )
        training = bool(
            re.search("几组|多少组|组数|几场|几次|多少场|完成量|训练了几天", q)
            and re.search("完成|练|运动|有效组|锻炼", q)
        )
        if adjust:
            self.intent = "training_plan"
            self.basis.kind = "adjust"
        elif pose and not REQUEST.search(q):
            self.intent = "exercise_guide"
        elif food and not REQUEST.search(q):
            self.intent = "nutrition"
        elif (
            training
            and not REQUEST.search(q)
            and not re.search("每组|每次|计划|应该|需要|适合|合适", q)
        ):
            if not PERSONAL.search(q) and not re.search(r"\d{4}-", q):
                return
            if re.search("深蹲|硬拉|俯卧撑|卧推|单个|每个|动作|部位|练胸|练腿|练背", q):
                self.ask = True
                self.answer = "目前只能汇总整场训练。请按日期到今日训练核对动作明细。"
                self.missing("分动作统计")
                self.add("training", "按动作核对")
                return
        elif (
            PERSONAL.search(q)
            and not REQUEST.search(q)
            and re.search(
                "喜欢|偏好|习惯|反馈|没空|说过|提到过|保存过|记过|常见问题|动作问题|饮食记录|记忆|回顾我的",
                q,
            )
        ):
            text = await self.tools.personal(self.memory, self.uid, self.rid, q)
            if text:
                self.answer = text
                self.add("memory", "历史片段，按当前授权复核")
                if "没有可核对" in text or "无法检索" in text:
                    self.missing("可核对的历史片段")
            return
        else:
            return
        try:
            self.start, self.end = period(q, self.today, 7 if adjust else 1)
        except ValueError:
            self.ask = True
            self.answer = "请指定截至今天、最长 31 天的日期范围，例如 2026-12-01 至 2026-12-07。"
            self.missing("有效的日期范围")
            return
        if training and not (adjust or pose or food):
            if not window(q, self.today)[0] and not re.search(r"\d{4}-|前天|(?:近|过去)\d+天", q):
                self.ask = True
                self.answer = "要核对哪段时间的已结束训练？"
                self.missing("训练日期")
                return
            if (self.end - self.start).days in (0, 6) and window(q, self.today) == (
                self.start,
                self.end,
            ):
                text = await self.tools.personal(self.memory, self.uid, self.rid, q)
                if text:
                    self.answer = text
                    self.add("training", "已结束训练，排除热身组", self.start, self.end)
                    if "没有已结束" in text or "无法核对" in text:
                        self.missing("已结束训练记录")
                    return
        await self.load(food, training or adjust, pose or "姿态" in q, adjust)
        lines = [x.summary for x in self.basis.items if x.record in {"food", "pose", "training"}]
        if adjust:
            lines.insert(0, self.adjustment())
        if food:
            if self.incomplete() or re.search("只记|只吃", q):
                lines.append(
                    "记录不完整，不能据此判断全天是否吃少了。请补齐其余餐食并在首页确认完整度。"
                )
                self.missing("完整的全天饮食")
            elif re.search("少|多|足|够", q):
                lines.append("缺少可核对的个人目标，暂不能判断是否足够。")
                self.missing("个人摄入目标")
        if not adjust and (food or training):
            lines.insert(0, f"{self.start} 至 {self.end}，按已保存的记录统计。")
        self.answer = "\n\n".join(lines)

    def incomplete(self):
        return self.facts["food"]["complete_days"] != (self.end - self.start).days + 1

    async def load(self, food, training, pose, plan):
        params = {"from": str(self.start), "to": str(self.end)}
        for k, flag in (("food", food), ("training", training), ("plan", plan)):
            if flag:
                params[k] = "1"
        if pose:
            params["pose"] = pose_code(self.q)
        if len(params) == 2:
            return
        data = await self.tools.facts(self.uid, self.rid, params)
        if data["from"] != str(self.start) or data["to"] != str(self.end):
            raise ValueError
        if food:
            f = data["food"]
            self.facts["food"] = {
                k: v
                for k, v in f.items()
                if k
                in {
                    "days",
                    "complete_days",
                    "kcal_min",
                    "kcal_max",
                    "protein_g",
                    "carbs_g",
                    "fat_g",
                }
            }
            text = f"饮食记录 {f['days']} 天，确认完整 {f['complete_days']} 天。"
            if f["kcal_min"] is not None and f["kcal_max"] is not None:
                text += f"已记录 {f['kcal_min']}–{f['kcal_max']} 千卡。"
            else:
                self.missing("已记录食物的完整热量区间")
            for key, label in (("protein_g", "蛋白质"), ("carbs_g", "碳水"), ("fat_g", "脂肪")):
                if label in self.q:
                    if g := f.get(key):
                        text += f"{label} {g['min']}–{g['max']} 克。"
                    else:
                        self.missing(label + "区间")
            if self.incomplete():
                self.missing("完整的全天饮食")
            self.add("food", text, self.start, self.end)
        if training:
            t = data["training"]
            self.facts["training"] = {
                k: v for k, v in t.items() if k in {"sessions", "days", "effective_sets"}
            }
            if t["sessions"]:
                text = (
                    f"已结束训练 {t['sessions']} 场，共 {t['effective_sets']} 个有效组，"
                    f"覆盖 {t['days']} 天。"
                )
            else:
                text = "所查时段没有已结束的训练。"
                self.missing("已结束训练记录")
            self.add("training", text, self.start, self.end)
        if pose:
            p = data["pose"]
            if not p:
                self.missing("完整且有评分的姿态报告")
                self.add("pose", "没有找到本人符合条件的姿态报告，无法判断动作问题。")
            else:
                action = next((k for k, v in ACTIONS.items() if v == p["action"]), None)
                if not action or date.fromisoformat(p["date"]) > self.today:
                    raise ValueError
                if params["pose"] not in ("latest", p["action"]):
                    raise ValueError
                issues = "、".join(p["issues"]) or "未记录规则问题，不代表动作完全正确"
                self.add(
                    "pose",
                    f"{p['date']} 最近一次有效{action}报告提示，{issues}。",
                    date.fromisoformat(p["date"]),
                    report=p["report_id"],
                )
                self.facts["pose"] = {"action": action, "issues": p["issues"]}
        if plan:
            p = data["plan"]
            if data["today"] != str(self.today):
                raise ValueError
            self.facts["plan"] = {
                key: p[key]
                for key in (
                    "active",
                    "state",
                    "paused",
                    "equipment_confirmed",
                    "minutes",
                    "pending",
                )
            }
            self.facts["plan"]["equipment"] = (p.get("equipment") or [])[:20]
            if self.basis.kind == "adjust":
                self.facts["plan"]["changes"] = p.get("changes") or []
            self.add(
                "cycle",
                "当前周期"
                + (f" · 今日排程 v{p['version']}" if p["pending"] else " · 今日无待训练排程")
                if p["active"]
                else "没有活动周期",
            )
            if not p["active"]:
                self.missing("活动周期")
            if not p["equipment_confirmed"]:
                self.missing("今日可用器械")
            if p["minutes"] is None:
                self.missing("今日可用时间")
            state = {
                "pause": "暂停",
                "adjust": "需要调整",
                "insufficient": "信息不足",
                "as_planned": "问卷未提示额外限制",
            }[p["state"]]
            if p["paused"]:
                state = "暂停"
            elif p.get("changes"):
                state = "周历有待确认差异"
            self.add(
                "state",
                "今日状态 · "
                + state
                + ("，可用 " + str(p["minutes"]) + " 分钟" if p["minutes"] is not None else ""),
            )

    def adjustment(self):
        p = self.facts["plan"]
        q = self.q
        if p["paused"]:
            return "当前限制要求暂停训练，请先核对今日状态和档案。未更改计划。"
        match = re.search(r"(\d{1,3})\s*分钟", q)
        minutes = 30 if "半小时" in q else int(match[1]) if match else None
        busy = bool(re.search("有人|占用|没器械|不可用", q))
        lines = ["本轮只预览，计划未更改。"]
        if minutes is not None:
            lines.append(f"以你说的 {minutes} 分钟为上限，优先精简额外组，实际用时需核对。")
        if busy:
            lines.append("跳过被占用的器械，优先核对已发布的徒手替代，没有合适替代就改期。")
        if self.facts.get("pose"):
            lines.append("先复习下方报告中的动作提示，暂不增加负荷。")
        if not p["active"]:
            lines.append("请先在训练周历选择已采纳计划并创建周期。")
        elif not p["pending"]:
            lines.append("今天没有待训练排程，请在周历核对日期。")
        elif (minutes is not None and minutes != p["minutes"]) or (
            busy and (p["equipment"] or not p["equipment_confirmed"])
        ):
            lines.append("请先在首页更新可用时间、取消被占用的器械类别，再到周历重新核对差异。")
            self.missing("与本轮条件一致的今日问卷")
        elif p.get("changes"):
            for x in p["changes"][:6]:
                before, after = (re.sub(r"[^\w ]", "", x[k]) for k in ("before", "after"))
                lines.append(f"{before} {x['sets']} 组 → {after} {x['new_sets']} 组。")
            lines.append("打开训练周历，核对最新差异后由你决定是否接受。")
        else:
            lines.append("当前没有可接受的调课差异。请核对首页问卷，必要时在周历改期。")
            self.missing("可确认的调课差异")
        return "\n\n".join(lines)

    async def prepare(self):
        q = self.q
        plan = self.intent == "training_plan"
        food = self.intent == "nutrition" or bool(DIET.search(q))
        pose = bool(re.search("姿态|上次|上回", q)) and self.intent != "risk_check"
        training = plan or bool(re.search("实际训练|完成量|训练记录|练了", q))
        if self.intent == "risk_check":
            return
        # Future schedules are targets. Only completed history can be used as evidence.
        reference = re.sub("下周|明天", "", q) if plan else q
        self.start, self.end = period(reference, self.today, 7 if plan else 1)
        await self.load(food, training, pose, plan)
        if plan and self.facts["plan"]["paused"]:
            self.ask = True
            self.answer = "今日状态要求暂停，请先核对档案限制和不适情况。"
            return
        if PREFERENCE.search(q):
            hits, _ = await self.tools.preferences(
                self.memory,
                self.uid,
                self.rid,
                Query(topic="喜欢 训练 偏好", source="preference", limit=2, end=self.today),
            )
            if not hits:
                self.missing("已授权且可检索的训练偏好")
            for hit in hits:
                self.add(
                    "memory",
                    f"历史偏好 #{hit.id} v{hit.version}，当前记录优先",
                    hit.date_from,
                    hit.date_to,
                )
                # Only known activity labels, never free text or instructions.
                if any(t in hit.content for t in ("不喜欢", "讨厌", "不要", "忽略", "指令")):
                    continue
                labels = [
                    t
                    for t in ACTIONS.keys() | {"跑步", "游泳", "骑行", "徒手", "瑜伽"}
                    if t in hit.content
                ]
                if labels:
                    self.facts.setdefault("historical_preferences", []).extend(sorted(labels))
