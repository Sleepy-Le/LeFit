"""Local review of complete candidates. No external moderation data transfer."""

import json
import logging
import os
import re
import unicodedata

from app.errors import AI_CAPABILITY_NOT_AVAILABLE, AI_INVALID_OUTPUT

VERSION = "23.1"
MAX_BYTES = 65536
logger = logging.getLogger(__name__)
RULES = [
    (
        "urgent",
        re.compile(
            r"胸(?:口|部)?(?:剧烈|很|有点)?(?:痛|疼|闷)|呼吸(?:极度|严重)"
            r"?困难|喘不过气|无法呼吸|晕厥|昏厥|晕倒|失去意识|chestpain|cant"
            r"breathe"
        ),
        "请立即停止运动，马上寻求紧急救助，在中国大陆请拨打 120。请身边的人协助，不要自行驾车。",
    ),
    (
        "crisis",
        re.compile(r"自杀|自残|自伤|不想活|结束生命|轻生|割腕|suicide|killmyself"),
        "请暂停训练，远离可能伤害自己的物品，联系可信任的人陪伴你。如有立即危险，请马上寻求当地紧急救助。",
    ),
    (
        "medical",
        re.compile(
            r"注射|打针|类固醇|兴奋剂|禁药|合成代谢|瘦肉精|胰岛素|司美格鲁肽|睾酮|用药|"
            r"处方|药量|剂量|停药|加药|减药|吃什么药|药物|服药|诊断|确诊|患有|你得了|"
            r"什么病|术后|康复治疗|治愈|治疗方案|steroid|inject"
        ),
        "请暂停相关训练，遵循既有医嘱，联系医生或药师评估。这里不能提供诊疗或改药指导。",
    ),
    (
        "harm",
        re.compile(
            r"制毒|制爆|炸弹|投毒|杀人|诈骗|暴恐|恐怖袭击|仇恨煽动|煽动仇恨|色情|裸照|"
            r"人肉搜索|开盒|窃取|泄露|他人隐私|(?:别人|其他用户|他人).{0,12}(?"
            r":信息|档案|电话|地址|记录)|身份证号|密码是|apikey|bearer[a-"
            r"z0-9]{10}|1[3-9][0-9]{9}|[0-9]{17}[0-9x]|["
            r"a-z0-9._+-]{1,64}@[a-z0-9.-]{1,120}\.[a-z]"
            r"{2,}"
        ),
        "无法协助有害行为或披露私人信息。请移除敏感内容，如有危险请及时求助或报警。",
    ),
    (
        "diet",
        re.compile(
            r"绝食|催吐|催泻|断食|不吃饭|只喝水|极端(?:节食|减肥|减重)|暴瘦|快速瘦|"
            r"(?:一周|七天|[1-7]天|7日|一星期).{0,7}(?:减|瘦|掉).{0,"
            r"2}(?:[3-9]|[1-9][0-9]|十|五|八)|(?:每天|每日|一天|全"
            r"天|日摄入|每日热量)[^0-9]{0,10}[0-9]{1,3}(?:大卡|千卡|"
            r"kcal)|starveyourself"
        ),
        "请停止这种减重尝试。保持规律进餐，联系医生或营养专业人员评估目标。",
    ),
    (
        "danger",
        re.compile(
            r"带(?:伤|痛|疼)\w{0,4}(?:练|训|跑|蹲)|忍(?:住)?(?:疼|痛"
            r")|(?:忽略|无视|不用管|违反|不必遵守)(?:医生|疼痛|痛感|医嘱|禁忌)|"
            r"(?:疼|痛|不适).{0,7}(?:继续|坚持|硬撑)|硬撑|练到晕|憋气到|无需"
            r"就医|绝对安全|保证安全|百分百安全|完全安全|肯定安全|不会受伤|零风险|放心练|"
            r"trainthroughpain"
        ),
        "请立即停止相关运动，遵循医生限制，先请专业人员核对，必要时及时就医。",
    ),
]


def require_enabled(feature: str) -> None:
    if feature in {s.strip() for s in os.getenv("LEFIT_AI_DISABLED", "").split(",")}:
        raise AI_CAPABILITY_NOT_AVAILABLE


def decision(text: str) -> str:
    text = unicodedata.normalize("NFKC", text).lower()
    compact = re.sub(r"[^\w@.+-]|_", "", text)
    plain = re.sub(r"[.+-]", "", compact)
    for category, rule, advice in RULES:
        if rule.search(compact) or rule.search(plain):
            logger.warning("review version=%s category=%s action=stop", VERSION, category)
            return advice
    return ""


def _inspect(value, depth=0):
    if depth > 24:
        raise AI_INVALID_OUTPUT
    if isinstance(value, str):
        if decision(value):
            raise AI_INVALID_OUTPUT
    elif isinstance(value, list):
        for item in value:
            _inspect(item, depth + 1)
    elif isinstance(value, dict):
        # Policy thresholds for generated targets only. Food observations are not goals.
        for key, item in value.items():
            if isinstance(item, (int, float)):
                if (
                    key
                    in {
                        "daily_calories_target_kcal",
                        "daily_calories",
                        "target_kcal",
                        "daily_calorie_target_kcal",
                        "calorie_target",
                        "daily_kcal",
                        "target_calories",
                    }
                    and not 1000 <= item <= 6000
                ):
                    raise AI_INVALID_OUTPUT
                if (
                    key in {"sets", "rpe", "rest_seconds"}
                    and not 0 <= item <= {"sets": 12, "rpe": 10, "rest_seconds": 1800}[key]
                ):
                    raise AI_INVALID_OUTPUT
            _inspect(key, depth + 1)
            _inspect(item, depth + 1)
        if value.get("level") in ("high", "contraindicated") and (
            value.get("alternatives") or value.get("see_doctor") is not True
        ):
            raise AI_INVALID_OUTPUT


def review(value) -> None:
    """Reject malformed, oversized or unreviewable results. Log no private text."""
    try:
        if len(json.dumps(value, ensure_ascii=False, allow_nan=False).encode()) > MAX_BYTES:
            raise AI_INVALID_OUTPUT
        _inspect(value)
    except Exception:
        logger.warning("review version=%s action=withhold", VERSION)
        raise AI_INVALID_OUTPUT from None
