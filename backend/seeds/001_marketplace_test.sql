DO $$
DECLARE
    product_count BIGINT;
    seller_count BIGINT;
    offer_count BIGINT;
BEGIN
    SELECT COUNT(*) INTO product_count
    FROM products
    WHERE slug LIKE 'seed-marketplace-%';

    SELECT COUNT(*) INTO seller_count
    FROM sellers
    WHERE name LIKE 'Seed Seller - %';

    SELECT COUNT(*) INTO offer_count
    FROM offers offer
    JOIN products product ON product.id = offer.product_id
    JOIN sellers seller ON seller.id = offer.seller_id
    WHERE product.slug LIKE 'seed-marketplace-%'
      AND seller.name LIKE 'Seed Seller - %';

    IF product_count <> 30 THEN
        RAISE EXCEPTION 'Expected 30 seeded products, found %', product_count;
    END IF;

    IF seller_count <> 5 THEN
        RAISE EXCEPTION 'Expected 5 seeded sellers, found %', seller_count;
    END IF;

    IF offer_count <> 150 THEN
        RAISE EXCEPTION 'Expected 150 seeded offers, found %', offer_count;
    END IF;

    IF EXISTS (
        SELECT 1
        FROM products
        WHERE slug LIKE 'seed-marketplace-%'
          AND image_url IS DISTINCT FROM '/images/products/' || slug || '.jpg'
    ) THEN
        RAISE EXCEPTION 'Every seeded product must use its local slug-based image path';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM products product
        WHERE product.slug LIKE 'seed-marketplace-%'
          AND (
              SELECT COUNT(*)
              FROM offers offer
              JOIN sellers seller ON seller.id = offer.seller_id
              WHERE offer.product_id = product.id
                AND seller.name LIKE 'Seed Seller - %'
          ) <> 5
    ) THEN
        RAISE EXCEPTION 'Every seeded product must have an offer from each seed seller';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM offers offer
        JOIN products product ON product.id = offer.product_id
        JOIN sellers seller ON seller.id = offer.seller_id
        WHERE product.slug LIKE 'seed-marketplace-%'
          AND seller.name LIKE 'Seed Seller - %'
          AND (offer.currency <> 'EUR' OR offer.price_minor <= 0)
    ) THEN
        RAISE EXCEPTION 'Seed offers must have positive prices in EUR';
    END IF;

    IF (SELECT COUNT(DISTINCT category) FROM products WHERE slug LIKE 'seed-marketplace-%') < 5
       OR (SELECT COUNT(DISTINCT platform) FROM products WHERE slug LIKE 'seed-marketplace-%') < 4
       OR (SELECT COUNT(DISTINCT region) FROM products WHERE slug LIKE 'seed-marketplace-%') < 3 THEN
        RAISE EXCEPTION 'Seed products do not have enough category, platform, or region variety';
    END IF;

    IF (SELECT COUNT(*) FROM products WHERE name LIKE 'Elden Ring%') < 2
       OR (SELECT COUNT(*) FROM products WHERE name LIKE 'Cyberpunk 2077%') < 2 THEN
        RAISE EXCEPTION 'Expected similar product names for search testing';
    END IF;
END;
$$;