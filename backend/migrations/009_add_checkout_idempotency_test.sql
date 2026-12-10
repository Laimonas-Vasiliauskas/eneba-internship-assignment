BEGIN;

DO $$
DECLARE
    first_user_id BIGINT;
    second_user_id BIGINT;
    test_key UUID := 'a1010101-0101-4010-8010-010101010101';
    other_key UUID := 'a1010101-0101-4010-8010-010101010102';
    valid_hash BYTEA := decode(repeat('00', 32), 'hex');
    keyed_order_count INTEGER;
BEGIN
    INSERT INTO users (email, password_hash)
    VALUES ('checkout-idempotency-' || txid_current() || '-first@example.invalid', 'test-hash')
    RETURNING id INTO first_user_id;

    INSERT INTO users (email, password_hash)
    VALUES ('checkout-idempotency-' || txid_current() || '-second@example.invalid', 'test-hash')
    RETURNING id INTO second_user_id;

    INSERT INTO orders (user_id, status, total_price_minor, currency, idempotency_key, idempotency_request_hash)
    VALUES (first_user_id, 'paid', 0, 'EUR', test_key, valid_hash);
    INSERT INTO orders (user_id, status, total_price_minor, currency, idempotency_key, idempotency_request_hash)
    VALUES (second_user_id, 'paid', 0, 'EUR', test_key, valid_hash);

    BEGIN
        INSERT INTO orders (user_id, status, total_price_minor, currency, idempotency_key, idempotency_request_hash)
        VALUES (first_user_id, 'paid', 0, 'EUR', test_key, valid_hash);
        RAISE EXCEPTION 'duplicate user/idempotency key was accepted';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO orders (user_id, status, total_price_minor, currency, idempotency_key)
        VALUES (first_user_id, 'paid', 0, 'EUR', other_key);
        RAISE EXCEPTION 'idempotency key without request hash was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO orders (user_id, status, total_price_minor, currency, idempotency_key, idempotency_request_hash)
        VALUES (first_user_id, 'paid', 0, 'EUR', other_key, decode(repeat('00', 31), 'hex'));
        RAISE EXCEPTION 'request hash with an invalid length was accepted';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    SELECT count(*) INTO keyed_order_count
    FROM orders
    WHERE user_id IN (first_user_id, second_user_id) AND idempotency_key = test_key;
    IF keyed_order_count <> 2 THEN
        RAISE EXCEPTION 'expected user-scoped keys to allow two users, found % orders', keyed_order_count;
    END IF;
END;
$$;

ROLLBACK;