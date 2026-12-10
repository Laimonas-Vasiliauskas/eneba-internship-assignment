package checkout

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidItems          = errors.New("invalid checkout items")
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
	ErrIdempotencyKeyReuse   = errors.New("idempotency key reused with different checkout contents")
	ErrOfferNotFound         = errors.New("offer not found")
	ErrOfferNotEUR           = errors.New("offer is not priced in EUR")
	ErrInsufficientStock     = errors.New("insufficient stock")
	ErrPriceOverflow         = errors.New("checkout total is too large")
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Checkout(ctx context.Context, userID int64, idempotencyKey string, requestedItems []ItemRequest) (Order, bool, error) {
	if userID <= 0 || len(requestedItems) == 0 || len(requestedItems) > maxDistinctOffersPerCheckout {
		return Order{}, false, ErrInvalidItems
	}
	if !validIdempotencyKey(idempotencyKey) {
		return Order{}, false, ErrInvalidIdempotencyKey
	}
	idempotencyKey = strings.ToLower(idempotencyKey)

	for _, item := range requestedItems {
		if item.OfferID <= 0 || item.Quantity <= 0 || item.Quantity > maxQuantityPerOffer {
			return Order{}, false, ErrInvalidItems
		}
	}

	items := append([]ItemRequest(nil), requestedItems...)
	sort.Slice(items, func(i, j int) bool { return items[i].OfferID < items[j].OfferID })
	offerIDs := make([]int64, len(items))
	for i, item := range items {
		if i > 0 && items[i-1].OfferID == item.OfferID {
			return Order{}, false, ErrInvalidItems
		}
		offerIDs[i] = item.OfferID
	}
	requestJSON, err := json.Marshal(items)
	if err != nil {
		return Order{}, false, err
	}
	requestHash := sha256.Sum256(requestJSON)

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Order{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtextextended($1, $2))
	`, idempotencyKey, userID); err != nil {
		return Order{}, false, err
	}
	var existingOrderID int64
	var existingRequestHash []byte
	err = tx.QueryRow(ctx, `
		SELECT id, idempotency_request_hash
		FROM orders
		WHERE user_id = $1 AND idempotency_key = $2
	`, userID, idempotencyKey).Scan(&existingOrderID, &existingRequestHash)
	if err == nil {
		if !bytes.Equal(existingRequestHash, requestHash[:]) {
			return Order{}, false, ErrIdempotencyKeyReuse
		}
		order, err := loadOrder(ctx, tx, existingOrderID)
		if err != nil {
			return Order{}, false, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Order{}, false, err
		}
		return order, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Order{}, false, err
	}

	rows, err := tx.Query(ctx, `
		SELECT id, price_minor, currency
		FROM offers
		WHERE id = ANY($1::bigint[])
		ORDER BY id
		FOR SHARE
	`, offerIDs)
	if err != nil {
		return Order{}, false, err
	}
	prices := make(map[int64]int64, len(items))
	for rows.Next() {
		var offerID, price int64
		var currency string
		if err := rows.Scan(&offerID, &price, &currency); err != nil {
			rows.Close()
			return Order{}, false, err
		}
		if currency != "EUR" {
			rows.Close()
			return Order{}, false, ErrOfferNotEUR
		}
		prices[offerID] = price
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Order{}, false, err
	}
	if len(prices) != len(items) {
		return Order{}, false, ErrOfferNotFound
	}

	reserved := make(map[int64][]reservedKey, len(items))
	total := int64(0)
	for _, item := range items {
		price := prices[item.OfferID]
		if price < 0 || price > (math.MaxInt64-total)/int64(item.Quantity) {
			return Order{}, false, ErrPriceOverflow
		}
		total += price * int64(item.Quantity)

		keyRows, err := tx.Query(ctx, `
			SELECT id, key_code
			FROM digital_keys
			WHERE offer_id = $1
			  AND order_item_id IS NULL
			  AND key_code LIKE 'FAKE-KEY-%'
			ORDER BY id
			LIMIT $2
			FOR UPDATE
		`, item.OfferID, item.Quantity)
		if err != nil {
			return Order{}, false, err
		}
		keys := make([]reservedKey, 0, item.Quantity)
		for keyRows.Next() {
			var key reservedKey
			if err := keyRows.Scan(&key.ID, &key.Code); err != nil {
				keyRows.Close()
				return Order{}, false, err
			}
			keys = append(keys, key)
		}
		keyRows.Close()
		if err := keyRows.Err(); err != nil {
			return Order{}, false, err
		}
		if len(keys) != int(item.Quantity) {
			return Order{}, false, ErrInsufficientStock
		}
		reserved[item.OfferID] = keys
	}

	var orderID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (user_id, status, total_price_minor, currency, idempotency_key, idempotency_request_hash)
		VALUES ($1, 'paid', $2, 'EUR', $3, $4)
		RETURNING id
	`, userID, total, idempotencyKey, requestHash[:]).Scan(&orderID)
	if err != nil {
		return Order{}, false, err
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
			return Order{}, false, err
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
			return Order{}, false, err
		}
		if commandTag.RowsAffected() != int64(item.Quantity) {
			return Order{}, false, ErrInsufficientStock
		}

		order.Items = append(order.Items, PurchasedItem{
			OfferID:        item.OfferID,
			Quantity:       item.Quantity,
			UnitPriceMinor: price,
			Keys:           purchasedKeys,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return Order{}, false, err
	}
	return order, false, nil
}

func loadOrder(ctx context.Context, tx pgx.Tx, orderID int64) (Order, error) {
	var order Order
	if err := tx.QueryRow(ctx, `
		SELECT id, total_price_minor, currency
		FROM orders
		WHERE id = $1
	`, orderID).Scan(&order.ID, &order.TotalPriceMinor, &order.Currency); err != nil {
		return Order{}, err
	}
	order.Items = make([]PurchasedItem, 0)
	rows, err := tx.Query(ctx, `
		SELECT order_items.id, order_items.offer_id, order_items.quantity,
		       order_items.unit_price_minor, COALESCE(digital_keys.key_code, '')
		FROM order_items
	LEFT JOIN digital_keys ON digital_keys.order_item_id = order_items.id
		WHERE order_items.order_id = $1
		ORDER BY order_items.id, digital_keys.id
	`, orderID)
	if err != nil {
		return Order{}, err
	}
	defer rows.Close()
	var currentItemID int64
	for rows.Next() {
		var itemID, offerID int64
		var quantity int32
		var unitPrice int64
		var keyCode string
		if err := rows.Scan(&itemID, &offerID, &quantity, &unitPrice, &keyCode); err != nil {
			return Order{}, err
		}
		if len(order.Items) == 0 || itemID != currentItemID {
			order.Items = append(order.Items, PurchasedItem{
				OfferID:        offerID,
				Quantity:       quantity,
				UnitPriceMinor: unitPrice,
				Keys:           make([]string, 0, quantity),
			})
			currentItemID = itemID
		}
		if keyCode != "" {
			lastItem := len(order.Items) - 1
			order.Items[lastItem].Keys = append(order.Items[lastItem].Keys, keyCode)
		}
	}
	if err := rows.Err(); err != nil {
		return Order{}, err
	}
	return order, nil
}

type reservedKey struct {
	ID   int64
	Code string
}
