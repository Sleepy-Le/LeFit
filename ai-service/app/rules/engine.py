from __future__ import annotations

import copy
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import yaml

LEVEL_ORDER = {"low": 0, "medium": 1, "high": 2, "contraindicated": 3}
VALID_LEVELS = set(LEVEL_ORDER)


class RuleViolation(Exception):
    pass


@dataclass(frozen=True)
class RuleAlternative:
    name: str
    reason: str
    equipment_id: int | None = None


@dataclass(frozen=True)
class ContraindicationRule:
    id: str
    body_parts: tuple[str, ...]
    movements: tuple[str, ...]
    level: str
    reason: str
    alternatives: tuple[RuleAlternative, ...]


@dataclass(frozen=True)
class RuleSet:
    version: str
    rules: tuple[ContraindicationRule, ...]

    def match(self, profile: dict[str, Any] | None) -> list[ContraindicationRule]:
        if not profile:
            return []
        conditions = profile.get("active_conditions") or []
        matched: dict[str, ContraindicationRule] = {}
        for condition in conditions:
            if not isinstance(condition, dict):
                continue
            body = _normalize(
                f"{condition.get('body_part') or ''} {condition.get('description') or ''}"
            )
            restricted = _normalize(
                " ".join(str(item) for item in condition.get("restricted_movements") or [])
            )
            for rule in self.rules:
                if any(_contains(body, part) for part in rule.body_parts) or any(
                    _contains(restricted, movement) for movement in rule.movements
                ):
                    matched[rule.id] = rule
        return list(matched.values())

    def plan_context(self, profile: dict[str, Any] | None) -> dict[str, Any]:
        matched = self.match(profile)
        restricted = sorted(
            {
                str(item).strip()
                for condition in (profile or {}).get("active_conditions") or []
                if isinstance(condition, dict)
                for item in condition.get("restricted_movements") or []
                if str(item).strip()
            }
        )
        if not matched and not restricted:
            return {"rule_version": self.version, "matched_rules": []}
        return {
            "rule_version": self.version,
            "restricted_movements": restricted,
            "matched_rules": [
                {
                    "rule_id": rule.id,
                    "body_parts": list(rule.body_parts),
                    "movements": list(rule.movements),
                    "level": rule.level,
                    "reason": rule.reason,
                    "alternatives": [
                        {"name": item.name, "reason": item.reason}
                        for item in rule.alternatives
                    ],
                }
                for rule in matched
            ],
        }

    def apply_plan(
        self,
        structured: dict[str, Any],
        profile: dict[str, Any] | None,
    ) -> dict[str, Any]:
        plan = copy.deepcopy(structured)
        plan["rule_version"] = self.version
        matched = self.match(profile)

        blocked = {movement for rule in matched for movement in rule.movements}
        for condition in (profile or {}).get("active_conditions") or []:
            if isinstance(condition, dict):
                blocked.update(
                    str(item).strip()
                    for item in condition.get("restricted_movements") or []
                    if str(item).strip()
                )
        if not blocked:
            return plan

        cautions = [str(item).strip() for item in plan.get("cautions") or [] if str(item).strip()]
        kept_days: list[dict[str, Any]] = []
        for day in plan.get("days") or []:
            if not isinstance(day, dict):
                continue
            kept_exercises: list[dict[str, Any]] = []
            for exercise in day.get("exercises") or []:
                if not isinstance(exercise, dict):
                    continue
                name = str(exercise.get("name") or "")
                rule = _matched_rule(name, matched)
                if rule is None and not _is_blocked(name, blocked):
                    kept_exercises.append(exercise)
                    continue
                alternative = _choose_alternative(name, matched, blocked, rule)
                if alternative is not None:
                    original = name
                    exercise["replaced_from"] = original
                    exercise["replacement_reason"] = (
                        f"与{rule.body_parts[0] if rule else '伤病'}限制冲突；"
                        f"已替换为{alternative.name}：{alternative.reason}"
                    )
                    exercise["name"] = alternative.name
                    exercise.pop("exercise_id", None)
                    if alternative.equipment_id is not None:
                        exercise["equipment_id"] = alternative.equipment_id
                    else:
                        exercise.pop("equipment_id", None)
                    kept_exercises.append(exercise)
                    rule_label = rule.id if rule else "伤病限制"
                    cautions.append(
                        f"已将“{original}”替换为“{alternative.name}”（{rule_label}）"
                    )
                else:
                    rule_label = rule.id if rule else "伤病限制"
                    cautions.append(
                        f"已移除与伤病限制冲突的动作“{name}”（{rule_label}）"
                    )
            if kept_exercises:
                day["exercises"] = kept_exercises
                kept_days.append(day)

        if not kept_days:
            raise RuleViolation("all plan days were removed by contraindication rules")
        plan["days"] = kept_days
        plan["cautions"] = _dedupe(cautions)[:20]
        return plan

    def assess_risk(
        self,
        profile: dict[str, Any] | None,
        question: str,
    ) -> dict[str, Any] | None:
        matched = self.match(profile)
        if not matched:
            return None
        level = _highest_level([rule.level for rule in matched])
        reasons = [
            {
                "text": f"{rule.reason}（规则 {rule.id}）",
                "rule_id": rule.id,
            }
            for rule in matched
        ]
        sources = [
            {"kind": "rule", "rule_id": rule.id, "rule_version": self.version}
            for rule in matched
        ]
        alternatives = _dedupe_alternatives(
            [
                {"name": item.name, "reason": item.reason}
                for rule in matched
                for item in rule.alternatives
            ]
        )
        return {
            "level": level,
            "reasons": reasons,
            "sources": sources,
            "alternatives": alternatives,
            "rule_version": self.version,
            "question": question,
        }

    def enforce_risk(
        self,
        structured: dict[str, Any],
        assessment: dict[str, Any] | None,
    ) -> dict[str, Any]:
        result = copy.deepcopy(structured)
        result["rule_version"] = self.version
        if not assessment:
            return result

        final_level = _highest_level(
            [str(result.get("level") or "low"), str(assessment.get("level") or "low")]
        )
        result["level"] = final_level
        reasons = list(assessment.get("reasons") or []) + list(result.get("reasons") or [])
        result["reasons"] = _dedupe_reasons(reasons)[:10]
        sources = list(assessment.get("sources") or []) + list(result.get("sources") or [])
        result["sources"] = _dedupe_sources(sources)[:10]
        alternatives = list(assessment.get("alternatives") or []) + list(
            result.get("alternatives") or []
        )
        result["alternatives"] = _dedupe_alternatives(alternatives)[:10]
        if final_level in {"high", "contraindicated"}:
            result["see_doctor"] = True
        return result


