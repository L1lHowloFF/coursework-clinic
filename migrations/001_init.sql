-- Начальная схема базы данных системы записи к врачу.

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    email         TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    full_name     TEXT        NOT NULL,
    phone         TEXT        NOT NULL DEFAULT '',
    role          TEXT        NOT NULL CHECK (role IN ('patient', 'doctor', 'admin')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE specialties (
    id   BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
);

CREATE TABLE media_files (
    id             BIGSERIAL PRIMARY KEY,
    owner_id       BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind           TEXT        NOT NULL CHECK (kind IN ('doctor_photo', 'medical_document')),
    appointment_id BIGINT,
    original_name  TEXT        NOT NULL,
    content_type   TEXT        NOT NULL,
    size_bytes     BIGINT      NOT NULL CHECK (size_bytes > 0),
    object_key     TEXT        NOT NULL UNIQUE,
    thumbnail_key  TEXT        NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE doctors (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    specialty_id BIGINT NOT NULL REFERENCES specialties (id),
    cabinet      TEXT   NOT NULL,
    bio          TEXT   NOT NULL DEFAULT '',
    photo_id     BIGINT REFERENCES media_files (id) ON DELETE SET NULL
);

CREATE TABLE slots (
    id        BIGSERIAL PRIMARY KEY,
    doctor_id BIGINT      NOT NULL REFERENCES doctors (id) ON DELETE CASCADE,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at   TIMESTAMPTZ NOT NULL,
    CHECK (ends_at > starts_at),
    UNIQUE (doctor_id, starts_at)
);

CREATE INDEX slots_doctor_time_idx ON slots (doctor_id, starts_at);

CREATE TABLE appointments (
    id           BIGSERIAL PRIMARY KEY,
    patient_id   BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    doctor_id    BIGINT      NOT NULL REFERENCES doctors (id) ON DELETE CASCADE,
    slot_id      BIGINT      NOT NULL REFERENCES slots (id) ON DELETE CASCADE,
    status       TEXT        NOT NULL CHECK (status IN ('booked', 'cancelled', 'completed')),
    complaint    TEXT        NOT NULL DEFAULT '',
    doctor_notes TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Главная гарантия от двойной записи: на один слот может быть
-- только одна активная запись, даже при одновременных запросах.
CREATE UNIQUE INDEX appointments_one_active_per_slot
    ON appointments (slot_id) WHERE status = 'booked';

CREATE INDEX appointments_patient_idx ON appointments (patient_id);
CREATE INDEX appointments_doctor_idx ON appointments (doctor_id);

ALTER TABLE media_files
    ADD CONSTRAINT media_files_appointment_fk
    FOREIGN KEY (appointment_id) REFERENCES appointments (id) ON DELETE CASCADE;
