BEGIN;

SELECT pg_advisory_xact_lock(731402, 3);

CREATE TEMPORARY TABLE seed_best_seller_slugs (
    slug TEXT PRIMARY KEY
) ON COMMIT DROP;

INSERT INTO seed_best_seller_slugs (slug) VALUES
    ('seed-marketplace-elden-ring'),
    ('seed-marketplace-baldurs-gate-3'),
    ('seed-marketplace-cyberpunk-2077'),
    ('seed-marketplace-witcher-3-complete'),
    ('seed-marketplace-red-dead-redemption-2'),
    ('seed-marketplace-grand-theft-auto-v'),
    ('seed-marketplace-minecraft-java-bedrock'),
    ('seed-marketplace-hades');

DO $$
BEGIN
    IF (
        SELECT COUNT(*)
        FROM products
        JOIN seed_best_seller_slugs USING (slug)
    ) <> 8 THEN
        RAISE EXCEPTION 'Best-seller seed requires all eight selected products to exist';
    END IF;
END;
$$;

UPDATE products
SET is_best_seller = TRUE
FROM seed_best_seller_slugs
WHERE products.slug = seed_best_seller_slugs.slug;

COMMIT;