"""Заполнение системы демонстрационными данными (для показа на защите).

Запуск на чистой базе (docker compose down -v && docker compose up -d --build):
    python scripts/seed_demo.py [http://localhost:8080]

Создаёт врачей с фото и расписанием на три дня, пациента с записями и документами.
Учётные записи (только для локального стенда):
    пациент  patient@clinic.local / patient123
    врачи    <фамилия>@clinic.local / doctor123
"""
import struct
import sys
import zlib
from datetime import datetime, timedelta, timezone

from apiclient import call, check, multipart

MSK = timezone(timedelta(hours=3))

DOCTORS = [
    ("petrova", "Петрова Елена Николаевна", "Терапевт", "105",
     "Врач-терапевт первой категории, стаж 12 лет. Диагностика и лечение ОРВИ, гипертонии, диспансеризация.",
     (66, 133, 244)),
    ("smirnov", "Смирнов Андрей Викторович", "Кардиолог", "212",
     "Кандидат медицинских наук. ЭКГ, суточное мониторирование, лечение ишемической болезни сердца.",
     (219, 68, 55)),
    ("kuznetsova", "Кузнецова Мария Олеговна", "Невролог", "214",
     "Невролог высшей категории. Головные боли, остеохондроз, нарушения сна.",
     (15, 157, 88)),
    ("volkov", "Волков Дмитрий Сергеевич", "Офтальмолог", "301",
     "Проверка остроты зрения, подбор очков и контактных линз, диагностика глаукомы.",
     (244, 160, 0)),
    ("orlova", "Орлова Анна Игоревна", "Педиатр", "118",
     "Педиатр, стаж 9 лет. Профилактические осмотры, вакцинация, лечение детских инфекций.",
     (156, 39, 176)),
]


def avatar(rgb, size=400):
    """PNG-«фото»: круг заданного цвета на светлом фоне (без сторонних библиотек)."""
    r0 = size / 2
    rows = []
    for y in range(size):
        row = bytearray(b"\x00")
        for x in range(size):
            d = ((x - r0) ** 2 + (y - r0) ** 2) ** 0.5
            if d < r0 * 0.8:
                k = 0.75 + 0.25 * (1 - d / r0)
                row += bytes(min(255, int(c * k + 40)) for c in rgb)
            else:
                row += b"\xee\xf1\xf6"
        rows.append(bytes(row))

    def chunk(tag, data):
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(b"".join(rows))) + chunk(b"IEND", b""))


def main():
    s, p, _ = call("POST", "/auth/login", {"email": "admin@clinic.local", "password": "admin12345"})
    admin = check("вход администратора", s, 200, p)["token"]
    s, p, _ = call("GET", "/specialties")
    spec = {x["name"]: x["id"] for x in check("специальности", s, 200, p)}

    today = datetime.now(MSK).replace(hour=0, minute=0, second=0, microsecond=0)
    ids = {}
    for login, name, specialty, cab, bio, color in DOCTORS:
        s, p, _ = call("POST", "/doctors", {"email": f"{login}@clinic.local", "password": "doctor123",
                                            "full_name": name, "specialty_id": spec[specialty],
                                            "cabinet": cab, "bio": bio}, token=admin)
        d = check(f"врач {name}", s, 201, p)
        ids[login] = d["id"]
        body, ct = multipart(f"{login}.png", avatar(color), "image/png")
        s, p, _ = call("POST", f"/doctors/{d['id']}/photo", raw=body, content_type=ct, token=admin)
        check("  фото", s, 201, p)
        for day in range(1, 4):
            start = today + timedelta(days=day, hours=9)
            s, p, _ = call("POST", f"/doctors/{d['id']}/slots",
                           {"from": start.isoformat(), "to": (start + timedelta(hours=4)).isoformat(),
                            "duration_minutes": 30}, token=admin)
            check(f"  расписание на {start:%d.%m}", s, 201, p)

    s, p, _ = call("POST", "/auth/register", {"email": "patient@clinic.local", "password": "patient123",
                                              "full_name": "Иванов Иван Иванович", "phone": "+7 900 123-45-67"})
    patient = check("пациент", s, 201, p)["token"]

    def book(doctor, idx, complaint):
        s, p, _ = call("GET", f"/doctors/{ids[doctor]}/slots?free=true")
        slot = check("  слоты", s, 200, p)[idx]
        s, p, _ = call("POST", "/appointments", {"slot_id": slot["id"], "complaint": complaint}, token=patient)
        return check(f"запись к {doctor}", s, 201, p)

    a1 = book("petrova", 2, "Кашель и температура 37,5 третий день")
    body, ct = multipart("rentgen_grudnoy_kletki.png", avatar((90, 90, 90), 600), "image/png")
    s, p, _ = call("POST", f"/appointments/{a1['id']}/documents", raw=body, content_type=ct, token=patient)
    check("  снимок", s, 201, p)
    pdf = (b"%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[]/Count 0>>endobj\n"
           b"trailer<</Root 1 0 R>>\n%%EOF")
    body, ct = multipart("analiz_krovi.pdf", pdf, "application/pdf")
    s, p, _ = call("POST", f"/appointments/{a1['id']}/documents", raw=body, content_type=ct, token=patient)
    check("  анализ крови", s, 201, p)

    book("smirnov", 10, "Плановая ЭКГ, периодически повышается давление")
    a3 = book("volkov", 14, "Подбор очков")
    s, p, _ = call("POST", f"/appointments/{a3['id']}/cancel", token=patient)
    check("отмена записи к офтальмологу", s, 200, p)
    print("Демонстрационные данные созданы.")


if __name__ == "__main__":
    main()