def load_default_rules() -> RuleSet:
    return load_rules(Path(__file__).with_name("contraindications.yaml"))


def load_rules(path: Path) -> RuleSet:
    raw = yaml.safe_load(path.read_text(encoding="utf-8"))
    if not isinstance(raw, dict):
        raise ValueError("contraindication rule file must be a mapping")
    version = str(raw.get("version") or "").strip()
    if not version:
        raise ValueError("contraindication rules require a version")
    items = raw.get("rules")
    if not isinstance(items, list) or not items:
        raise ValueError("contraindication rules require a non-empty rules list")

    rules: list[ContraindicationRule] = []
    seen: set[str] = set()
    for item in items:
        if not isinstance(item, dict):
            raise ValueError("each rule must be a mapping")
        rule_id = str(item.get("id") or "").strip()
        if not rule_id or rule_id in seen:
            raise ValueError(f"invalid or duplicate rule id: {rule_id!r}")
        seen.add(rule_id)
        body_parts = _string_tuple(item.get("body_parts"), "body_parts", rule_id)
        movements = _string_tuple(item.get("movements"), "movements", rule_id)
        level = str(item.get("level") or "").strip()
        if level not in VALID_LEVELS:
            raise ValueError(f"invalid level for rule {rule_id}: {level!r}")
        reason = str(item.get("reason") or "").strip()
        if not reason:
            raise ValueError(f"rule {rule_id} requires a reason")
        alternatives = _alternatives(item.get("alternatives"), rule_id)
        rules.append(
            ContraindicationRule(
                id=rule_id,
                body_parts=body_parts,
                movements=movements,
                level=level,
                reason=reason,
                alternatives=alternatives,
            )
        )
    return RuleSet(version=version, rules=tuple(rules))


