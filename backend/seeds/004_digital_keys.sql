BEGIN;

SELECT pg_advisory_xact_lock(731402, 4);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM offers offer
        CROSS JOIN generate_series(1, 5) AS key_number(value)
        JOIN digital_keys existing
            ON existing.key_code = format('FAKE-KEY-%s-%s', offer.id, key_number.value)
        WHERE existing.offer_id <> offer.id
    ) THEN
        RAISE EXCEPTION 'A generated fake key code already belongs to a different offer';
    END IF;
END;
$$;

INSERT INTO digital_keys (offer_id, key_code)
SELECT offer.id,
       format('FAKE-KEY-%s-%s', offer.id, key_number.value)
FROM offers offer
CROSS JOIN generate_series(1, 5) AS key_number(value)
ON CONFLICT (key_code) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM offers offer
        CROSS JOIN generate_series(1, 5) AS key_number(value)
        LEFT JOIN digital_keys seeded
            ON seeded.key_code = format('FAKE-KEY-%s-%s', offer.id, key_number.value)
        WHERE seeded.id IS NULL OR seeded.offer_id <> offer.id
    ) THEN
        RAISE EXCEPTION 'Digital key seed did not create all five fake keys for every offer';
    END IF;
END;
$$;

COMMIT;