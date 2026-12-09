BEGIN;

DO $$
DECLARE
    test_user_id BIGINT;
    test_order_id BIGINT;
    test_offer_id BIGINT;
    inserted_id BIGINT;
    inserted_created_at TIMESTAMPTZ;
    item_count INTEGER;
BEGIN
    SELECT id INTO test_offer_id FROM offers ORDER BY id LIMIT 1;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'orders migration test requires an existing offer';
    END IF;

    INSERT INTO users (email, password_hash)
    VALUES ('orders-migration-test-' || txid_current() || '@example.invalid', 'test-hash')
    RETURNING id INTO test_user_id;

    INSERT INTO orders (user_id, status, total_price_minor, currency)
    VALUES (test_user_id, 'pending', 2500, 'EUR')
    RETURNING id, created_at INTO test_order_id, inserted_created_at;
    IF test_order_id IS NULL OR inserted_created_at IS NULL THEN
        RAISE EXCEPTION 'orders identity or created_at default was not applied';
    END IF;

    INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
    VALUES (test_order_id, test_offer_id, 2, 1250)
    RETURNING id INTO inserted_id;
    IF inserted_id IS NULL THEN
        RAISE EXCEPTION 'order_items identity was not applied';
    END IF;

    BEGIN
        INSERT INTO orders (user_id, status, total_price_minor, currency)
        VALUES (test_user_id, '', 0, 'EUR');
        RAISE EXCEPTION 'blank order status was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO orders (user_id, status, total_price_minor, currency)
        VALUES (test_user_id, 'pending', -1, 'EUR');
        RAISE EXCEPTION 'negative order total was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO orders (user_id, status, total_price_minor, currency)
        VALUES (test_user_id, 'pending', 0, 'eur');
        RAISE EXCEPTION 'invalid order currency was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO orders (user_id, status, total_price_minor, currency)
        VALUES (-1, 'pending', 0, 'EUR');
        RAISE EXCEPTION 'order with an unknown user was accepted';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
        VALUES (-1, test_offer_id, 1, 0);
        RAISE EXCEPTION 'item with an unknown order was accepted';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
        VALUES (test_order_id, -1, 1, 0);
        RAISE EXCEPTION 'item with an unknown offer was accepted';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
        VALUES (test_order_id, test_offer_id, 0, 0);
        RAISE EXCEPTION 'zero item quantity was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
        VALUES (test_order_id, test_offer_id, 1, -1);
        RAISE EXCEPTION 'negative item unit price was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    SELECT count(*) INTO item_count FROM order_items WHERE order_id = test_order_id;
    IF item_count <> 1 THEN
        RAISE EXCEPTION 'expected one valid order item before cascade test, got %', item_count;
    END IF;

    DELETE FROM orders WHERE id = test_order_id;
    SELECT count(*) INTO item_count FROM order_items WHERE order_id = test_order_id;
    IF item_count <> 0 THEN
        RAISE EXCEPTION 'deleting an order did not cascade to its items';
    END IF;
END;
$$;

ROLLBACK;