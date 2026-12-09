package orders

import "time"

type Item struct {
	ProductID      int64    `json:"product_id"`
	ProductName    string   `json:"product_name"`
	SellerName     string   `json:"seller_name"`
	Quantity       int32    `json:"quantity"`
	UnitPriceMinor int64    `json:"unit_price_minor"`
	Keys           []string `json:"keys"`
}

type Order struct {
	ID              int64     `json:"order_id"`
	Status          string    `json:"status"`
	TotalPriceMinor int64     `json:"total_price_minor"`
	Currency        string    `json:"currency"`
	CreatedAt       time.Time `json:"created_at"`
	Items           []Item    `json:"items"`
}
