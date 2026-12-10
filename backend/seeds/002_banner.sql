BEGIN;

SELECT pg_advisory_xact_lock(731402, 2);

UPDATE banners
SET image_url = '',
    link_url = '/products'
WHERE title = 'Explore the Marketplace'
  AND description IS NOT DISTINCT FROM 'Find your next favorite game at a great price.'
  AND is_active = TRUE
  AND (image_url IS DISTINCT FROM '' OR link_url IS DISTINCT FROM '/products');

INSERT INTO banners (title, description, image_url, link_url, is_active)
SELECT
    'Explore the Marketplace',
    'Find your next favorite game at a great price.',
    '',
    '/products',
    TRUE
WHERE NOT EXISTS (
    SELECT 1
    FROM banners
    WHERE title = 'Explore the Marketplace'
      AND description IS NOT DISTINCT FROM 'Find your next favorite game at a great price.'
      AND is_active = TRUE
);

COMMIT;