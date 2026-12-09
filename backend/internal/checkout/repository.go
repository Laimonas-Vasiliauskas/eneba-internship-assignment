package checkout

import (
	"context"
	"errors"
	"math"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidItems      = errors.New("invalid checkout items")
	ErrOfferNotFound     = errors.New("offer not found")
	ErrOfferNotEUR       = errors.New("offer is not priced in EUR")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrPriceOverflow     = errors.New("checkout total is too large")
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Checkout(ctx context.Context, userID int64, requestedItems []ItemRequest) (Order, error) {
	if userID <= 0 || len(requestedItems) == 0 || len(requestedItems) > maxDistinctOffersPerCheckout {
		return Order{}, ErrInvalidItems
	}

	for _, item := range requestedItems {
		if item.OfferID <= 0 || item.Quantity <= 0 || item.Quantity > maxQuantityPerOffer {
			return Order{}, ErrInvalidItems
		}
	}

	items := append([]ItemRequest(nil), requestedItems...)
	sort.Slice(items, func(i, j int) bool { return items[i].OfferID < items[j].OfferID })
	offerIDs := make([]int64, len(items))
	for i, item := range items {
		if i > 0 && items[i-1].OfferID == item.OfferID {
			return Order{}, ErrInvalidItems
		}
		offerIDs[i] = item.OfferID
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT id, price_minor, currency
		FROM offers
		WHERE id = ANY($1::bigint[])
		ORDER BY id
		FOR SHARE
	`, offerIDs)
	if err != nil {
		return Order{}, err
	}
	prices := make(map[int64]int64, len(items))
	for rows.Next() {
		var offerID, price int64
		var currency string
		if err := rows.Scan(&offerID, &price, &currency); err != nil {
			rows.Close()
			return Order{}, err
		}
		if currency != "EUR" {
			rows.Close()
			return Order{}, ErrOfferNotEUR
		}
		prices[offerID] = price
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Order{}, err
	}
	if len(prices) != len(items) {
		return Order{}, ErrOfferNotFound
	}

	reserved := make(map[int64][]reservedKey, len(items))
	total := int64(0)
	for _, item := range items {
		price := prices[item.OfferID]
		if price < 0 || price > (math.MaxInt64-total)/int64(item.Quantity) {
			return Order{}, ErrPriceOverflow
		}
		total += price * int64(item.Quantity)

		keyRows, err := tx.Query(ctx, `
			SELECT id, key_code
			FROM digital_keys
			WHERE offer_id = $1 AND order_item_id IS NULL
			ORDER BY id
			LIMIT $2
			FOR UPDATE
		`, item.OfferID, item.Quantity)
		if err != nil {
			return Order{}, err
		}
		keys := make([]reservedKey, 0, item.Quantity)
		for keyRows.Next() {
			var key reservedKey
			if err := keyRows.Scan(&key.ID, &key.Code); err != nil {
				keyRows.Close()
				return Order{}, err
			}
			keys = append(keys, key)
		}
		keyRows.Close()
		if err := keyRows.Err(); err != nil {
			return Order{}, err
		}
		if len(keys) != int(item.Quantity) {
			return Order{}, ErrInsufficientStock
		}
		reserved[item.OfferID] = keys
	}

	var orderID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (user_id, status, total_price_minor, currency)
		VALUES ($1, 'paid', $2, 'EUR')
		RETURNING id
	`, userID, total).Scan(&orderID)
	if err != nil {
		return Order{}, err
	}

	order := Order{
		ID:              orderID,
		TotalPriceMinor: total,
		Currency:        "EUR",
		Items:           make([]PurchasedItem, 0, len(items)),
	}
	for _, item := range items {
		price := prices[item.OfferID]
		var orderItemID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
			VALUES ($1, $2, $3, $4)
			RETURNING id
		`, orderID, item.OfferID, item.Quantity, price).Scan(&orderItemID)
		if err != nil {
			return Order{}, err
		}

		keys := reserved[item.OfferID]
		keyIDs := make([]int64, len(keys))
		purchasedKeys := make([]string, len(keys))
		for i, key := range keys {
			keyIDs[i] = key.ID
			purchasedKeys[i] = key.Code
		}
		commandTag, err := tx.Exec(ctx, `
			UPDATE digital_keys
			SET order_item_id = $1
			WHERE id = ANY($2::bigint[]) AND order_item_id IS NULL
		`, orderItemID, keyIDs)
		if err != nil {
			return Order{}, err
		}
		if commandTag.RowsAffected() != int64(item.Quantity) {
			return Order{}, ErrInsufficientStock
		}

		order.Items = append(order.Items, PurchasedItem{
			OfferID:        item.OfferID,
			Quantity:       item.Quantity,
			UnitPriceMinor: price,
			Keys:           purchasedKeys,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	return order, nil
}

type reservedKey struct {
	ID   int64
	Code string
}
