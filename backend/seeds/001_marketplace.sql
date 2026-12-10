BEGIN;

SELECT pg_advisory_xact_lock(731402, 1);

CREATE TEMPORARY TABLE seed_marketplace_products (
    seed_order INTEGER PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    category TEXT NOT NULL,
    platform TEXT NOT NULL,
    region TEXT NOT NULL,
    base_price_minor BIGINT NOT NULL
) ON COMMIT DROP;

CREATE TEMPORARY TABLE seed_marketplace_sellers (
    seed_order INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
) ON COMMIT DROP;

INSERT INTO seed_marketplace_sellers (seed_order, name) VALUES
    (1, 'Seed Seller - Northstar Games'),
    (2, 'Seed Seller - Ember Market'),
    (3, 'Seed Seller - Pixel Harbor'),
    (4, 'Seed Seller - Orion Keys'),
    (5, 'Seed Seller - Maple Loot');

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM sellers
        JOIN seed_marketplace_sellers USING (name)
        GROUP BY sellers.name
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'Marketplace seed seller names must not match multiple existing sellers';
    END IF;
END;
$$;

INSERT INTO sellers (name)
SELECT seed.name
FROM seed_marketplace_sellers seed
WHERE NOT EXISTS (
    SELECT 1 FROM sellers existing WHERE existing.name = seed.name
);

INSERT INTO seed_marketplace_products (
    seed_order, slug, name, description, category, platform, region, base_price_minor
) VALUES
    (1, 'seed-marketplace-elden-ring', 'Elden Ring', 'Explore the Lands Between in this open-world action RPG.', 'RPG', 'PC', 'Global', 4999),
    (2, 'seed-marketplace-elden-ring-shadow-lands-between', 'Elden Ring: Shadow of the Erdtree Edition', 'Includes the base game and its major expansion.', 'RPG', 'PlayStation 5', 'Europe', 6999),
    (3, 'seed-marketplace-elden-ring-shadow-dlc', 'Elden Ring: Shadow of the Erdtree', 'A large expansion set in the Land of Shadow.', 'DLC', 'Xbox Series X|S', 'North America', 3499),
    (4, 'seed-marketplace-baldurs-gate-3', 'Baldur’s Gate 3', 'Build a party and shape a story in a fantasy role-playing game.', 'RPG', 'PC', 'Global', 5999),
    (5, 'seed-marketplace-cyberpunk-2077', 'Cyberpunk 2077', 'Explore Night City in a futuristic open-world RPG.', 'RPG', 'PC', 'Europe', 2999),
    (6, 'seed-marketplace-cyberpunk-2077-ultimate', 'Cyberpunk 2077: Ultimate Edition', 'A complete Night City edition with the Phantom Liberty expansion.', 'RPG', 'PlayStation 5', 'Europe', 4499),
    (7, 'seed-marketplace-cyberpunk-2077-phantom-liberty', 'Cyberpunk 2077: Phantom Liberty', 'A spy-thriller expansion for Cyberpunk 2077.', 'DLC', 'Xbox Series X|S', 'Global', 2499),
    (8, 'seed-marketplace-witcher-3-complete', 'The Witcher 3: Wild Hunt Complete Edition', 'The complete monster-hunting adventure with expansions.', 'RPG', 'PC', 'Global', 3999),
    (9, 'seed-marketplace-witcher-3-next-gen', 'The Witcher 3: Wild Hunt', 'Play as Geralt of Rivia in a story-rich fantasy world.', 'RPG', 'PlayStation 5', 'North America', 2799),
    (10, 'seed-marketplace-witcher-2-enhanced', 'The Witcher 2: Assassins of Kings Enhanced Edition', 'A branching fantasy role-playing adventure.', 'RPG', 'PC', 'Europe', 999),
    (11, 'seed-marketplace-red-dead-redemption-2', 'Red Dead Redemption 2', 'A western adventure across a vast frontier.', 'Action', 'PC', 'Global', 2999),
    (12, 'seed-marketplace-red-dead-redemption-2-ultimate', 'Red Dead Redemption 2 Ultimate Edition', 'The western adventure with additional online bonuses.', 'Action', 'Xbox Series X|S', 'Europe', 4999),
    (13, 'seed-marketplace-grand-theft-auto-v', 'Grand Theft Auto V', 'Explore Los Santos in a sprawling open-world action game.', 'Action', 'PC', 'Global', 1499),
    (14, 'seed-marketplace-grand-theft-auto-v-premium', 'Grand Theft Auto V Premium Edition', 'Includes the full game and a starter pack for its online mode.', 'Action', 'PlayStation 5', 'Europe', 2499),
    (15, 'seed-marketplace-forza-horizon-5', 'Forza Horizon 5', 'Race across a changing open-world landscape in Mexico.', 'Racing', 'Xbox Series X|S', 'Global', 3999),
    (16, 'seed-marketplace-forza-horizon-5-premium', 'Forza Horizon 5 Premium Edition', 'The open-world racer with premium add-ons.', 'Racing', 'PC', 'Europe', 6999),
    (17, 'seed-marketplace-forza-motorsport', 'Forza Motorsport', 'Compete on detailed circuits in a modern motorsport series.', 'Racing', 'PC', 'North America', 5999),
    (18, 'seed-marketplace-minecraft-java-bedrock', 'Minecraft Java & Bedrock Edition', 'Build, explore, and survive in a block-based sandbox.', 'Adventure', 'PC', 'Global', 2999),
    (19, 'seed-marketplace-minecraft-dungeons-ultimate', 'Minecraft Dungeons Ultimate Edition', 'Explore dungeons in an action-adventure set in the Minecraft universe.', 'Adventure', 'Xbox Series X|S', 'Europe', 1999),
    (20, 'seed-marketplace-stardew-valley', 'Stardew Valley', 'Restore a farm and build a life in a welcoming valley.', 'Simulation', 'Nintendo Switch', 'Global', 1399),
    (21, 'seed-marketplace-hades', 'Hades', 'Battle through the Underworld in a fast-paced rogue-like.', 'Action', 'PC', 'Europe', 1699),
    (22, 'seed-marketplace-hades-2-early-access', 'Hades II', 'Fight beyond the Underworld in this myth-inspired sequel.', 'Action', 'PC', 'Global', 2899),
    (23, 'seed-marketplace-hollow-knight', 'Hollow Knight', 'Explore a hand-drawn kingdom in a challenging action adventure.', 'Adventure', 'PC', 'Global', 1499),
    (24, 'seed-marketplace-hollow-knight-silksong', 'Hollow Knight: Silksong', 'A new journey through a haunted kingdom.', 'Adventure', 'Nintendo Switch', 'Europe', 3999),
    (25, 'seed-marketplace-last-of-us-part-1', 'The Last of Us Part I', 'A reimagined story of survival in a post-apocalyptic world.', 'Action', 'PlayStation 5', 'Europe', 4999),
    (26, 'seed-marketplace-last-of-us-part-2-remastered', 'The Last of Us Part II Remastered', 'A survival drama about the consequences of revenge.', 'Action', 'PlayStation 5', 'North America', 4999),
    (27, 'seed-marketplace-god-of-war-ragnarok', 'God of War Ragnarök', 'Journey through the Nine Realms in a mythic action adventure.', 'Action', 'PlayStation 5', 'Europe', 5999),
    (28, 'seed-marketplace-god-of-war-2018', 'God of War', 'A father and son travel through a world of Norse mythology.', 'Action', 'PC', 'Global', 3999),
    (29, 'seed-marketplace-persona-5-royal', 'Persona 5 Royal', 'Balance school life with supernatural dungeon exploration.', 'RPG', 'Nintendo Switch', 'Europe', 3999),
    (30, 'seed-marketplace-final-fantasy-vii-rebirth', 'Final Fantasy VII Rebirth', 'A party sets out across a wide fantasy world.', 'RPG', 'PlayStation 5', 'Global', 6999);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM seed_marketplace_products seed
        JOIN products existing ON existing.slug = seed.slug
        WHERE ROW(existing.name, existing.description, existing.category, existing.platform, existing.region)
            IS DISTINCT FROM ROW(seed.name, seed.description, seed.category, seed.platform, seed.region)
    ) THEN
        RAISE EXCEPTION 'A marketplace seed product slug already exists with different product details';
    END IF;
