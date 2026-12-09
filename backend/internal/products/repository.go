package products

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetAll(
	ctx context.Context,
	platform string,
	region string,
	minPrice int64,
	maxPrice *int64,
	sort string,
	search string,
) ([]Product, error) {
	orderBy := "p.id"

	switch sort {
	case "price_asc":
		orderBy = "MIN(o.price_minor) ASC NULLS LAST"
	case "price_desc":
		orderBy = "MIN(o.price_minor) DESC NULLS LAST"
	case "name_asc":
		orderBy = "p.name ASC"
	}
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
            WHERE ($1 = '' OR p.platform = $1)
            AND ($2 = '' OR p.region = $2)
            AND (
                $5 = ''
                OR p.name ILIKE '%' || $5 || '%'
                OR word_similarity($5, p.name) >= 0.4
            )
        GROUP BY p.id
        HAVING ($3 = 0 OR MIN(o.price_minor) >= $3)
           AND ($4::BIGINT IS NULL OR MIN(o.price_minor) <= $4)
        ORDER BY ` + orderBy

	rows, err := r.db.Query(
		ctx, query, platform, region, minPrice, maxPrice, search,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]Product, 0)

	for rows.Next() {
		var product Product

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

		products = append(products, product)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return products, nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (Product, error) {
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
        WHERE p.id = $1
        GROUP BY p.id
    `

	var product Product

	err := r.db.QueryRow(ctx, query, id).Scan(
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
		return Product{}, err
	}

	return product, nil
}

func (r *Repository) GetOffers(
	ctx context.Context,
	productID int64,
) ([]Offer, error) {
	query := `
        SELECT o.id, o.product_id, o.seller_id,
               s.name, o.price_minor, o.currency,
               (
                   SELECT COUNT(*)
                   FROM digital_keys dk
                   WHERE dk.offer_id = o.id AND dk.order_item_id IS NULL
               )
        FROM offers o
        JOIN sellers s ON o.seller_id = s.id
        WHERE o.product_id = $1
        ORDER BY o.price_minor ASC
    `

	rows, err := r.db.Query(ctx, query, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	offers := make([]Offer, 0)

	for rows.Next() {
		var offer Offer

		err := rows.Scan(
			&offer.ID,
			&offer.ProductID,
			&offer.SellerID,
			&offer.SellerName,
			&offer.Price,
			&offer.Currency,
			&offer.AvailableStock,
		)
		if err != nil {
			return nil, err
		}

		offers = append(offers, offer)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return offers, nil
}
