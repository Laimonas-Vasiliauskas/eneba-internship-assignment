BEGIN;

SELECT pg_advisory_xact_lock(731402, 2);

INSERT INTO banners (title, description, image_url, link_url, is_active)
SELECT
    'Explore the Marketplace',
    'Find your next favorite game at a great price.',
    'https://example.com/images/game-marketplace-banner.jpg',
    'https://example.com/games',
    TRUE
WHERE NOT EXISTS (
    SELECT 1
    FROM banners
    WHERE title = 'Explore the Marketplace'
      AND description IS NOT DISTINCT FROM 'Find your next favorite game at a great price.'
      AND image_url = 'https://example.com/images/game-marketplace-banner.jpg'
      AND link_url = 'https://example.com/games'
      AND is_active = TRUE
);

COMMIT;