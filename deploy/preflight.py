"""Read-only release review. Default input is the template, never a live .env."""
from pathlib import Path
import argparse
import re
import ssl

ROOT = Path(__file__).resolve().parent
PASSWORDS = """MYSQL_ROOT_PASSWORD MYSQL_PASSWORD POSTGRES_PASSWORD MYSQL_APP_PASSWORD
PG_APP_PASSWORD PG_HEALTH_PASSWORD ADMIN_PASSWORD LEFIT_AUTH_JWT_SECRET LEFIT_AI_INTERNAL_SECRET""".split()
PUBLIC = "LEFIT_SITE_OPERATOR LEFIT_SITE_FEEDBACK LEFIT_SITE_EMAIL LEFIT_SITE_ICP".split()


def gaps(env, nginx, certs):
    required = set(PASSWORDS + PUBLIC + """ADMIN_USERNAME LEFIT_OSS_BUCKET LEFIT_OSS_REGION
LEFIT_OSS_STS_ROLE_ARN LEFIT_OSS_ACCESS_KEY_ID LEFIT_OSS_ACCESS_KEY_SECRET
DEEPSEEK_API_KEY LEFIT_AI_EMBEDDING_API_KEY""".split())
    missing = {k for k in required if not env.get(k) or "replace-" in env[k]}
    for k, expected in {
        "LEFIT_SERVER_MODE": "release", "LEFIT_SERVER_ENV": "prod",
        "LEFIT_AUTH_COOKIE_SECURE": "true", "NGINX_CONF": "./nginx/nginx.https.conf",
        "LEFIT_HTTP_PORT": "80", "LEFIT_HTTPS_PORT": "443",
    }.items():
        if env.get(k) != expected:
            missing.add(k)
    if env.get("LEFIT_AUTH_COOKIE_SAME_SITE") not in ("strict", "lax"):
        missing.add("LEFIT_AUTH_COOKIE_SAME_SITE")
    for k in PASSWORDS:
        value = env.get(k, "")
        minimum = 32 if k.endswith("SECRET") else 16
        if len(value.encode()) < minimum or any(value == env.get(other) for other in PASSWORDS if k != other):
            missing.add(k)
        if k == "ADMIN_PASSWORD" and len(value.encode()) > 72:
            missing.add(k)
        if k.startswith(("PG_", "POSTGRES_", "MYSQL_")) and not re.fullmatch(r"[\w.-]+", value, re.ASCII):
            missing.add(k)
    if env.get("ADMIN_USERNAME","").lower() in ("admin","root","administrator"):
        missing.add("ADMIN_USERNAME")
    for k in ("MYSQL_USER","POSTGRES_USER"):
        if env.get(k) in ("lefit_ai","lefit_health","lefit_app","root"):
            missing.add(k)
    origin = env.get("PUBLIC_ORIGIN", "")
    if not re.fullmatch(r"https://[a-z0-9.-]+\.[a-z]{2,}", origin):
        missing.add("PUBLIC_ORIGIN")
    if re.findall(r"^\s*server_name\s+([^;]+);", nginx, re.M) != [origin.removeprefix("https://")]*2:
        missing.add("NGINX_SERVER_NAME")
    if not re.fullmatch(r"[\u4e00-\u9fff]{1,3}ICP备[0-9]{6,12}号(-[0-9]+)?", env.get("LEFIT_SITE_ICP","")):
        missing.add("LEFIT_SITE_ICP")
    if not re.fullmatch(r"[\w.+-]+@[\w.-]+\.[A-Za-z]+",env.get("LEFIT_SITE_EMAIL",""),re.ASCII):
        missing.add("LEFIT_SITE_EMAIL")
    number, url, icon = (env.get("LEFIT_SITE_SECURITY_"+s,"") for s in ("NUMBER","URL","ICON"))
    if number or url or icon:
        m = re.fullmatch(r"[\u4e00-\u9fff]{1,3}公网安备 *([0-9]{14}) *号", number)
        if not m or icon!="/record.png" or url!="https://beian.mps.gov.cn/#/query/webSearch?code="+m[1]:
            missing.add("LEFIT_SITE_SECURITY_NUMBER/URL/ICON")
    for k in ("LEFIT_OSS_ENDPOINT","LEFIT_OSS_PUBLIC_ENDPOINT","LEFIT_AI_MODEL_BASE_URL",
              "LEFIT_AI_EMBEDDING_BASE_URL","LEFIT_AI_VISION_BASE_URL","LEFIT_OSS_STS_ENDPOINT"):
        if k=="LEFIT_OSS_STS_ENDPOINT" and not env.get(k):
            continue
        if not re.fullmatch(r"https://[a-zA-Z0-9.-]+(?:/[\w./-]*)?",env.get(k,"")):
            missing.add(k)
    if "vision" in env.get("LEFIT_PRIVACY_PROCESSORS","") and not env.get("LEFIT_AI_VISION_API_KEY"):
        missing.add("LEFIT_AI_VISION_API_KEY")
    if certs:
        for name in ("fullchain.pem", "privkey.pem"):
            if not (certs/name).is_file():
                missing.add("NGINX_CERTS/"+name)
        if not any(k.startswith("NGINX_CERTS/") for k in missing):
            try:
                ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER).load_cert_chain(
                    certs/"fullchain.pem", certs/"privkey.pem", password=lambda: "")
            except (ValueError, OSError):
                missing.add("NGINX_CERTS/keypair")
    else:
        missing.add("NGINX_CERTS")
    return sorted(missing)


def read_config(path):
    """Read plain single-line Compose assignments, never execute shell code."""
    env = {}
    for line in path.read_text(encoding="utf-8-sig").splitlines():
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        key, sep, value = line.partition("=")
        if not sep or key in env or not re.fullmatch("[A-Z0-9_]+", key):
            raise ValueError
        value = value.strip()
        if value.startswith(("'", '"')):
            if len(value) < 2 or value[-1] != value[0]:
                raise ValueError
            value = value[1:-1]
        else:
            value = value.split(" #", 1)[0].rstrip()
        env[key] = value
    return env


def main():
    args = argparse.ArgumentParser()
    args.add_argument("--config", type=Path, default=ROOT.parent/".env.example")
    args.add_argument("--nginx", type=Path, default=ROOT/"nginx/nginx.https.conf")
    args.add_argument("--certs", type=Path)
    opts = args.parse_args()
    env = read_config(opts.config)
    issues = gaps(env,opts.nginx.read_text(encoding="utf8"),opts.certs)
    for key in issues:
        print("CHECK", key)
    print("MANUAL: DNS_TLS_CHAIN DB_GRANTS OSS_ACL REDIS_ACL STORAGE_ENCRYPTION ARCHIVE BACKUP PROCESSORS")
    return int(bool(issues))


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (ValueError, OSError):
        raise SystemExit("CONFIG_READ_FAILED")
