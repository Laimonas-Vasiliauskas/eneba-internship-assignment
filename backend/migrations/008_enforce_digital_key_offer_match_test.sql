BEGIN;

DO $$
DECLARE
    test_user_id BIGINT;
    test_order_id BIGINT;
    matching_offer_id BIGINT;
    mismatching_offer_id BIGINT;
    test_order_item_id BIGINT;
    matching_key_code TEXT := 'digital-key-offer-match-' || txid_current() || '-matching';
    mismatching_key_code TEXT := 'digital-key-offer-match-' || txid_current() || '-mismatching';
    assigned_order_item_id BIGINT;
BEGIN
    SELECT id INTO matching_offer_id FROM offers ORDER BY id LIMIT 1;
    SELECT id INTO mismatching_offer_id
    FROM offers
    WHERE id <> matching_offer_id
    ORDER BY id
    LIMIT 1;
    IF matching_offer_id IS NULL OR mismatching_offer_id IS NULL THEN
        RAISE EXCEPTION 'digital key offer-match test requires at least two offers';
    END IF;

    INSERT INTO users (email, password_hash)
    VALUES ('digital-key-offer-match-' || txid_current() || '@example.invalid', 'test-hash')
    RETURNING id INTO test_user_id;

    INSERT INTO orders (user_id, status, total_price_minor, currency)
    VALUES (test_user_id, 'paid', 0, 'EUR')
    RETURNING id INTO test_order_id;

    INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
    VALUES (test_order_id, matching_offer_id, 1, 0)
    RETURNING id INTO test_order_item_id;

    INSERT INTO digital_keys (offer_id, key_code)
    VALUES (matching_offer_id, matching_key_code);
    UPDATE digital_keys
    SET order_item_id = test_order_item_id
    WHERE key_code = matching_key_code;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'matching digital key could not be assigned';
    END IF;

    INSERT INTO digital_keys (offer_id, key_code)
    VALUES (mismatching_offer_id, mismatching_key_code);
    BEGIN
        UPDATE digital_keys
        SET order_item_id = test_order_item_id
        WHERE key_code = mismatching_key_code;
        RAISE EXCEPTION 'digital key assigned to an order item for another offer';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    SELECT order_item_id INTO assigned_order_item_id
    FROM digital_keys
    WHERE key_code = mismatching_key_code;
    IF assigned_order_item_id IS NOT NULL THEN
        RAISE EXCEPTION 'mismatched digital key assignment was not rolled back';
    END IF;
END;
$$;

ROLLBACK;