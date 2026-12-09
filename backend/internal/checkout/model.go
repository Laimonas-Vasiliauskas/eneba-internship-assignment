package checkout

const (
	maxCheckoutRequestBodyBytes  = 16 << 10
	maxDistinctOffersPerCheckout = 20
	maxQuantityPerOffer          = 10
)

type ItemRequest struct {
	OfferID  int64 `json:"offer_id"`
	Quantity int32 `json:"quantity"`
}

type PurchasedItem struct {
	OfferID        int64    `json:"offer_id"`
	Quantity       int32    `json:"quantity"`
	UnitPriceMinor int64    `json:"unit_price_minor"`
	Keys           []string `json:"keys"`
}

type Order struct {
	ID              int64           `json:"order_id"`
	TotalPriceMinor int64           `json:"total_price_minor"`
	Currency        string          `json:"currency"`
	Items           []PurchasedItem `json:"items"`
}
