package orders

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

func (r *Repository) ListByUser(ctx context.Context, userID int64) ([]Order, error) {
	rows, err := r.db.Query(ctx, `
		SELECT o.id, o.status, o.total_price_minor, o.currency, o.created_at,
		       p.id, p.name, s.name, oi.quantity, oi.unit_price_minor,
		       ARRAY(
		           SELECT dk.key_code
		           FROM digital_keys dk
		           WHERE dk.order_item_id = oi.id
		           ORDER BY dk.id
		       )
		FROM orders o
		JOIN order_items oi ON oi.order_id = o.id
		JOIN offers f ON f.id = oi.offer_id
		JOIN products p ON p.id = f.product_id
		JOIN sellers s ON s.id = f.seller_id
		WHERE o.user_id = $1
		ORDER BY o.created_at DESC, o.id DESC, oi.id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := make([]Order, 0)
	for rows.Next() {
		var order Order
		var item Item
		if err := rows.Scan(
			&order.ID,
			&order.Status,
			&order.TotalPriceMinor,
			&order.Currency,
			&order.CreatedAt,
			&item.ProductID,
			&item.ProductName,
			&item.SellerName,
			&item.Quantity,
			&item.UnitPriceMinor,
			&item.Keys,
		); err != nil {
			return nil, err
		}
		if item.Keys == nil {
			item.Keys = []string{}
		}

		if len(orders) == 0 || orders[len(orders)-1].ID != order.ID {
			order.Items = make([]Item, 0, 1)
			orders = append(orders, order)
		}
		orders[len(orders)-1].Items = append(orders[len(orders)-1].Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return orders, nil
}
