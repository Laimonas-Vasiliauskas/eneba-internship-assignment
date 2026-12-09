BEGIN;

DO $$
DECLARE
    inserted_id BIGINT;
    inserted_created_at TIMESTAMPTZ;
BEGIN
    INSERT INTO users (email, password_hash)
    VALUES ('migration-test@example.invalid', 'test-hash')
    RETURNING id, created_at INTO inserted_id, inserted_created_at;

    IF inserted_id IS NULL OR inserted_created_at IS NULL THEN
        RAISE EXCEPTION 'users identity or created_at default was not applied';
    END IF;

    BEGIN
        INSERT INTO users (email, password_hash)
        VALUES ('migration-test@example.invalid', 'another-hash');
        RAISE EXCEPTION 'duplicate email was accepted';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO users (email, password_hash)
        VALUES (NULL, 'test-hash');
        RAISE EXCEPTION 'null email was accepted';
    EXCEPTION WHEN not_null_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO users (email, password_hash)
        VALUES ('null-password@example.invalid', NULL);
        RAISE EXCEPTION 'null password_hash was accepted';
    EXCEPTION WHEN not_null_violation THEN
        NULL;
    END;
END;
$$;

ROLLBACK;