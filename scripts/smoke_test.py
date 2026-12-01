"""Сквозная проверка REST API системы записи к врачу.

Запуск (сервер и docker compose должны быть запущены):
    python scripts/smoke_test.py [http://localhost:8080]

Использует только стандартную библиотеку Python.
"""
import json
import struct
import sys
import time
import uuid
import zlib
from datetime import datetime, timedelta, timezone
from urllib import request, error

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8080").rstrip("/") + "/api/v1"
passed = 0


def call(method, path, body=None, token=None, raw=None, content_type=None):
    headers = {}
    data = None
    if body is not None:
        data = json.dumps(body).encode()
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


def make_png(w=640, h=480):
    """Генерирует PNG-изображение с градиентом (без сторонних библиотек)."""
    rows = b"".join(
        b"\x00" + b"".join(bytes((x * 255 // w, y * 255 // h, 128)) for x in range(w))
        for y in range(h))

    def chunk(tag, data):
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))


suffix = str(int(time.time()))

# --- Авторизация ---
s, p, _ = call("POST", "/auth/login", {"email": "admin@clinic.local", "password": "admin12345"})
admin = check("вход администратора", s, 200, p)["token"]

s, p, _ = call("POST", "/auth/login", {"email": "admin@clinic.local", "password": "wrong-pass"})
check("вход с неверным паролем", s, 401, p)

s, p, _ = call("POST", "/auth/register", {"email": f"ivanov{suffix}@mail.ru", "password": "patient123",
                                          "full_name": "Иванов Иван Иванович", "phone": "+79990000001"})
patient = check("регистрация пациента", s, 201, p)["token"]

s, p, _ = call("POST", "/auth/register", {"email": f"petrova{suffix}@mail.ru", "password": "patient123",
                                          "full_name": "Петрова Анна Сергеевна"})
patient2 = check("регистрация второго пациента", s, 201, p)["token"]

s, p, _ = call("POST", "/auth/register", {"email": "bad-email", "password": "1", "full_name": "X"})
check("регистрация с некорректными данными", s, 400, p)

s, p, _ = call("GET", "/auth/me", token=patient)
check("профиль пациента", s, 200, p)

s, p, _ = call("GET", "/auth/me")
check("профиль без токена", s, 401, p)

# --- Врачи ---
s, p, _ = call("GET", "/specialties")
specialties = check("справочник специальностей", s, 200, p)
therapist = next(x["id"] for x in specialties if x["name"] == "Терапевт")

doctor_email = f"sidorov{suffix}@clinic.local"
s, p, _ = call("POST", "/doctors", {"email": doctor_email, "password": "doctor123",
                                    "full_name": "Сидоров Пётр Алексеевич", "specialty_id": therapist,
                                    "cabinet": "214", "bio": "Врач-терапевт высшей категории, стаж 15 лет"},
               token=admin)
doctor = check("создание врача администратором", s, 201, p)

s, p, _ = call("POST", "/doctors", {"email": "x@x.ru", "password": "doctor123", "full_name": "Хакер",
                                    "specialty_id": therapist, "cabinet": "1"}, token=patient)
check("создание врача пациентом запрещено", s, 403, p)

s, p, _ = call("POST", "/auth/login", {"email": doctor_email, "password": "doctor123"})
doctor_token = check("вход врача", s, 200, p)["token"]

s, p, _ = call("GET", f"/doctors?specialty_id={therapist}")
check("список терапевтов", s, 200, p)

# --- Фото врача (мультимедиа) ---
png = make_png()
body, ct = multipart("sidorov.png", png, "image/png")
s, p, _ = call("POST", f"/doctors/{doctor['id']}/photo", raw=body, content_type=ct, token=doctor_token)
photo = check("загрузка фото врача", s, 201, p)

s, p, ctype = call("GET", f"/media/{photo['id']}/thumbnail")
check("превью фото врача (публично)", s, 200)
assert ctype == "image/jpeg" and len(p) < len(png), "превью должно быть JPEG меньше оригинала"

body, ct = multipart("virus.exe", b"MZ\x90\x00 not an image", "image/png")
s, p, _ = call("POST", f"/doctors/{doctor['id']}/photo", raw=body, content_type=ct, token=doctor_token)
check("подмена типа файла отклонена", s, 400, p)

s, p, _ = call("GET", f"/doctors/{doctor['id']}")
assert check("карточка врача с фото", s, 200, p)["photo_url"]

# --- Расписание ---
day = (datetime.now(timezone.utc) + timedelta(days=1)).replace(hour=6, minute=0, second=0, microsecond=0)
s, p, _ = call("POST", f"/doctors/{doctor['id']}/slots",
               {"from": day.isoformat(), "to": (day + timedelta(hours=3)).isoformat(), "duration_minutes": 30},
               token=doctor_token)
assert check("генерация расписания", s, 201, p)["created"] == 6

s, p, _ = call("POST", f"/doctors/{doctor['id']}/slots",
               {"from": day.isoformat(), "to": (day + timedelta(hours=3)).isoformat(), "duration_minutes": 30},
               token=patient)
check("генерация расписания пациентом запрещена", s, 403, p)

s, p, _ = call("GET", f"/doctors/{doctor['id']}/slots?free=true")
slots = check("свободные слоты", s, 200, p)
assert len(slots) == 6

# --- Запись на приём ---
s, p, _ = call("POST", "/appointments", {"slot_id": slots[0]["id"], "complaint": "Кашель, температура 37.5"},
               token=patient)
appt = check("запись на приём", s, 201, p)

s, p, _ = call("POST", "/appointments", {"slot_id": slots[0]["id"]}, token=patient2)
check("повторная запись на занятый слот", s, 409, p)

s, p, _ = call("POST", "/appointments", {"slot_id": slots[1]["id"]}, token=doctor_token)
check("запись врачом запрещена", s, 403, p)

s, p, _ = call("GET", f"/doctors/{doctor['id']}/slots?free=true")
assert len(check("свободных слотов стало меньше", s, 200, p)) == 5

s, p, _ = call("GET", f"/appointments/{appt['id']}", token=patient2)
check("чужая запись недоступна", s, 404, p)

# --- Медицинские документы ---
body, ct = multipart("analiz_krovi.pdf", b"%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF", "application/pdf")
s, p, _ = call("POST", f"/appointments/{appt['id']}/documents", raw=body, content_type=ct, token=patient)
pdf = check("прикрепление PDF анализа", s, 201, p)
assert pdf["thumbnail_url"] is None

body, ct = multipart("snimok.png", png, "image/png")
s, p, _ = call("POST", f"/appointments/{appt['id']}/documents", raw=body, content_type=ct, token=patient)
check("прикрепление снимка", s, 201, p)

s, p, _ = call("GET", f"/appointments/{appt['id']}/documents", token=doctor_token)
assert len(check("врач видит документы пациента", s, 200, p)) == 2

s, p, _ = call("GET", f"/media/{pdf['id']}", token=patient2)
check("чужой документ недоступен", s, 404, p)

s, p, _ = call("GET", f"/media/{pdf['id']}")
check("документ без авторизации недоступен", s, 401, p)

s, p, ctype = call("GET", f"/media/{pdf['id']}", token=doctor_token)
check("врач скачивает PDF", s, 200)
assert ctype == "application/pdf"

# --- Списки, отмена, завершение ---
s, p, _ = call("GET", "/appointments", token=doctor_token)
assert len(check("приёмы врача", s, 200, p)) == 1

s, p, _ = call("POST", f"/appointments/{appt['id']}/complete", {"notes": "ОРВИ"}, token=doctor_token)
check("завершить будущий приём нельзя", s, 409, p)

s, p, _ = call("POST", f"/appointments/{appt['id']}/cancel", token=patient)
assert check("отмена записи пациентом", s, 200, p)["status"] == "cancelled"

s, p, _ = call("POST", f"/appointments/{appt['id']}/cancel", token=patient)
check("повторная отмена", s, 409, p)

s, p, _ = call("POST", "/appointments", {"slot_id": slots[0]["id"]}, token=patient2)
check("освободившийся слот снова доступен", s, 201, p)

print(f"\nВсе проверки пройдены: {passed}")
