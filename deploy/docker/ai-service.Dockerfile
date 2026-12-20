# syntax=docker/dockerfile:1.7
# LeFit Python AI 服务镜像。ONNX 分割权重随镜像提供，构建与运行时均不联网下载权重。

FROM ghcr.io/astral-sh/uv:0.12.17@sha256:10787c682e4184e4f290de1171fd4703dc63de99221f10fe1c99002ce7fa9acc AS uv

FROM python:3.13.2-slim@sha256:6b3223eb4d93718828223966ad316909c39813dee3ee9395204940500792b740 AS build

COPY --from=uv /uv /uvx /bin/

ENV UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    UV_PROJECT_ENVIRONMENT=/app/.venv

WORKDIR /app

COPY ai-service/pyproject.toml ai-service/uv.lock ./
RUN uv sync --frozen --no-dev --no-install-project

FROM python:3.13.2-slim@sha256:6b3223eb4d93718828223966ad316909c39813dee3ee9395204940500792b740

RUN apt-get update \
    && apt-get install -y --no-install-recommends libgomp1 \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 lefit \
    && useradd --uid 10001 --gid 10001 --create-home --shell /usr/sbin/nologin lefit

WORKDIR /app

COPY --from=build --chown=10001:10001 /app/.venv /app/.venv
COPY --chown=10001:10001 ai-service/app /app/app
COPY --chown=10001:10001 ai-service/scripts /app/scripts
COPY --chown=10001:10001 ai-service/migrations /app/migrations
COPY --chown=10001:10001 ai-service/models /app/models

ENV PATH="/app/.venv/bin:$PATH" \
    PYTHONUNBUFFERED=1 \
    HOME=/home/lefit \
    LEFIT_AI_STICKER_MODEL_PATH=/app/models/u2netp.onnx \
    LEFIT_AI_KB_TABLE_VERSION=v1 \
    TZ=Asia/Shanghai

USER 10001:10001

EXPOSE 8090

ENTRYPOINT ["/app/.venv/bin/uvicorn", "app.main:create_app", "--factory", "--no-access-log", "--host", "0.0.0.0", "--port", "8090", "--timeout-graceful-shutdown", "20"]