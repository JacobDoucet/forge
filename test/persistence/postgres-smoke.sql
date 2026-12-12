-- Infrastructure smoke only; no Forge-generated PostgreSQL code yet.
-- Temporary objects are scoped to this connection, and the SQL fails closed.
SELECT current_database();
CREATE TEMP TABLE forge_smoke (
    occurrence text PRIMARY KEY,
    work_key text NOT NULL,
    active boolean NOT NULL
);
CREATE UNIQUE INDEX forge_smoke_active ON forge_smoke (work_key) WHERE active;

BEGIN;
INSERT INTO forge_smoke VALUES ('rolled-back', 'key', true);
ROLLBACK;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM forge_smoke) THEN
        RAISE EXCEPTION 'rollback left rows behind';
    END IF;
END
$$;

BEGIN;
INSERT INTO forge_smoke VALUES ('one', 'key', true);
DO $$
BEGIN
    BEGIN
        INSERT INTO forge_smoke VALUES ('duplicate', 'key', true);
        RAISE EXCEPTION 'partial unique index allowed duplicate active work';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;
END
$$;
UPDATE forge_smoke SET active = false WHERE occurrence = 'one';
INSERT INTO forge_smoke VALUES ('two', 'key', true);
DO $$
BEGIN
    IF (SELECT count(*) FROM forge_smoke) <> 2 OR
       (SELECT count(*) FROM forge_smoke WHERE active) <> 1 THEN
        RAISE EXCEPTION 'terminal work did not release active uniqueness';
    END IF;
END
$$;
ROLLBACK;
SELECT 'PostgreSQL infrastructure smoke passed' AS result;
