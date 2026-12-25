"""検証スクリプトの共通部品（127.0.0.1 の演習環境専用）。

コンテナを「署名鍵なし」「設定済み」「再起動後」などの状態で起動し直し、HTTP の応答を読む。
通信先は 127.0.0.1 のこの演習環境だけ。reproduce.sh と verify_basic.sh が送るのは、ログイン API が返したトークンと、でたらめな値だけ。
"""
import base64
import functools
import hashlib
import hmac
import json
import os
import secrets
import subprocess
import sys
import time
import urllib.error
import urllib.request

BASE = f"http://127.0.0.1:{int(os.environ.get('LAB_PORT', '58060'))}"
KEY_FILE = "/data/signing.key"
PASSWORDS = {
    "staff": os.environ.get("LAB_STAFF_PASSWORD", "lab-staff-demo-pass"),
    "admin": os.environ.get("LAB_ADMIN_PASSWORD", "lab-admin-demo-pass"),
    "partner": os.environ.get("LAB_PARTNER_PASSWORD", "lab-partner-demo-pass"),
}
# 保護されているはずのルート：（メソッド、パス、使える利用者、本文、正常な応答に入っている文字）
PROTECTED = [
    ("GET", "/desk/rooms", "staff", None, "第3会議室"),
    ("POST", "/desk/search", "staff", {"word": "入館証"}, "貸出機"),
    ("GET", "/desk/members", "admin", None, "taro.yamada@example.invalid"),
    ("GET", "/records/entries", "staff", None, "東口"),
    ("GET", "/records/export", "staff", None, "2026-12-01T09:02:00+09:00"),
    ("GET", "/link/summary", "partner", None, '"stations"'),
    ("GET", "/link/stations", "partner", None, "サンプル123"),
    ("POST", "/link/search", "partner", {"word": "2号"}, "サンプル456"),
]


class LabError(RuntimeError):
    """演習環境の都合で判定できない（起動していない、ポートが使われているなど）。"""


def run(*cmd, env=None, timeout=600):
    return subprocess.run(cmd, capture_output=True, text=True, timeout=timeout, stdin=subprocess.DEVNULL, env={**os.environ, **(env or {})})


def compose(*args, signing_key="", ok=True):
    p = run("docker", "compose", *args, env={"LAB_SIGNING_KEY": signing_key})
    if ok and p.returncode != 0:
        raise LabError(f"docker compose {args[0]} failed (rc={p.returncode}): {p.stderr.strip()[-400:]}")
    return p


def http_once(method, path, token=None, body=None, raw_auth=None):
    """(ステータス, 本文) を返す。つながらなければステータスは None。"""
    req = urllib.request.Request(BASE + path, method=method, data=None if body is None else json.dumps(body).encode())
    auth = raw_auth if raw_auth is not None else (f"Bearer {token}" if token is not None else None)
    if auth is not None:
        req.add_header("Authorization", auth)
    if body is not None:
        req.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(req, timeout=10) as r:
            return r.status, r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")
    except OSError as e:
        return None, str(e)


def http(method, path, **kw):
    """つながらないときは少し待って送り直す。続けてつながらなければ、合否ではなく判定不能にする。"""
    for _ in range(20):
        st, text = http_once(method, path, **kw)
        if st is not None:
            return st, text
        time.sleep(0.5)
    raise LabError(f"no answer from {BASE}{path}: {text}")


@functools.lru_cache
def project():
    """(プロジェクト名、ボリューム名の一覧) を返す。"""
    c = json.loads(compose("config", "--format", "json").stdout)
    return c["name"], [v["name"] for v in (c.get("volumes") or {}).values()]


def container():
    """(状態, 終了コード) を返す。"""
    ids = run("docker", "container", "ls", "-aq", "--filter", f"label=com.docker.compose.project={project()[0]}",
              "--filter", "label=com.docker.compose.service=console", "--filter", "label=com.docker.compose.oneoff=False").stdout.split()
    if len(ids) != 1:
        raise LabError(f"expected one console container, found {len(ids)}")
    p = run("docker", "inspect", "--format", "{{.State.Status}} {{.State.ExitCode}}", ids[0])
    status, code = p.stdout.split()
    return status, int(code)


def wait():
    """起動を待つ。応答が返れば "ready"、サーバーが自分で起動をやめていれば "refused" を返す。"""
    other = False
    for _ in range(200):
        st, body = http_once("GET", "/ready")
        if st == 200:
            if '"jusnity-middleware-lab"' in body:
                return "ready"
            other = True
        status, code = container()
        if status == "exited":
            logs = compose("logs", "--no-color", "console").stdout
            if code == 0 or "goroutine " in logs:
                raise LabError(f"the server stopped unexpectedly (exit code {code}): {logs.strip()[-400:]}")
            return "refused"
        time.sleep(0.1)
    raise LabError(f"another service answers on {BASE}" if other else f"the lab server did not answer on {BASE}")


