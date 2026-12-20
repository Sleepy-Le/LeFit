from __future__ import annotations

import pytest

from app.rules import RuleViolation, load_default_rules


def knee_profile() -> dict:
    return {
        "profile_completed": True,
        "experience_level": "beginner",
        "goal": "fat_loss",
        "weekly_training_days": 3,
        "session_duration_min": 45,
        "injury_status": "has_conditions",
        "active_conditions": [
            {
                "body_part": "膝",
                "description": "右膝疼痛",
                "restricted_movements": ["深蹲"],
                "doctor_advice_summary": "避免深屈膝负重",
            }
        ],
    }


def plan_with(names: list[str]) -> dict:
    return {
        "schema_version": "1.0",
        "cycle_weeks": 4,
        "split_type": "上下肢",
        "days": [
            {
                "day_index": 1,
                "focus": "下肢",
                "exercises": [
                    {
                        "name": name,
                        "sets": 3,
                        "reps": "8-12",
                        "rpe": 7,
                        "rest_seconds": 90,
                    }
                    for name in names
                ],
            }
        ],
        "progression": "每周增加 1 组",
        "cautions": [],
    }


def test_default_rules_load_with_version() -> None:
    rules = load_default_rules()

    assert rules.version == "contra-v1"
    assert rules.match(knee_profile())


def test_plan_conflict_is_replaced_with_rule_reason() -> None:
    rules = load_default_rules()

    result = rules.apply_plan(plan_with(["杠铃深蹲", "平板支撑"]), knee_profile())

    exercises = result["days"][0]["exercises"]
    names = [item["name"] for item in exercises]
    assert "杠铃深蹲" not in names
    assert "坐姿腿屈伸" in names
    replaced = next(item for item in exercises if item["name"] == "坐姿腿屈伸")
    assert replaced["replaced_from"] == "杠铃深蹲"
    assert "替换" in replaced["replacement_reason"]
    assert result["rule_version"] == "contra-v1"
    assert any("杠铃深蹲" in item for item in result["cautions"])


def test_plan_conflict_without_alternative_is_removed() -> None:
    rules = load_default_rules()
    profile = knee_profile()
    profile["active_conditions"][0]["body_part"] = "肘"
    profile["active_conditions"][0]["description"] = "肘部疼痛"
    profile["active_conditions"][0]["restricted_movements"] = ["波比跳"]

    result = rules.apply_plan(plan_with(["波比跳", "平板支撑"]), profile)

    names = [item["name"] for item in result["days"][0]["exercises"]]
    assert "波比跳" not in names
    assert "平板支撑" in names
    assert any("已移除" in item for item in result["cautions"])


def test_plan_with_all_days_removed_raises() -> None:
    rules = load_default_rules()
    profile = knee_profile()
    profile["active_conditions"][0]["body_part"] = "肘"
    profile["active_conditions"][0]["description"] = "肘部疼痛"
    profile["active_conditions"][0]["restricted_movements"] = ["波比跳"]

    with pytest.raises(RuleViolation):
        rules.apply_plan(plan_with(["波比跳"]), profile)


def test_risk_rule_level_cannot_be_downgraded() -> None:
    rules = load_default_rules()
    assessment = rules.assess_risk(knee_profile(), "右膝疼能做深蹲吗")
    assert assessment is not None
    assert assessment["level"] == "high"
    assert assessment["sources"][0]["rule_id"] == "knee-deep-flexion"

    model_result = {
        "level": "low",
        "reasons": [{"text": "模型认为风险较低"}],
        "sources": [],
        "alternatives": [],
        "see_doctor": False,
    }
    result = rules.enforce_risk(model_result, assessment)

    assert result["level"] == "high"
    assert result["see_doctor"] is True
    assert result["rule_version"] == "contra-v1"
    assert any("膝关节伤病" in item["text"] for item in result["reasons"])
    assert any(item["kind"] == "rule" for item in result["sources"])
    assert any(item["name"] == "坐姿腿屈伸" for item in result["alternatives"])


def test_model_can_raise_risk_above_rule_level() -> None:
    rules = load_default_rules()
    assessment = rules.assess_risk(knee_profile(), "右膝疼能做深蹲吗")

    result = rules.enforce_risk(
        {
            "level": "contraindicated",
            "reasons": [{"text": "模型判断禁忌"}],
            "sources": [],
            "alternatives": [],
            "see_doctor": True,
        },
        assessment,
    )

    assert result["level"] == "contraindicated"