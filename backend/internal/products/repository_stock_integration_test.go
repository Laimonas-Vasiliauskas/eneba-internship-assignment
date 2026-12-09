package products_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"backend/internal/homepage"
	"backend/internal/products"
	"backend/internal/server"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestProductStockQueriesAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("PRODUCT_STOCK_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PRODUCT_STOCK_TEST_DATABASE_URL to run product stock integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	database, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("create PostgreSQL pool for product stock integration test")
	}
	defer database.Close()
	if err := database.Ping(ctx); err != nil {
		t.Fatal("connect to PostgreSQL for product stock integration test")
	}

	bestSellerIDs, err := disableExistingBestSellers(ctx, database)
	if err != nil {
		t.Fatalf("prepare best-seller fixtures: %v", err)
	}
	defer restoreBestSellers(t, database, bestSellerIDs)

	fixture := &productStockFixture{}
	defer cleanupProductStockFixture(t, database, fixture)
	if err := createProductStockFixture(ctx, database, fixture); err != nil {
		t.Fatalf("create product stock fixture: %v", err)
	}

	productRepository := products.NewRepository(database)
	allProducts, err := productRepository.GetAll(ctx, "", "", 0, nil, "", "")
	if err != nil {
		t.Fatalf("list products: %v", err)
	}

	productsByID := make(map[int64]products.Product, len(allProducts))
	for _, product := range allProducts {
		productsByID[product.ID] = product
	}
	if product, ok := productsByID[fixture.productIDs[0]]; !ok {
		t.Fatal("in-stock product is missing from product list")
	} else {
		assertProductMinimum(t, product, 1, "EUR")
	}
	if product, ok := productsByID[fixture.productIDs[1]]; !ok {
		t.Fatal("out-of-stock product is missing from product list")
	} else {
		assertNoProductMinimum(t, product)
	}
	if product, ok := productsByID[fixture.productIDs[2]]; !ok {
		t.Fatal("available product is missing from product list")
	} else {
		assertProductMinimum(t, product, 0, "EUR")
	}

	outOfStockProduct, err := productRepository.GetByID(ctx, fixture.productIDs[1])
	if err != nil {
		t.Fatalf("get out-of-stock product: %v", err)
	}
	assertNoProductMinimum(t, outOfStockProduct)

	handler := server.NewRouter(database, "product-stock-integration-secret", "http://localhost:5173")
	priceFilterRequest := httptest.NewRequest(http.MethodGet, "/api/products?max_price=0", nil).WithContext(ctx)
	priceFilterRecorder := httptest.NewRecorder()
	handler.ServeHTTP(priceFilterRecorder, priceFilterRequest)
	if priceFilterRecorder.Code != http.StatusOK {
		t.Fatalf("expected max_price=0 status %d, got %d: %s", http.StatusOK, priceFilterRecorder.Code, priceFilterRecorder.Body.String())
	}
	var zeroPriceProducts []products.Product
	if err := json.Unmarshal(priceFilterRecorder.Body.Bytes(), &zeroPriceProducts); err != nil {
		t.Fatalf("decode max_price=0 response: %v", err)
	}
	zeroPriceProductIDs := make(map[int64]struct{}, len(zeroPriceProducts))
	for _, product := range zeroPriceProducts {
		zeroPriceProductIDs[product.ID] = struct{}{}
	}
	if _, ok := zeroPriceProductIDs[fixture.productIDs[2]]; !ok {
		t.Error("product with a free in-stock offer is missing from zero-price results")
	}
	for _, productID := range fixture.productIDs[:2] {
		if _, ok := zeroPriceProductIDs[productID]; ok {
			t.Errorf("product %d with no free in-stock offer appeared in zero-price results", productID)
		}
	}

	invalidPriceFilterRequest := httptest.NewRequest(http.MethodGet, "/api/products?min_price=1&max_price=0", nil).WithContext(ctx)
	invalidPriceFilterRecorder := httptest.NewRecorder()
	handler.ServeHTTP(invalidPriceFilterRecorder, invalidPriceFilterRequest)
	if invalidPriceFilterRecorder.Code != http.StatusBadRequest {
		t.Errorf("expected contradictory price range status %d, got %d", http.StatusBadRequest, invalidPriceFilterRecorder.Code)
	}

	detailRequest := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/products/%d", fixture.productIDs[0]), nil).WithContext(ctx)
	detailRecorder := httptest.NewRecorder()
	handler.ServeHTTP(detailRecorder, detailRequest)
	if detailRecorder.Code != http.StatusOK {
		t.Fatalf("expected product details endpoint status %d, got %d: %s", http.StatusOK, detailRecorder.Code, detailRecorder.Body.String())
	}
	var detail products.Product
	if err := json.Unmarshal(detailRecorder.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode product details response: %v", err)
	}
	if detail.ID != fixture.productIDs[0] {
		t.Errorf("product details ID = %d, want %d", detail.ID, fixture.productIDs[0])
	}
	assertProductMinimum(t, detail, 1, "EUR")

	request := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/products/%d/offers", fixture.productIDs[0]), nil).WithContext(ctx)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected offers endpoint status %d, got %d: %s", http.StatusOK, recorder.Code, recorder.Body.String())
	}
	var offers []products.Offer
	if err := json.Unmarshal(recorder.Body.Bytes(), &offers); err != nil {
		t.Fatalf("decode offers response: %v", err)
	}
	stockByOfferID := make(map[int64]int64, len(offers))
	for _, offer := range offers {
		stockByOfferID[offer.ID] = offer.AvailableStock
	}
	for _, expected := range []struct {
		offerID int64
		stock   int64
	}{
		{fixture.offerIDs[0], 0},
		{fixture.offerIDs[1], 2},
		{fixture.offerIDs[2], 1},
	} {
		if stockByOfferID[expected.offerID] != expected.stock {
			t.Errorf("offer %d available stock = %d, want %d", expected.offerID, stockByOfferID[expected.offerID], expected.stock)
		}
	}

	bestSellers, err := homepage.NewRepository(database).GetBestSellers(ctx)
	if err != nil {
		t.Fatalf("list best sellers: %v", err)
	}
	if len(bestSellers) != 2 || bestSellers[0].ID != fixture.productIDs[0] || bestSellers[1].ID != fixture.productIDs[1] {
		t.Fatalf("unexpected best sellers: %+v", bestSellers)
	}
	assertProductMinimum(t, bestSellers[0], 1, "EUR")
	assertNoProductMinimum(t, bestSellers[1])

	deals, err := homepage.NewRepository(database).GetDeals(ctx)
	if err != nil {
		t.Fatalf("list deals: %v", err)
	}
	dealPositions := make(map[int64]int, len(deals))
	for index, deal := range deals {
		dealPositions[deal.ID] = index
	}
	if _, ok := dealPositions[fixture.productIDs[1]]; ok {
		t.Fatal("out-of-stock product appeared in deals")
	}
	if _, ok := dealPositions[fixture.productIDs[2]]; !ok {
		t.Fatal("in-stock product is missing from deals")
	}
	if _, ok := dealPositions[fixture.productIDs[0]]; !ok {
		t.Fatal("product with a cheaper out-of-stock offer is missing from deals")
	}
	if dealPositions[fixture.productIDs[2]] >= dealPositions[fixture.productIDs[0]] {
		t.Fatal("deals are not ordered by the lowest available EUR offer")
	}
	assertProductMinimum(t, deals[dealPositions[fixture.productIDs[2]]], 0, "EUR")
	assertProductMinimum(t, deals[dealPositions[fixture.productIDs[0]]], 1, "EUR")
}