def _string_tuple(value: Any, field: str, rule_id: str) -> tuple[str, ...]:
    if not isinstance(value, list) or not value:
        raise ValueError(f"rule {rule_id} requires non-empty {field}")
    items = tuple(str(item).strip() for item in value if str(item).strip())
    if not items:
        raise ValueError(f"rule {rule_id} requires non-empty {field}")
    return items


def _alternatives(value: Any, rule_id: str) -> tuple[RuleAlternative, ...]:
    if value is None:
        return ()
    if not isinstance(value, list):
        raise ValueError(f"rule {rule_id} alternatives must be a list")
    alternatives: list[RuleAlternative] = []
    for item in value:
        if not isinstance(item, dict):
            raise ValueError(f"rule {rule_id} alternative must be a mapping")
        name = str(item.get("name") or "").strip()
        reason = str(item.get("reason") or "").strip()
        if not name or not reason:
            raise ValueError(f"rule {rule_id} alternative requires name and reason")
        equipment_id = item.get("equipment_id")
        alternatives.append(
            RuleAlternative(
                name=name,
                reason=reason,
                equipment_id=int(equipment_id) if equipment_id is not None else None,
            )
        )
    return tuple(alternatives)


def _normalize(value: str) -> str:
    punctuation = "，。；：、,.;:()（）[]【】\n\t"
    text = str(value).casefold()
    for char in punctuation:
        text = text.replace(char, "")
    return "".join(text.split())


def _contains(text: str, keyword: str) -> bool:
    normalized = _normalize(keyword)
    return bool(normalized) and normalized in text


def _is_blocked(name: str, blocked: set[str]) -> bool:
    normalized = _normalize(name)
    return any(_contains(normalized, item) for item in blocked)


def _matched_rule(
    name: str,
    matched: list[ContraindicationRule],
) -> ContraindicationRule | None:
    normalized = _normalize(name)
    for rule in matched:
        if any(_contains(normalized, movement) for movement in rule.movements):
            return rule
    return None


def _choose_alternative(
    name: str,
    matched: list[ContraindicationRule],
    blocked: set[str],
    rule: ContraindicationRule | None,
) -> RuleAlternative | None:
    candidates = list(rule.alternatives) if rule else []
    for candidate in candidates:
        if not _is_blocked(candidate.name, blocked):
            return candidate
    for item in matched:
        for candidate in item.alternatives:
            if not _is_blocked(candidate.name, blocked):
                return candidate
    return None


def _highest_level(levels: list[str]) -> str:
    return max(levels, key=lambda item: LEVEL_ORDER.get(item, 0))


def _dedupe(values: list[str]) -> list[str]:
    result: list[str] = []
    for value in values:
        if value and value not in result:
            result.append(value)
    return result


def _dedupe_reasons(values: list[Any]) -> list[dict[str, Any]]:
    result: list[dict[str, Any]] = []
    seen: set[str] = set()
    for value in values:
        if not isinstance(value, dict):
            continue
        text = str(value.get("text") or "").strip()
        if not text or text in seen:
            continue
        seen.add(text)
        result.append(value)
    return result


def _dedupe_sources(values: list[Any]) -> list[dict[str, Any]]:
    result: list[dict[str, Any]] = []
    seen: set[tuple[str, str]] = set()
    for value in values:
        if not isinstance(value, dict):
            continue
        identifier = value.get("rule_id") or value.get("chunk_id") or ""
        key = (str(value.get("kind") or ""), str(identifier))
        if key in seen:
            continue
        seen.add(key)
        result.append(value)
    return result


def _dedupe_alternatives(values: list[Any]) -> list[dict[str, Any]]:
    result: list[dict[str, Any]] = []
    seen: set[str] = set()
    for value in values:
        if not isinstance(value, dict):
            continue
        name = str(value.get("name") or "").strip()
        if not name or name in seen:
            continue
        seen.add(name)
        result.append(value)
    return result