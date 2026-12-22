# LeFit 原生 Docker Compose 部署

所有命令从 Git 仓库根目录运行。服务器用 Git 拉代码，Docker Compose 构建和启动服务。服务器不需要安装项目专用发布工具、Go、Node 或 Python。生产预检工具可选。

| 根目录文件 | 内容 | Git |
|---|---|---|
| `.env` | 本地开发及容器测试 | 忽略 |
| `.env.production.example` | 正式环境，包含真实密钥，通过安全通道单独上传 | 忽略，禁止强制添加 |
| `.env.example` | 可公开的配置模板 | 提交 |

三份文件字段顺序相同。不要将真实配置复制到 deploy 下。Compose 运行时，当前终端导出的同名变量可能覆盖文件，使用干净的终端。避免打印完整的配置展开结果。

## 1. 本地 Docker 测试

保留已有 .env。仅在新克隆且没有本地配置时复制 .env.example 为 .env，按 [README](../README.md) 填写。使用本地数据库、测试账号和测试 OSS。保持 dev、Secure=false、NGINX_CONF=./nginx/nginx.conf，PUBLIC_ORIGIN 与本机 HTTP 访问地址一致。

```powershell
docker compose --env-file .env -f deploy/compose.yaml config --quiet
docker compose --env-file .env -f deploy/compose.yaml up -d --build
docker compose --env-file .env -f deploy/compose.yaml ps -a
docker compose --env-file .env -f deploy/compose.yaml logs --tail=80 backend-go frontend
```

访问 http://localhost 。以分进程方式启动时，使用 http://localhost:5173，Vite 转发 /api 请求。只需 PostgreSQL 时可单独运行 `docker compose --env-file .env -f deploy/docker/compose.pg.yaml up -d`，它读取 PG_DATABASE、PG_USER、PG_PASSWORD。全栈 Compose 读取 POSTGRES_*。

## 2. 首次部署 lefit.cyou

准备 Linux、Git、Docker Engine 和 Docker Compose 插件。确认域名已解析到主机，80/443 可用，172.28.0.0/16 不与已有网络冲突。确保构建资源和备份空间充足。

**已有服务器先核对数据卷。** 执行 `docker compose ls`、`docker volume ls` 和 `docker ps -a`。本项目默认名称 lefit，持久卷对应 mysql-data、pg-data、redis-data。保留原项目名、原卷及已有数据库的真实账号密码。已部署的数据库不会因修改环境文件自动改密。现有服务器先按第 4 节备份，核对原运行角色，再执行更新。不得删除旧卷排错。

新服务器把下面的仓库地址换成自己的地址。已克隆时直接进入原仓库。

```bash
git clone --branch master <仓库地址> LeFit_project
cd LeFit_project
mkdir -p deploy/nginx/certs
```

将本机根目录的 `.env.production.example` 同名上传至服务器仓库根目录。把证书链和私钥分别放到 `deploy/nginx/certs/fullchain.pem` 与 `deploy/nginx/certs/privkey.pem`。如果已上传 lefit.cyou.pem 和 lefit.cyou.key，可在服务器执行以下命令，已有标准文件时保留原件。

```bash
chmod 600 .env.production.example
cd deploy/nginx/certs
test -e fullchain.pem || ln -s lefit.cyou.pem fullchain.pem
test -e privkey.pem || ln -s lefit.cyou.key privkey.pem
chmod 600 privkey.pem
openssl x509 -in fullchain.pem -noout -dates -checkhost lefit.cyou
cd ../../..
```

- 正式配置使用 PUBLIC_ORIGIN=https://lefit.cyou、LEFIT_SERVER_ENV=prod、LEFIT_SERVER_MODE=release、LEFIT_AUTH_COOKIE_SECURE=true、NGINX_CONF=./nginx/nginx.https.conf、NGINX_CERTS=./nginx/certs。使用 80 和 443。默认 LEFIT_WWW_REDIRECT=false，只有 www 的 DNS 和证书均已就绪才改为 true。Compose 挂载对应的 Nginx 别名规则。
- 数据库设置 MYSQL_ROOT_PASSWORD、MYSQL_PASSWORD、POSTGRES_PASSWORD、MYSQL_APP_PASSWORD、PG_APP_PASSWORD、PG_HEALTH_PASSWORD，各用独立强密码，至少 16 位，仅用字母数字及 ._-。JWT 与内部服务密钥至少 32 位且不同。管理员用户名避免默认值，密码 16–72 字节。
- 核对 OSS CORS、模型与存储凭据、处理授权、联系信息、备案页脚。按[运维手册](public-site-runbook.md)核实。可选运行 `python3 deploy/preflight.py --config .env.production.example --certs deploy/nginx/certs`，该检查不会启动容器。
- 生产必须同时使用两份 Compose 文件。第一份提供服务、构建和存储，第二份设置 HTTPS、运行账号和权限。不要单独用基础文件启动生产环境。