func assertProductMinimum(t *testing.T, product products.Product, price int64, currency string) {
	t.Helper()
	if product.MinPrice == nil || *product.MinPrice != price || product.Currency == nil || *product.Currency != currency {
		t.Errorf("product %d minimum = (%v, %v), want (%d, %s)", product.ID, product.MinPrice, product.Currency, price, currency)
	}
}

func assertNoProductMinimum(t *testing.T, product products.Product) {
	t.Helper()
	if product.MinPrice != nil || product.Currency != nil {
		t.Errorf("out-of-stock product %d minimum = (%v, %v), want null values", product.ID, product.MinPrice, product.Currency)
	}
}

type productStockFixture struct {
	nonce      string
	userID     int64
	orderID    int64
	sellerIDs  []int64
	productIDs []int64
	offerIDs   []int64
}

func createProductStockFixture(ctx context.Context, database *pgxpool.Pool, fixture *productStockFixture) error {
	var nonceBytes [12]byte
	if _, err := rand.Read(nonceBytes[:]); err != nil {
		return err
	}
	fixture.nonce = hex.EncodeToString(nonceBytes[:])

	if err := database.QueryRow(ctx, `
		INSERT INTO users (email, password_hash)
		VALUES ($1, 'product-stock-integration-test')
		RETURNING id
	`, "product-stock-integration-"+fixture.nonce+"@example.invalid").Scan(&fixture.userID); err != nil {
		return err
	}
	if err := database.QueryRow(ctx, `
		INSERT INTO orders (user_id, status, total_price_minor, currency)
		VALUES ($1, 'paid', 0, 'EUR')
		RETURNING id
	`, fixture.userID).Scan(&fixture.orderID); err != nil {
		return err
	}

	fixture.sellerIDs = make([]int64, 0, 3)
	for i := 0; i < 3; i++ {
		var sellerID int64
		if err := database.QueryRow(ctx, `
			INSERT INTO sellers (name) VALUES ($1) RETURNING id
		`, fmt.Sprintf("product-stock-integration-%s-seller-%d", fixture.nonce, i)).Scan(&sellerID); err != nil {
			return err
		}
		fixture.sellerIDs = append(fixture.sellerIDs, sellerID)
	}

	fixture.productIDs = make([]int64, 0, 3)
	for i, bestSeller := range []bool{true, true, false} {
		var productID int64
		if err := database.QueryRow(ctx, `
			INSERT INTO products (slug, name, category, platform, region, is_best_seller)
			VALUES ($1, $2, 'Test', 'PC', 'Global', $3)
			RETURNING id
		`, fmt.Sprintf("product-stock-integration-%s-%d", fixture.nonce, i), fmt.Sprintf("Product Stock Integration %s %d", fixture.nonce, i), bestSeller).Scan(&productID); err != nil {
			return err
		}
		fixture.productIDs = append(fixture.productIDs, productID)
	}

	if err := fixture.addOffer(ctx, database, fixture.productIDs[0], fixture.sellerIDs[0], 0, "EUR", 0, 1); err != nil {
		return err
	}
	if err := fixture.addOffer(ctx, database, fixture.productIDs[0], fixture.sellerIDs[1], 1, "EUR", 2, 1); err != nil {
		return err
	}
	if err := fixture.addOffer(ctx, database, fixture.productIDs[0], fixture.sellerIDs[2], 0, "USD", 1, 1); err != nil {
		return err
	}
	if err := fixture.addOffer(ctx, database, fixture.productIDs[1], fixture.sellerIDs[0], 2, "EUR", 0, 1); err != nil {
		return err
	}
	return fixture.addOffer(ctx, database, fixture.productIDs[2], fixture.sellerIDs[0], 0, "EUR", 1, 0)
}

