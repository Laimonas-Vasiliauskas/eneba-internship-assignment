package products

type Product struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Slug        string  `json:"slug"`
	Description *string `json:"description"`
	ImageURL    *string `json:"image_url"`
	Platform    string  `json:"platform"`
	Region      string  `json:"region"`
	Category    string  `json:"category"`
	MinPrice    *int64  `json:"min_price"`
	Currency    *string `json:"currency"`
}