END;
$$;

INSERT INTO products (slug, name, description, category, platform, region, image_url)
SELECT slug, name, description, category, platform, region,
       '/images/products/' || slug || '.jpg'
FROM seed_marketplace_products
ON CONFLICT (slug) DO NOTHING;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM offers offer
        JOIN products product ON product.id = offer.product_id
        JOIN seed_marketplace_products seed_product ON seed_product.slug = product.slug
        JOIN sellers seller ON seller.id = offer.seller_id
        JOIN seed_marketplace_sellers seed_seller ON seed_seller.name = seller.name
        WHERE offer.currency <> 'EUR'
    ) THEN
        RAISE EXCEPTION 'Existing marketplace seed offers must use EUR';
    END IF;
END;
$$;

INSERT INTO offers (product_id, seller_id, price_minor, currency)
SELECT product.id,
       seller.id,
       seed_product.base_price_minor
           + ((seed_product.seed_order * seed_seller.seed_order * 37) % 701)
           - (seed_seller.seed_order * 60),
       'EUR'
FROM seed_marketplace_products seed_product
JOIN products product ON product.slug = seed_product.slug
CROSS JOIN seed_marketplace_sellers seed_seller
JOIN sellers seller ON seller.name = seed_seller.name
ON CONFLICT (product_id, seller_id) DO NOTHING;

COMMIT;