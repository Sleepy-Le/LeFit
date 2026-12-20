"""Read-only personal lookups, outside the public retriever and graph checkpoint."""

import logging
import re
from datetime import UTC, date, datetime, timedelta, timezone

from app.retrieval.memory import MemoryTool, Query

logger = logging.getLogger(__name__)
LABELS = {"day": "日统计", "week": "七日统计", "preference": "本人偏好", "feedback": "本人反馈"}
SHANGHAI = timezone(timedelta(hours=8))
MARK = "【个人记忆】"


def window(question: str, today: date):
    monday = today - timedelta(days=today.weekday())
    if "上周" in question or "上星期" in question:
        return monday - timedelta(days=7), monday - timedelta(days=1)
    if "本周" in question or "这周" in question:
        return monday, today
    if "昨天" in question:
        yesterday = today - timedelta(days=1)
        return yesterday, yesterday
    if "今天" in question:
        return today, today
    if re.search(r"近[七7]天|过去[七7]天", question):
        return today - timedelta(days=6), today
    if "最近" in question or "近期" in question:
        return today - timedelta(days=29), today
    return None, today


async def personal_answer(tool: MemoryTool, uid: int, rid: str, question: str) -> str | None:
    today = datetime.now(UTC).astimezone(SHANGHAI).date()
    start, end = window(question, today)
    if re.search(r"禁忌|受伤|伤病|疼|诊断|风险|能不能|能否|治疗|不适|受限", question):
        return None
    if re.search(r"生成|制定|推荐|建议|应该|适合|怎么练|怎么做|安排|需要|要练|该练", question):
        return None
    exact = re.search(
        r"几组|多少组|组数|几次|几场|多少次|多少场|几天|多少天|多少千卡|多少大卡", question
    )
    if (
        exact
        and re.search(
            r"实际完成|完成了|训练|练了|运动|锻炼|有效组|饮食|热量|千卡|大卡|吃", question
        )
        and re.search(r"上周|上星期|这周|本周|昨天|今天|近|过去|我", question)
        and not re.search(r"计划|以下|每组|每次", question)
    ):
        if (
            not start
            or (end - start).days not in (0, 6)
            or re.search(r"深蹲|硬拉|俯卧撑|卧推|单个|每个|动作|部位|练胸|练腿|练背", question)
        ):
            return "请到首页按日期核对明细。可直接问“上周训练几组”或“今天训练几场”。"
        try:
            data = await tool.go.get_daily_state(uid, rid, end.isoformat())
            facts = data["day" if start == end else "recent"]
            if facts["from"] != str(start) or facts["to"] != str(end):
                raise ValueError("unexpected window")
            label = f"{start} 至 {end}，按实际记录统计，"
            if re.search(r"饮食|热量|大卡|千卡|吃", question):
                return (
                    label + f"饮食有记录 {int(facts['food_days'])} 天，"
                    f"确认完整 {int(facts['complete_days'])} 天。请在首页核对热量区间。"
                )
            if not facts["sessions"]:
                return label + "没有已结束的训练记录。"
            return (
                label + f"完成训练 {int(facts['sessions'])} 场，"
                f"共 {int(facts['effective_sets'])} 个有效组，"
                f"覆盖 {int(facts['training_days'])} 天。"
            )
        except Exception as exc:
            logger.warning("tool=daily_state failure=%s", type(exc).__name__)
            return "暂时无法核对训练和饮食记录，请稍后重试。"
    if exact or re.search(r"多少|几公斤|几千克|几分钟|几小时|总量|频率|平均值", question):
        return None
    if not re.search(
        r"我.{0,10}(偏好|喜欢|习惯|反馈|没空|说过|提到过|保存过|记过|常见问题|动作问题|饮食记录)"
        r"|个人记忆|长期记忆|最近.{0,8}(总说|没空|反馈|偏好|动作问题|饮食记录)|回顾我的",
        question,
    ):
        return None
    # Only a short topic goes to the uncached embedding endpoint.
    topic = re.sub(
        r"最近|上周|本周|我|个人记忆|长期记忆|总说|为什么|哪些|原因|有|的|[？?，。]", "", question
    )
    topic = topic.strip()[:80] or "训练"
    try:
        hits, degraded = await tool.search(
            uid,
            rid,
            Query(
                topic=topic,
                start=start,
                end=end,
                source="preference" if re.search("偏好|喜欢", question) else None,
            ),
        )
    except Exception as exc:
        logger.warning("tool=memory failure=%s", type(exc).__name__)
        return MARK + "暂时无法检索，请稍后重试。训练记录仍可正常使用。"
    note = "向量不可用，仅按关键词查找。" if degraded else ""
    if not hits:
        return MARK + note + "没有可核对的相关片段。可在“长期记忆”查看开关和索引状态。"
    lines = [MARK + note + "以下是历史记录，不能据此确定原因、当前禁忌或精确统计。"]
    for hit in hits:
        # Escape Markdown links/images, including user-authored formatting.
        body = re.sub(r"([^\w\s\u3000-\u303f\uff00-\uffef])", r"\\\1", hit.content)
        lines.append(
            f"- {hit.date_from} 至 {hit.date_to} · {LABELS[hit.source]} "
            f"#{hit.id} v{hit.version}　{body}"
        )
    return "\n".join(lines)
