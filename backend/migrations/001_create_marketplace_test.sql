BEGIN;

DO $$
DECLARE
    test_product_id BIGINT;
    test_seller_one_id BIGINT;
    test_seller_two_id BIGINT;
    test_offer_id BIGINT;
BEGIN
    INSERT INTO products (slug, name, category, platform, region)
    VALUES ('migration-test-product', 'Migration test product', 'games', 'PC', 'global')
    RETURNING id INTO test_product_id;

    INSERT INTO sellers (name)
    VALUES ('Migration test seller one')
    RETURNING id INTO test_seller_one_id;

    INSERT INTO sellers (name)
    VALUES ('Migration test seller two')
    RETURNING id INTO test_seller_two_id;

    INSERT INTO offers (product_id, seller_id, price_minor, currency)
    VALUES (test_product_id, test_seller_one_id, 1999, 'EUR')
    RETURNING id INTO test_offer_id;

    INSERT INTO offers (product_id, seller_id, price_minor, currency)
    VALUES (test_product_id, test_seller_two_id, 2099, 'EUR');

    IF NOT EXISTS (
        SELECT 1 FROM products
        WHERE id = test_product_id AND created_at IS NOT NULL
    ) OR NOT EXISTS (
        SELECT 1 FROM sellers
        WHERE id = test_seller_one_id AND created_at IS NOT NULL
    ) OR NOT EXISTS (
        SELECT 1 FROM offers
        WHERE id = test_offer_id AND created_at IS NOT NULL AND updated_at IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'timestamp defaults were not applied';
    END IF;

    UPDATE offers
    SET updated_at = TIMESTAMPTZ '2000-01-01 00:00:00+00'
    WHERE id = test_offer_id;

    IF NOT EXISTS (
        SELECT 1 FROM offers
        WHERE id = test_offer_id AND updated_at = transaction_timestamp()
    ) THEN
        RAISE EXCEPTION 'offers updated_at trigger did not set the timestamp';
    END IF;

    BEGIN
        INSERT INTO products (slug, name, category, platform, region)
        VALUES ('migration-test-product', 'Duplicate slug', 'games', 'PC', 'global');
        RAISE EXCEPTION 'expected duplicate product slug to be rejected';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO offers (product_id, seller_id, price_minor, currency)
        VALUES (test_product_id, test_seller_one_id, 2999, 'EUR');
        RAISE EXCEPTION 'expected duplicate product/seller offer to be rejected';
    EXCEPTION WHEN unique_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO offers (product_id, seller_id, price_minor, currency)
        VALUES (-1, test_seller_one_id, 100, 'EUR');
        RAISE EXCEPTION 'expected invalid product foreign key to be rejected';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO offers (product_id, seller_id, price_minor, currency)
        VALUES (test_product_id, -1, 100, 'EUR');
        RAISE EXCEPTION 'expected invalid seller foreign key to be rejected';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO offers (product_id, seller_id, price_minor, currency)
        VALUES (test_product_id, test_seller_one_id, -1, 'EUR');
        RAISE EXCEPTION 'expected negative offer price to be rejected';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        INSERT INTO offers (product_id, seller_id, price_minor, currency)
        VALUES (test_product_id, test_seller_one_id, 100, 'eur');
        RAISE EXCEPTION 'expected invalid offer currency to be rejected';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;

    BEGIN
        DELETE FROM products WHERE id = test_product_id;
        RAISE EXCEPTION 'expected referenced product deletion to be rejected';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;

    BEGIN
        DELETE FROM sellers WHERE id = test_seller_one_id;
        RAISE EXCEPTION 'expected referenced seller deletion to be rejected';
    EXCEPTION WHEN foreign_key_violation THEN
        NULL;
    END;
END;
$$;

ROLLBACK;