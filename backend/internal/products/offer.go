package products

type Offer struct {
	ID             int64  `json:"id"`
	ProductID      int64  `json:"product_id"`
	SellerID       int64  `json:"seller_id"`
	SellerName     string `json:"seller_name"`
	Price          int64  `json:"price"`
	Currency       string `json:"currency"`
	AvailableStock int64  `json:"available_stock"`
}
