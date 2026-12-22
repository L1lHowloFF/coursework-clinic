"""Минимальный HTTP-клиент для REST API (только стандартная библиотека)."""
import json
import sys
import uuid
from urllib import request, error

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8080").rstrip("/") + "/api/v1"
passed = 0


def call(method, path, body=None, token=None, raw=None, content_type=None, trailing=b""):
    headers = {}
    data = None
    if body is not None:
        data = json.dumps(body).encode() + trailing
        headers["Content-Type"] = "application/json"
    if raw is not None:
        data, headers["Content-Type"] = raw, content_type
    if token:
        headers["Authorization"] = "Bearer " + token
    req = request.Request(BASE + path, data=data, method=method, headers=headers)
    try:
        with request.urlopen(req) as r:
            payload = r.read()
            return r.status, payload, r.headers.get("Content-Type", "")
    except error.HTTPError as e:
        return e.code, e.read(), e.headers.get("Content-Type", "")


def check(name, status, expected, payload=b""):
    global passed
    ok = status == expected
    print(("OK  " if ok else "FAIL"), f"{name}: {status}")
    if not ok:
        print("     ожидалось", expected, "ответ:", payload[:300].decode(errors="replace"))
        sys.exit(1)
    passed += 1
    if payload and payload[:1] in (b"{", b"["):
        return json.loads(payload)
    return payload


def multipart(filename, content, ctype):
    boundary = uuid.uuid4().hex
    body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{filename}\"\r\n"
            f"Content-Type: {ctype}\r\n\r\n").encode() + content + f"\r\n--{boundary}--\r\n".encode()
    return body, "multipart/form-data; boundary=" + boundary
