#!/usr/bin/env bash
# main ブランチで、4つの観点の防御の欠如が実際に起きることを確かめる（127.0.0.1 の演習環境専用）。
# 架空の管理 API を署名鍵の状態を変えて起動し、認証なしの読み取り要求が拒否されるかどうかを見るだけ。
# コンテナと鍵のボリュームは作り直される。続けて何度でも実行できる。
set -euo pipefail

cd "$(dirname "$0")/.."
export PYTHONPATH=scripts PYTHONDONTWRITEBYTECODE=1

python3 - <<'PY'
import sys
import labkit as lab

SAMPLE = "replace-this-sample-signing-key-before-real-use"  # app/settings.sample.env の見本の値


def fail(msg):
    print(f"FAIL: {msg}", file=sys.stderr)
    return 1


def main():
    routes = lab.all_protected()
    # 処理の中でも役割を確かめるルート。認証処理が外れていても 403 になるので、これだけ見ると気づけない
    inner = "GET /desk/members"
    want = [f"{m} {p} (HTTP 200)" for m, p, *_ in routes if f"{m} {p}" != inner]

    print("=== [0] With a signing key, requests without a token are refused ===", flush=True)
    if lab.first_start(lab.new_key()) != "ready":
        return fail("the server did not start with a proper signing key")
    if lab.opened(routes):
        return fail(f"expected every route to be refused, but these were open: {lab.opened(routes)}")
    print(f"  all {len(routes)} protected routes are refused. Nothing looks wrong in this state")

    print("=== [1] Layer 1: the server starts without a signing key, and signs tokens with an empty one ===", flush=True)
    for label, begin in (("no signing key", lambda: lab.start(fresh=True)), ("after a restart", lab.restart)):
        if begin() != "ready":
            return fail("the server refused to start without a signing key")
        got = lab.opened(routes)
        if got != want:
            return fail(f"{label}: expected {len(want)} protected routes to answer without a token, but got {got or 'none'}")
        print(f"  {label}: {len(got)} of {len(routes)} protected routes answer without a token")
    print(f"  {inner} still says HTTP {lab.http('GET', '/desk/members')[0]}, because its handler checks the role again")
    if not lab.signed_with(lab.login("staff"), ""):
        return fail("expected the token to be signed with an empty key")
    print("REPRODUCED Layer 1: no key is made or required at startup, and the login signs tokens with an empty key")

    print("=== [2] Layer 2: the router skips the guards although a key file exists ===", flush=True)
    lab.reset()
    key = lab.new_key()
    lab.put_key_file(key)
    if lab.start() != "ready":
        return fail("the server did not start with a key file")
    if not lab.signed_with(lab.login("staff"), key):
        return fail("expected the login to use the key file")
    if lab.opened(routes) != want:
        return fail(f"expected {len(want)} routes to be open, but got {lab.opened(routes) or 'none'}")
    print(f"REPRODUCED Layer 2: tokens are signed with a proper key, but {len(want)} routes in all three groups answer without a token")

    print("=== [3] Layer 3: the guards are registered, but let requests pass when the key is empty ===", flush=True)
    if lab.start("   ", fresh=True) != "ready":
        return fail("the server did not start with a blank key")
    if lab.opened(routes) != want:
        return fail(f"expected {len(want)} routes to be open, but got {lab.opened(routes) or 'none'}")
    print("REPRODUCED Layer 3: a blank key makes the router register the guards, and both guards skip the check")

    print("=== [4] Layer 4: a published sample key is accepted as the real key ===", flush=True)
    if lab.start(SAMPLE, fresh=True) != "ready":
        return fail("the server refused the sample key")
    if not lab.signed_with(lab.login("staff"), SAMPLE):
        return fail("expected the login to use the sample key")
    print("REPRODUCED Layer 4: tokens are signed with the sample key that anyone can read in this repository")
    print("ALL DEFENSE-GAP REPRODUCTION CHECKS PASSED")
    return 0


lab.finish(main)
PY