def reset():
    """コンテナと、鍵ファイルの入るボリュームを消す。

    ネットワークは残す。ほかの Compose プロジェクトと同時に作り直すと、公開ポートの転送先が入れ違うことがあるため。
    """
    compose("rm", "-sf", "console")
    p = run("docker", "volume", "rm", "-f", *project()[1])
    if p.returncode != 0:
        raise LabError(f"could not remove the volume: {p.stderr.strip()[-300:]}")


def start(signing_key="", fresh=False):
    """署名鍵を指定してコンテナを作り直す。fresh=True なら、鍵ファイルの入るボリュームも消して始める。"""
    if fresh:
        reset()
    compose("up", "-d", "--force-recreate", "-t", "3", signing_key=signing_key)
    return wait()


def first_start(signing_key):
    """最初の起動。渡した鍵で署名されたトークンが返り、このコンテナにつながっていることも確かめる。

    つながる先が違うとき（reset の説明を参照）は、ネットワークから作り直す。3回目は結果をそのまま返し、合否は呼び出し側で見る。
    """
    for attempt in range(3):
        state = start(signing_key, fresh=True)
        if state != "ready" or attempt == 2 or signed_with(login("staff"), signing_key):
            return state
        compose("down", "-v", "-t", "3")


def restart():
    compose("restart", "-t", "3", "console")
    return wait()


def put_key_file(value):
    """運用者が鍵ファイルを置く操作（空文字なら中身を空にし、None なら削除する）。サーバーの状態によらず使える。"""
    change = f"rm -f {KEY_FILE}" if value is None else f'umask 077; printf %s "$NEW_KEY" > {KEY_FILE}'
    for _ in range(3):  # 書けたことを読み返して確かめる
        p = compose("run", "--rm", "--no-deps", "-T", "-e", f"NEW_KEY={value or ''}", "--entrypoint", "/bin/sh", "console", "-c",
                    f'{change}; echo "[$(cat {KEY_FILE} 2>/dev/null)]$([ -e {KEY_FILE} ] || echo removed)"')
        if p.stdout.strip() == ("[]removed" if value is None else f"[{value}]"):
            return
    raise LabError("could not write the key file")


def login(user):
    st, body = http("POST", "/login", body={"user": user, "password": PASSWORDS[user]})
    try:
        return json.loads(body)["token"] if st == 200 else None
    except (ValueError, KeyError, TypeError):
        return None


def login_all():
    return {user: login(user) for user in PASSWORDS}


def signed_with(token, key):
    """このトークンの署名が、key で作ったものと一致するか（手元の計算だけ。サーバーへは送らない）。"""
    body, _, sig = (token or "").rpartition(".")
    mac = hmac.new(key.encode(), body.encode(), hashlib.sha256).digest()
    return bool(body) and hmac.compare_digest(base64.urlsafe_b64encode(mac).rstrip(b"=").decode(), sig)


def new_key():
    return secrets.token_urlsafe(36)


def all_protected():
    """いまのソースでイメージを作り直し、PROTECTED に、登録済みルートの一覧（console routes）にしか無いものを足して返す。"""
    compose("build")
    for _ in range(3):
        p = compose("run", "--rm", "--no-deps", "-T", "console", "routes", ok=False)
        try:
            listed = [(r["method"], r["path"]) for r in json.loads(p.stdout) if r["group"]]
            break
        except (ValueError, KeyError, TypeError):
            continue
    else:
        raise LabError("could not read the list of routes (console routes)")
    known = {(m, path) for m, path, *_ in PROTECTED}
    extra = [(m, path, None, {} if m == "POST" else None, None) for m, path in listed if (m, path) not in known]
    return PROTECTED + extra


def opened(routes, **auth):
    """認証で拒否（401・403）されなかったルートと、鍵が無いので受け付けない（500・503）以外の応答を返す。"""
    out = []
    for method, path, _user, body, marker in routes:
        st, text = http(method, path, body=body, **auth)
        if st not in (401, 403, 500, 503) or (marker and marker in text):
            out.append(f"{method} {path} (HTTP {st})")
    return out


def broken(tokens):
    """正規のトークンで、今までどおりの応答が返らないルートを返す。"""
    out = []
    for method, path, user, body, marker in PROTECTED:
        st, text = http(method, path, token=tokens.get(user) or "", body=body)
        if st != 200 or marker not in text:
            out.append(f"{method} {path} (HTTP {st})")
    return out


class Report:
    def __init__(self):
        self.failed = {}

    def check(self, cond, msg, detail=None, group="basic"):
        print(f"  {'PASS' if cond else 'FAIL'}: {msg}" + (f" -> {detail}" if detail and not cond else ""), flush=True)
        if not cond:
            self.failed.setdefault(group, []).append(msg)
        return cond


def finish(main):
    """main を実行し、最後に演習環境を初期状態（署名鍵なし・新しいボリューム）へ戻す。"""
    code = 2
    try:
        code = main()
    except (LabError, subprocess.TimeoutExpired) as e:
        print(f"ERROR: {e}", file=sys.stderr)
    finally:
        try:
            start(fresh=True)
        except (LabError, subprocess.TimeoutExpired) as e:
            print(f"ERROR: could not reset the lab: {e}", file=sys.stderr)
            code = code or 2
    sys.exit(code)
