-- Интервалы одного врача не могут пересекаться: уникальность (doctor_id, starts_at)
-- не запрещала, например, 09:00–09:30 и 09:15–09:45. Границы встык допустимы,
-- так как tstzrange по умолчанию не включает правый конец.
CREATE EXTENSION IF NOT EXISTS btree_gist;

ALTER TABLE slots
    ADD CONSTRAINT slots_no_overlap
    EXCLUDE USING gist (doctor_id WITH =, tstzrange(starts_at, ends_at) WITH &&);