func (fixture *productStockFixture) addOffer(ctx context.Context, database *pgxpool.Pool, productID, sellerID, price int64, currency string, availableKeys, assignedKeys int) error {
	var offerID int64
	if err := database.QueryRow(ctx, `
		INSERT INTO offers (product_id, seller_id, price_minor, currency)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, productID, sellerID, price, currency).Scan(&offerID); err != nil {
		return err
	}
	fixture.offerIDs = append(fixture.offerIDs, offerID)

	var orderItemID int64
	if assignedKeys > 0 {
		if err := database.QueryRow(ctx, `
			INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
			VALUES ($1, $2, $3, $4)
			RETURNING id
		`, fixture.orderID, offerID, assignedKeys, price).Scan(&orderItemID); err != nil {
			return err
		}
	}

	for i := 0; i < availableKeys+assignedKeys; i++ {
		var assignedTo any
		if i >= availableKeys {
			assignedTo = orderItemID
		}
		keyCode := fmt.Sprintf("product-stock-integration-%s-%d-%d", fixture.nonce, offerID, i)
		if _, err := database.Exec(ctx, `
			INSERT INTO digital_keys (offer_id, key_code, order_item_id)
			VALUES ($1, $2, $3)
		`, offerID, keyCode, assignedTo); err != nil {
			return err
		}
	}
	return nil
}

func disableExistingBestSellers(ctx context.Context, database *pgxpool.Pool) ([]int64, error) {
	rows, err := database.Query(ctx, "SELECT id FROM products WHERE is_best_seller ORDER BY id")
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := database.Exec(ctx, "UPDATE products SET is_best_seller = FALSE WHERE is_best_seller"); err != nil {
		return nil, err
	}
	return ids, nil
}

func restoreBestSellers(t *testing.T, database *pgxpool.Pool, ids []int64) {
	t.Helper()
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := database.Exec(ctx, "UPDATE products SET is_best_seller = TRUE WHERE id = ANY($1::bigint[])", ids); err != nil {
		t.Errorf("restore existing best-seller flags: %v", err)
	}
}

func cleanupProductStockFixture(t *testing.T, database *pgxpool.Pool, fixture *productStockFixture) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if len(fixture.offerIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM digital_keys WHERE offer_id = ANY($1::bigint[])", fixture.offerIDs); err != nil {
			t.Errorf("remove product stock test keys: %v", err)
		}
	}
	if fixture.orderID > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM orders WHERE id = $1", fixture.orderID); err != nil {
			t.Errorf("remove product stock test order: %v", err)
		}
	}
	if len(fixture.offerIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM offers WHERE id = ANY($1::bigint[])", fixture.offerIDs); err != nil {
			t.Errorf("remove product stock test offers: %v", err)
		}
	}
	if len(fixture.productIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM products WHERE id = ANY($1::bigint[])", fixture.productIDs); err != nil {
			t.Errorf("remove product stock test products: %v", err)
		}
	}
	if len(fixture.sellerIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM sellers WHERE id = ANY($1::bigint[])", fixture.sellerIDs); err != nil {
			t.Errorf("remove product stock test sellers: %v", err)
		}
	}
	if fixture.userID > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM users WHERE id = $1", fixture.userID); err != nil {
			t.Errorf("remove product stock test user: %v", err)
		}
	}
}
