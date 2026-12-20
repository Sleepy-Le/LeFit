from __future__ import annotations

import asyncio
import re

from fastapi import APIRouter, Depends, Request
from openai import APITimeoutError
from pydantic import BaseModel, ConfigDict, Field, ValidationError, model_validator

from app.api.envelope import envelope
from app.api.security import verify_internal_key
from app.errors import AI_INVALID_OUTPUT, AI_UPSTREAM_ERROR, AI_UPSTREAM_TIMEOUT
from app.privacy import authorize
from app.prompts import load_prompt
from app.safety import require_enabled, review

router = APIRouter(prefix="/internal/v1", dependencies=[Depends(verify_internal_key)])


class Facts(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True, str_strip_whitespace=True)
    food_records: int = Field(ge=0)
    photos: int = Field(ge=0, le=100)
    note: str = Field(max_length=200)

    @model_validator(mode="after")
    def require_content(self) -> Facts:
        if not (self.food_records or self.photos or self.note):
            raise ValueError("没有可润色的记录")
        return self


class Caption(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True, str_strip_whitespace=True)
    draft: str = Field(min_length=1, max_length=120)


@router.post("/journal/polish", dependencies=[Depends(authorize)])
async def polish(payload: Facts, request: Request) -> dict:
    require_enabled("journal")
    review(payload.note)
    state = request.app.state
    try:
        # A reservation in Go corresponds to at most one upstream call.
        client = state.llm.model.root_async_client.with_options(max_retries=0)
        async with asyncio.timeout(10):
            result = await client.chat.completions.create(
                model=state.settings.text_model,
                messages=[
                    {"role": "system", "content": load_prompt("journal")},
                    {"role": "user", "content": payload.model_dump_json()},
                ],
                response_format={"type": "json_object"},
                max_tokens=256,
            )
        caption = Caption.model_validate_json(result.choices[0].message.content or "")
    except (TimeoutError, APITimeoutError):
        raise AI_UPSTREAM_TIMEOUT from None
    except (ValidationError, IndexError):
        raise AI_INVALID_OUTPUT from None
    except Exception:
        # Never log completion contents, exception payloads or private notes.
        raise AI_UPSTREAM_ERROR from None
    review(caption.draft)
    if re.search(r"诊断|确诊|处方|用药|治疗|患有|治愈|https?://", caption.draft):
        raise AI_INVALID_OUTPUT
    if any(
        n not in re.findall(r"\d+", payload.model_dump_json())
        for n in re.findall(r"\d+", caption.draft)
    ):
        raise AI_INVALID_OUTPUT
    return envelope(request, data=caption.model_dump())
