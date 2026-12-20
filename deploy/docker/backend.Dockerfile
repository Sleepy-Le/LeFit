# syntax=docker/dockerfile:1.7
# LeFit Go API 镜像：构建 api / migrate / adminseed / reindexknowledge 四个可执行文件。
# 基础镜像与工具链版本固定，不使用 latest（见 docs/compatibility-matrix.md）。

FROM golang:1.27.3-alpine@sha256:fa3d596898d9f126af7c01d14ee7597bab3f39cccf392ef36b69fe77cd681f18 AS build

# 构建期模块代理可用 --build-arg GOPROXY=... 覆盖；默认使用本机已验证的 goproxy.cn。
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}

WORKDIR /src

COPY backend-go/go.mod backend-go/go.sum ./
RUN go mod download

COPY backend-go/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/adminseed ./cmd/adminseed \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/reindexknowledge ./cmd/reindexknowledge

FROM alpine:3.21.3@sha256:a8560b36e8b8210634f77d9f7f9efd7ffa463e380b75e2e74aff4511df3ef88c

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 lefit \
    && adduser -S -D -H -u 10001 -G lefit lefit

WORKDIR /app

COPY --from=build /out/api /out/migrate /out/adminseed /out/reindexknowledge /app/
COPY backend-go/migrations /app/migrations
COPY backend-go/configs /app/configs

ENV MIGRATIONS_DIR=/app/migrations \
    CONFIG_PATH=/app/configs/config.yaml \
    TZ=Asia/Shanghai

USER 10001:10001

EXPOSE 8080 8081

ENTRYPOINT ["/app/api"]