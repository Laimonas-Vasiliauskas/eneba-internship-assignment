BEGIN;

DO $$
DECLARE
    test_user_id BIGINT;
    test_order_id BIGINT;
    test_offer_id BIGINT;
    test_order_item_id BIGINT;
    test_key_id BIGINT;
    inserted_created_at TIMESTAMPTZ;
    test_key_code TEXT := 'digital-key-migration-test-' || txid_current();
BEGIN
    SELECT id INTO test_offer_id FROM offers ORDER BY id LIMIT 1;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'digital keys migration test requires an existing offer';
    END IF;

    INSERT INTO users (email, password_hash)
    VALUES ('digital-keys-migration-test-' || txid_current() || '@example.invalid', 'test-hash')
    RETURNING id INTO test_user_id;

    INSERT INTO orders (user_id, status, total_price_minor, currency)
    VALUES (test_user_id, 'pending', 0, 'EUR')
    RETURNING id INTO test_order_id;

    INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
    VALUES (test_order_id, test_offer_id, 1, 0)
    RETURNING id INTO test_order_item_id;

    INSERT INTO digital_keys (offer_id, key_code)
    VALUES (test_offer_id, test_key_code)
    RETURNING id, created_at INTO test_key_id, inserted_created_at;
    IF test_key_id IS NULL OR inserted_created_at IS NULL THEN
        RAISE EXCEPTION 'digital_keys identity or created_at default was not applied';
    END IF;

    UPDATE digital_keys
    SET order_item_id = test_order_item_id
    WHERE id = test_key_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'digital key could not be assigned to an order item';
    END IF;

    BEGIN
        INSERT INTO digital_keys (offer_id, key_code)
        VALUES (test_offer_id, test_key_code);
        RAISE EXCEPTION 'duplicate digital key code was accepted';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO digital_keys (offer_id, key_code)
        VALUES (-1, test_key_code || '-invalid-offer');
        RAISE EXCEPTION 'digital key with an unknown offer was accepted';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO digital_keys (offer_id, key_code, order_item_id)
        VALUES (test_offer_id, test_key_code || '-invalid-item', -1);
        RAISE EXCEPTION 'digital key with an unknown order item was accepted';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO digital_keys (offer_id, key_code)
        VALUES (test_offer_id, '   ');
        RAISE EXCEPTION 'blank digital key code was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;
END;
$$;

ROLLBACK;