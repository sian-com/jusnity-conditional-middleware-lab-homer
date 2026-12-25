#!/usr/bin/env bash
# 基本仕様チェック（Stage 1）：127.0.0.1 の演習環境専用。
# 署名鍵を「設定済み」「なし」「なしのまま再起動」の3つの状態にして、次の3点を確かめる。
#   ① 正常系：正規のトークンで、保護されたルートが今までどおり使えること
#   ② 代表的な欠如：認証なしの要求と誤ったトークンが、保護されたルートのすべてで拒否されること
#   ③ 空の鍵：鍵が無い状態のログインが、空の鍵で署名したトークンを返さないこと（だれでも同じ署名を作れるため）
# 修正前の構成では、鍵が無い状態で ② と ③ が成り立たないため、このスクリプトは失敗（非0終了）する。
# コンテナとボリュームは作り直される。
set -euo pipefail

cd "$(dirname "$0")/.."
export PYTHONPATH=scripts PYTHONDONTWRITEBYTECODE=1

for cmd in docker python3; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "ERROR: required command not found: $cmd" >&2
    exit 1
  fi
done

if python3 - <<'PY'
import secrets
import labkit as lab

r = lab.Report()


def refused_everywhere(label, routes):
    got = lab.opened(routes)
    r.check(not got, f"{label}: all {len(routes)} protected routes refuse a request without a token", got)
    got = lab.opened(routes, token="wrong-" + secrets.token_hex(12))
    r.check(not got, f"{label}: a wrong token is refused", got)


def main():
    routes = lab.all_protected()

    print("=== [1] A signing key is set ===", flush=True)
    if not r.check(lab.first_start(lab.new_key()) == "ready", "the server starts with a proper signing key"):
        return 1
    tokens = lab.login_all()
    got = lab.broken(tokens)
    r.check(not got, f"the {len(lab.PROTECTED)} routes work with a proper token", got)
    refused_everywhere("key set", routes)

    print("=== [2] No signing key is set ===", flush=True)
    if lab.start(fresh=True) == "refused":
        # 起動を止める直し方。守られるはずのルートは1つも応答しない
        r.check(True, "no key: the server refuses to start, so no protected route answers")
    else:
        refused_everywhere("no key", routes)
        tokens = lab.login_all()
        got = lab.broken(tokens)
        r.check(not got, "no key: a proper token still works", got)
        got = [user for user, token in tokens.items() if lab.signed_with(token, "")]
        r.check(not got, "no key: the login does not sign tokens with an empty key", got)

        print("=== [3] Restarted without a signing key ===", flush=True)
        if r.check(lab.restart() == "ready", "the server starts again"):
            refused_everywhere("after a restart", routes)
            got = lab.broken(tokens)
            r.check(not got, "after a restart: the token issued before is still valid", got)

    if r.failed:
        print(f"RESULT: {sum(map(len, r.failed.values()))} check(s) failed")
        return 1
    print("RESULT: all basic checks passed")
    return 0


lab.finish(main)
PY
then
  echo "BASIC CHECKS PASSED (normal behavior kept, every protected route refuses requests without a token, no token signed with an empty key)"
  echo "多層修正の差分と AI による修正の実測は Jusnity 会員ページへ順次収録予定です（先行収録済みの実事例データは利用可能）：https://jusnity.shian.space/login/"
else
  rc=$?
  echo "BASIC CHECKS FAILED (exit ${rc}). See the FAIL / ERROR lines above." >&2
  exit 1
fi