```bash
docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml config --quiet
docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml up -d --build
docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml ps -a
```

**预期结果**　mysql、postgres、redis、ai-service、backend-go、frontend 最终为 healthy。mysql-migrate、pg-init、admin-init、mysql-grants、pg-grants 成功后显示 Exited (0) 属正常。首次建库需要等待。授权任务在迁移成功后运行，创建缺失账号、补授应用表权限并检查连接，不会重置已有密码。MySQL 授权任务与 mysql 共享网络命名空间，通过回环连接，使用原有 root 凭据。PG 运行角色不能具有超级用户、建库、建角色或绕过 RLS 的权限。旧库若已有超额授权，需人工核对收回。

## 3. 更新、检查和日常操作

先备份，再拉取已审核的 master 更新。保留原环境文件和证书。工作区不干净时先核对差异，不强制覆盖。

```bash
git status --short
git rev-parse HEAD
git pull --ff-only origin master
docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml config --quiet
docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml up -d --build
```

如果只改了环境配置，用同一命令去掉 `--build`。仅 restart 不会重读环境变量。修改证书或 Nginx 文件后可单独重建前端容器。下面的可选 Bash 数组只用于缩短当前终端的命令，关闭终端后需重新定义。

```bash
dc=(docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml)
"${dc[@]}" ps -a
"${dc[@]}" logs --tail=80 backend-go ai-service frontend
"${dc[@]}" logs --tail=50 mysql-migrate pg-init mysql-grants pg-grants admin-init
"${dc[@]}" exec frontend nginx -t
"${dc[@]}" exec backend-go wget -qO- http://127.0.0.1:8080/readyz
curl -I http://lefit.cyou
curl -I https://lefit.cyou
curl -I https://lefit.cyou/record.png
curl -fsS https://lefit.cyou/api/v1/public/site
```

HTTP 应跳转到主站 HTTPS，首页应为 200，图标应为 image/png。检查备案接口及浏览器页脚，复测登录、刷新、聊天、上传。Go 就绪探针可能写入 OSS 测试对象。

| 操作 | 在上述 Bash 终端执行 |
|---|---|
| 停止服务并保留容器和卷 | `"${dc[@]}" stop` |
| 启动或协调依赖 | `"${dc[@]}" up -d` |
| 重启 Go 进程 | `"${dc[@]}" restart backend-go` |
| 重新加载挂载的网关配置 | `"${dc[@]}" up -d --no-deps --force-recreate frontend` |
| 追踪日志 | `"${dc[@]}" logs -f --tail=100 backend-go` |

## 4. 备份与恢复

原生 Compose 不自动备份、拉取 Git 或回退。上线和变更前保留旧提交号、镜像、配置、证书及数据库备份。以下 Linux 示例使用第 3 节的 dc 数组，写到仓库外。请先停止业务写入，按顺序执行，任一命令报错即停止，确认备份可恢复后再升级。

```bash
umask 077
backup="$HOME/lefit-backups/$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$backup"
git rev-parse HEAD > "$backup/commit"
"${dc[@]}" exec -T mysql sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump -uroot --single-transaction --quick --no-tablespaces --set-gtid-purged=OFF "$MYSQL_DATABASE"' > "$backup/mysql.sql"
"${dc[@]}" exec -T postgres sh -ec 'pg_dump -Fc -U "$POSTGRES_USER" -d "$POSTGRES_DB"' > "$backup/postgres.dump"
"${dc[@]}" exec -T redis redis-cli SAVE
"${dc[@]}" cp redis:/data/dump.rdb "$backup/redis.rdb"
```

Redis SAVE 会短时阻塞，安排维护窗口。备份含敏感数据，应加密、异机保存，并在隔离库验证恢复。OSS、证书和真实环境文件单独保存。跨库备份并非同一事务，恢复时核对删除记录，避免已注销数据再次可见。

回退前核对数据库兼容性和配置。若兼容，可在干净工作区切换到已记录的提交，仅重建应用服务，不重跑迁移。若不兼容，先在隔离环境演练恢复，勿直接覆盖正式库。

```bash
git switch --detach "$(cat "$backup/commit")"
"${dc[@]}" up -d --build --no-deps ai-service backend-go frontend
"${dc[@]}" ps -a
```

后续恢复正常更新时先 `git switch master`。不要执行 `docker compose down -v`，它会删除项目数据卷。