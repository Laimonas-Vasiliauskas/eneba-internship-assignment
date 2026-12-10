BEGIN;

SELECT pg_advisory_xact_lock(731402, 1);

CREATE TEMPORARY TABLE seed_product_images (
    slug TEXT PRIMARY KEY,
    image_url TEXT NOT NULL
) ON COMMIT DROP;

INSERT INTO seed_product_images (slug, image_url)
SELECT slug, '/images/products/' || slug || '.jpg'
FROM (VALUES
    ('seed-marketplace-elden-ring'),
    ('seed-marketplace-elden-ring-shadow-lands-between'),
    ('seed-marketplace-elden-ring-shadow-dlc'),
    ('seed-marketplace-baldurs-gate-3'),
    ('seed-marketplace-cyberpunk-2077'),
    ('seed-marketplace-cyberpunk-2077-ultimate'),
    ('seed-marketplace-cyberpunk-2077-phantom-liberty'),
    ('seed-marketplace-witcher-3-complete'),
    ('seed-marketplace-witcher-3-next-gen'),
    ('seed-marketplace-witcher-2-enhanced'),
    ('seed-marketplace-red-dead-redemption-2'),
    ('seed-marketplace-red-dead-redemption-2-ultimate'),
    ('seed-marketplace-grand-theft-auto-v'),
    ('seed-marketplace-grand-theft-auto-v-premium'),
    ('seed-marketplace-forza-horizon-5'),
    ('seed-marketplace-forza-horizon-5-premium'),
    ('seed-marketplace-forza-motorsport'),
    ('seed-marketplace-minecraft-java-bedrock'),
    ('seed-marketplace-minecraft-dungeons-ultimate'),
    ('seed-marketplace-stardew-valley'),
    ('seed-marketplace-hades'),
    ('seed-marketplace-hades-2-early-access'),
    ('seed-marketplace-hollow-knight'),
    ('seed-marketplace-hollow-knight-silksong'),
    ('seed-marketplace-last-of-us-part-1'),
    ('seed-marketplace-last-of-us-part-2-remastered'),
    ('seed-marketplace-god-of-war-ragnarok'),
    ('seed-marketplace-god-of-war-2018'),
    ('seed-marketplace-persona-5-royal'),
    ('seed-marketplace-final-fantasy-vii-rebirth')
) AS products(slug);

DO $$
BEGIN
    IF (SELECT COUNT(*) FROM seed_product_images) <> 30 THEN
        RAISE EXCEPTION 'Expected 30 product image mappings';
    END IF;

    IF (
        SELECT COUNT(*)
        FROM products product
        JOIN seed_product_images expected USING (slug)
    ) <> 30 THEN
        RAISE EXCEPTION 'Expected all 30 marketplace products before applying image URLs';
    END IF;
END;
$$;

UPDATE products product
SET image_url = expected.image_url
FROM seed_product_images expected
WHERE product.slug = expected.slug
  AND product.image_url IS DISTINCT FROM expected.image_url;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM products product
        JOIN seed_product_images expected USING (slug)
        WHERE product.image_url IS DISTINCT FROM expected.image_url
    ) THEN
        RAISE EXCEPTION 'Marketplace product image URLs were not applied correctly';
    END IF;
END;
$$;

COMMIT;