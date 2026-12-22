"""Loopback gateway smoke test on Windows. Requires nginx.exe and openssl.exe on PATH."""
import concurrent.futures
import http.client
import json
import shutil
import ssl
import subprocess
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


class Echo(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        assert self.headers["X-Real-IP"] == self.headers["X-Forwarded-For"] == "127.0.0.1"
        assert not self.headers.get("Forwarded")
        assert self.headers["X-Request-ID"] != "MARKER"
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        self.wfile.write(b": ping\n\n")
        self.wfile.flush()
        if "/chat/" in self.path:
            self.server.ack.wait(3)
        self.wfile.write(b"event: done\n\n")


def smoke(tmp, backend, tls, alias=False):
    nginx = Path(shutil.which("nginx.exe"))
    name = "nginx.https.conf" if tls else "nginx.conf"
    conf = (Path(__file__).parent / "nginx" / name).read_text(encoding="utf8")
    if tls:
        assert conf.count("server_name lefit.cyou;") == 2
        www = Path(__file__).parent / "nginx" / ("www-true.conf" if alias else "www-false.conf")
        assert conf.count("include /etc/nginx/www.conf;") == 2
        conf = conf.replace("include /etc/nginx/www.conf;", www.read_text(encoding="utf8"))
    for a, b in {
        "/etc/nginx/mime.types": (nginx.parent/"conf/mime.types").as_posix(),
        "/etc/nginx/certs/": "certs/",
        "/var/run/nginx.pid": "logs/nginx.pid",
        "/usr/share/nginx/html": "html",
        "/dev/stdout": "logs/access.log",
        "/dev/null": "logs/error.log",
        "worker_processes auto": "worker_processes 1",
        "listen 80;": "listen 127.0.0.1:34967;",
        "listen 443 ssl;": "listen 127.0.0.1:34968 ssl;",
        "backend-go:8080 resolve": "127.0.0.1:"+str(backend.server_port),
    }.items():
        conf = conf.replace(a, b)
    (tmp/name).write_text(conf, encoding="utf8")
    cmd = [nginx,"-p","./","-c",name]
    subprocess.run(cmd+["-t"],cwd=tmp,check=True)
    proc = subprocess.Popen(cmd,cwd=tmp)
    ctx = ssl.create_default_context(cafile=str(tmp/"certs/fullchain.pem"))
    backend.ack.clear()

    def get(path, secure=tls, host="lefit.cyou" if tls else "localhost", body=None):
        conn = (http.client.HTTPSConnection("127.0.0.1",34968,timeout=5,context=ctx)
                if secure else http.client.HTTPConnection("127.0.0.1",34967,timeout=5))
        try:
            conn.request("GET" if body is None else "POST",path,body=body,headers={
                "Host":host,"X-Request-ID":"MARKER","Referer":"MARKER",
                "Forwarded":"MARKER","X-Forwarded-For":"MARKER","X-Real-IP":"MARKER"})
            reply = conn.getresponse()
            if "/chat/" in path:
                assert reply.readline()==b": ping\n"
                backend.ack.set()
            return reply.status, reply.headers, reply.read()
        finally:
            conn.close()

    try:
        for _ in range(40):
            try:
                assert get("/gateway-health",False)[0]==200
                break
            except ConnectionRefusedError:
                time.sleep(.1)
        else:
            raise RuntimeError("gateway unavailable")
        if tls:
            status, headers, _ = get("/path",False)
            assert status==301 and headers["Location"]=="https://lefit.cyou/path"
            for secure in (False, True):
                status, headers, _ = get("/path?q=1", secure, "www.lefit.cyou")
                if alias:
                    assert status == 301 and headers["Location"] == "https://lefit.cyou/path?q=1"
                else:
                    assert status == 421
                assert get("/", secure, "lefit.cyou.invalid")[0] == 421
            assert get("/",False,"untrusted.invalid")[0]==421
            assert get("/",True,"untrusted.invalid")[0]==421
        status, headers, _ = get("/")
        assert status==200 and "camera=(self)" in headers["Permissions-Policy"]
        assert "frame-ancestors 'none'" in headers["Content-Security-Policy"]
        assert bool(headers.get("Strict-Transport-Security"))==tls
        assert get("/internal/v1/privacy/check")[0]==404
        assert get("/api/v1/auth/register",body=b"x"*1048577)[0]==413
        start=time.monotonic()
        assert b"event: done" in get("/api/v1/chat/sessions/1/messages?x=MARKER")[2]
        assert time.monotonic()-start < 2.9
        with concurrent.futures.ThreadPoolExecutor(2) as pool:
            for status, headers, _ in pool.map(get,["/api/v1/public/site"]*8):
                assert status==200 and len(headers["X-Request-ID"])==32
        print(name,"health, headers, isolation, 413, proxy, SSE and 2 x 4 requests passed")
    finally:
        subprocess.run(cmd+["-s","quit"],cwd=tmp,check=True)
        proc.wait(timeout=12)
    logs=(tmp/"logs/access.log").read_text()
    assert "MARKER" not in logs and "MARKER" not in (tmp/"logs/error.log").read_text()
    for line in logs.splitlines():
        assert json.loads(line)["purpose"]=="network"
    print("cumulative events",len(logs.splitlines()),"bytes",len(logs.encode()))


if __name__=="__main__":
    with tempfile.TemporaryDirectory(dir=".") as folder, ThreadingHTTPServer(("127.0.0.1",0),Echo) as server:
        tmp=Path(folder).resolve()
        for name in ["certs","html","logs","temp"]:
            (tmp/name).mkdir()
        (tmp/"html/index.html").write_text("ok")
        subprocess.run(["openssl","req","-x509","-newkey","rsa:2048","-nodes",
                        "-keyout","certs/privkey.pem","-out","certs/fullchain.pem",
                        "-days","1","-subj","/CN=localhost","-addext",
                        "subjectAltName=DNS:localhost,IP:127.0.0.1"],
                       cwd=tmp,check=True,stderr=subprocess.DEVNULL)
        server.ack=threading.Event()
        threading.Thread(target=server.serve_forever,daemon=True).start()
        try:
            for secure in [False,True]:
                smoke(tmp,server,secure)
            smoke(tmp,server,True,alias=True)
        finally:
            server.shutdown()
