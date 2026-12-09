package homepage

import (
	"context"

	"backend/internal/products"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetBanner(ctx context.Context) (Banner, error) {
	query := `
        SELECT id, title, description, image_url, link_url
        FROM banners
        WHERE is_active = true
        ORDER BY id
        LIMIT 1
    `

	var banner Banner

	err := r.db.QueryRow(ctx, query).Scan(
		&banner.ID,
		&banner.Title,
		&banner.Description,
		&banner.ImageURL,
		&banner.LinkURL,
	)

	if err != nil {
		return Banner{}, err
	}

	return banner, nil
}

func (r *Repository) GetBestSellers(ctx context.Context) ([]products.Product, error) {
	query := `
        SELECT p.id, p.name, p.slug, p.description,
               p.image_url, p.platform, p.region, p.category,
               MIN(o.price_minor), MIN(o.currency)
        FROM products p
        LEFT JOIN offers o ON p.id = o.product_id
            AND o.currency = 'EUR'
            AND EXISTS (
                SELECT 1
                FROM digital_keys dk
                WHERE dk.offer_id = o.id AND dk.order_item_id IS NULL
            )
        WHERE p.is_best_seller = TRUE
        GROUP BY p.id
        ORDER BY p.id
        LIMIT 8
    `

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bestSellers := make([]products.Product, 0)

	for rows.Next() {
		var product products.Product

		err := rows.Scan(
			&product.ID,
			&product.Name,
			&product.Slug,
			&product.Description,
			&product.ImageURL,
			&product.Platform,
			&product.Region,
			&product.Category,
			&product.MinPrice,
			&product.Currency,
		)
		if err != nil {
			return nil, err
		}

		bestSellers = append(bestSellers, product)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bestSellers, nil
}

func (r *Repository) GetDeals(ctx context.Context) ([]products.Product, error) {
	query := `
        SELECT p.id, p.name, p.slug, p.description,
               p.image_url, p.platform, p.region, p.category,
               MIN(o.price_minor), MIN(o.currency)
        FROM products p
        JOIN offers o ON p.id = o.product_id
            AND o.currency = 'EUR'
            AND EXISTS (
                SELECT 1
                FROM digital_keys dk
                WHERE dk.offer_id = o.id AND dk.order_item_id IS NULL
            )
        GROUP BY p.id
        ORDER BY MIN(o.price_minor), p.id
        LIMIT 8
    `

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	deals := make([]products.Product, 0)

	for rows.Next() {
		var product products.Product

		err := rows.Scan(
			&product.ID,
			&product.Name,
			&product.Slug,
			&product.Description,
			&product.ImageURL,
			&product.Platform,
			&product.Region,
			&product.Category,
			&product.MinPrice,
			&product.Currency,
		)
		if err != nil {
			return nil, err
		}

		deals = append(deals, product)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return deals, nil
}
