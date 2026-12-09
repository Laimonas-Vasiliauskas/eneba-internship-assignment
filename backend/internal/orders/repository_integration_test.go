package orders_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"backend/internal/orders"
	"backend/internal/server"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOrdersEndpointAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("ORDERS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set ORDERS_TEST_DATABASE_URL to run orders integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	database, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("create PostgreSQL pool for orders integration test")
	}
	defer database.Close()
	if err := database.Ping(ctx); err != nil {
		t.Fatal("connect to PostgreSQL for orders integration test")
	}

	fixture := &ordersFixture{}
	defer cleanupOrdersFixture(t, database, fixture)
	if err := createOrdersFixture(ctx, database, fixture); err != nil {
		t.Fatalf("create orders fixture: %v", err)
	}

	const secret = "orders-integration-test-secret-32-bytes"
	handler := server.NewRouter(database, secret, "http://localhost:5173")
	userAOrders, userABody := requestOrders(ctx, handler, secret, fixture.userIDs[0])
	if len(userAOrders) != 2 {
		t.Fatalf("expected user A to receive only two orders, got %d: %s", len(userAOrders), userABody)
	}
	if userAOrders[0].ID != fixture.newerOrderID || userAOrders[1].ID != fixture.olderOrderID {
		t.Fatalf("orders are not newest first: got IDs %d, %d", userAOrders[0].ID, userAOrders[1].ID)
	}
	newer := userAOrders[0]
	if newer.Status != "paid" || newer.TotalPriceMinor != 4400 || newer.Currency != "EUR" || !newer.CreatedAt.Equal(fixture.newerCreatedAt) {
		t.Fatalf("unexpected newer order details: %+v", newer)
	}
	if len(newer.Items) != 1 {
		t.Fatalf("expected one item in newer order, got %d", len(newer.Items))
	}
	item := newer.Items[0]
	if item.ProductID != fixture.productIDs[1] || item.ProductName != fixture.productNames[1] || item.SellerName != fixture.sellerName || item.Quantity != 2 || item.UnitPriceMinor != 2200 {
		t.Fatalf("unexpected purchased item details: %+v", item)
	}
	if len(item.Keys) != 2 || item.Keys[0] != fixture.userAKeys[1] || item.Keys[1] != fixture.userAKeys[2] {
		t.Fatalf("unexpected user A keys: %v", item.Keys)
	}
	if strings.Contains(userABody, fixture.userBKey) {
		t.Fatal("user A response exposed user B's assigned key")
	}
	if userAOrders[1].TotalPriceMinor != 1100 || len(userAOrders[1].Items) != 1 || userAOrders[1].Items[0].UnitPriceMinor != 1100 {
		t.Fatalf("older order did not retain its stored purchase price: %+v", userAOrders[1])
	}

	userBOrders, userBBody := requestOrders(ctx, handler, secret, fixture.userIDs[1])
	if len(userBOrders) != 1 || userBOrders[0].ID != fixture.userBOrderID {
		t.Fatalf("user B received another user's order or missed their own: %s", userBBody)
	}
	if len(userBOrders[0].Items) != 1 || userBOrders[0].Items[0].UnitPriceMinor != 3300 || len(userBOrders[0].Items[0].Keys) != 1 || userBOrders[0].Items[0].Keys[0] != fixture.userBKey {
		t.Fatalf("unexpected user B order details: %+v", userBOrders[0])
	}
	if strings.Contains(userBBody, fixture.userAKeys[0]) || strings.Contains(userBBody, fixture.userAKeys[1]) || strings.Contains(userBBody, fixture.userAKeys[2]) {
		t.Fatal("user B response exposed user A's assigned keys")
	}
}

type ordersFixture struct {
	userIDs        []int64
	sellerID       int64
	productIDs     []int64
	offerIDs       []int64
	olderOrderID   int64
	newerOrderID   int64
	userBOrderID   int64
	newerCreatedAt time.Time
	sellerName     string
	productNames   []string
	userAKeys      []string
	userBKey       string
	nonce          string
}

func createOrdersFixture(ctx context.Context, database *pgxpool.Pool, fixture *ordersFixture) error {
	var nonceBytes [12]byte
	if _, err := rand.Read(nonceBytes[:]); err != nil {
		return err
	}
	fixture.nonce = hex.EncodeToString(nonceBytes[:])
	fixture.userIDs = make([]int64, 0, 2)
	for i := 0; i < 2; i++ {
		var userID int64
		email := fmt.Sprintf("orders-integration-%s-%d@example.invalid", fixture.nonce, i)
		if err := database.QueryRow(ctx, `
			INSERT INTO users (email, password_hash)
			VALUES ($1, 'orders-integration-test')
			RETURNING id
		`, email).Scan(&userID); err != nil {
			return err
		}
		fixture.userIDs = append(fixture.userIDs, userID)
	}

	fixture.sellerName = "orders-integration-seller-" + fixture.nonce
	if err := database.QueryRow(ctx, `
		INSERT INTO sellers (name) VALUES ($1) RETURNING id
	`, fixture.sellerName).Scan(&fixture.sellerID); err != nil {
		return err
	}

	fixture.productIDs = make([]int64, 0, 2)
	fixture.productNames = make([]string, 0, 2)
	fixture.offerIDs = make([]int64, 0, 2)
	for i := 0; i < 2; i++ {
		productName := fmt.Sprintf("Orders Integration Game %s %d", fixture.nonce, i)
		productSlug := fmt.Sprintf("orders-integration-%s-%d", fixture.nonce, i)
		var productID int64
		if err := database.QueryRow(ctx, `
			INSERT INTO products (slug, name, category, platform, region)
			VALUES ($1, $2, 'Test', 'PC', 'Global')
			RETURNING id
		`, productSlug, productName).Scan(&productID); err != nil {
			return err
		}
		fixture.productIDs = append(fixture.productIDs, productID)
		fixture.productNames = append(fixture.productNames, productName)

		var offerID int64
		if err := database.QueryRow(ctx, `
			INSERT INTO offers (product_id, seller_id, price_minor, currency)
			VALUES ($1, $2, 1000, 'EUR')
			RETURNING id
		`, productID, fixture.sellerID).Scan(&offerID); err != nil {
			return err
		}
		fixture.offerIDs = append(fixture.offerIDs, offerID)
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	olderOrderID, olderItemID, err := insertOrdersTestPurchase(ctx, database, fixture.userIDs[0], fixture.offerIDs[0], 1100, 1, now.Add(-2*time.Hour))
	if err != nil {
		return err
	}
	fixture.olderOrderID = olderOrderID
	fixture.userAKeys = append(fixture.userAKeys, "orders-integration-"+fixture.nonce+"-a-old")
	if err := insertOrdersTestKey(ctx, database, fixture.offerIDs[0], olderItemID, fixture.userAKeys[0]); err != nil {
		return err
	}

	fixture.newerCreatedAt = now.Add(-time.Hour)
	newerOrderID, newerItemID, err := insertOrdersTestPurchase(ctx, database, fixture.userIDs[0], fixture.offerIDs[1], 2200, 2, fixture.newerCreatedAt)
	if err != nil {
		return err
	}
	fixture.newerOrderID = newerOrderID
	fixture.userAKeys = append(fixture.userAKeys,
		"orders-integration-"+fixture.nonce+"-a-new-1",
		"orders-integration-"+fixture.nonce+"-a-new-2",
	)
	for _, key := range fixture.userAKeys[1:] {
		if err := insertOrdersTestKey(ctx, database, fixture.offerIDs[1], newerItemID, key); err != nil {
			return err
		}
	}

	userBOrderID, userBItemID, err := insertOrdersTestPurchase(ctx, database, fixture.userIDs[1], fixture.offerIDs[1], 3300, 1, now)
	if err != nil {
		return err
	}
	fixture.userBOrderID = userBOrderID
	fixture.userBKey = "orders-integration-" + fixture.nonce + "-b"
	if err := insertOrdersTestKey(ctx, database, fixture.offerIDs[1], userBItemID, fixture.userBKey); err != nil {
		return err
	}

	_, err = database.Exec(ctx, "UPDATE offers SET price_minor = 99000 WHERE id = ANY($1::bigint[])", fixture.offerIDs)
	return err
}

func insertOrdersTestPurchase(ctx context.Context, database *pgxpool.Pool, userID, offerID, unitPrice int64, quantity int32, createdAt time.Time) (int64, int64, error) {
	var orderID int64
	if err := database.QueryRow(ctx, `
		INSERT INTO orders (user_id, status, total_price_minor, currency, created_at)
		VALUES ($1, 'paid', $2, 'EUR', $3)
		RETURNING id
	`, userID, unitPrice*int64(quantity), createdAt).Scan(&orderID); err != nil {
		return 0, 0, err
	}
	var orderItemID int64
	if err := database.QueryRow(ctx, `
		INSERT INTO order_items (order_id, offer_id, quantity, unit_price_minor)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, orderID, offerID, quantity, unitPrice).Scan(&orderItemID); err != nil {
		return 0, 0, err
	}
	return orderID, orderItemID, nil
}

func insertOrdersTestKey(ctx context.Context, database *pgxpool.Pool, offerID, orderItemID int64, key string) error {
	_, err := database.Exec(ctx, `
		INSERT INTO digital_keys (offer_id, key_code, order_item_id)
		VALUES ($1, $2, $3)
	`, offerID, key, orderItemID)
	return err
}

func requestOrders(ctx context.Context, handler http.Handler, secret string, userID int64) ([]orders.Order, string) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(secret))
	if err != nil {
		return nil, "sign test token: " + err.Error()
	}
	request := httptest.NewRequest(http.MethodGet, "/api/orders", nil).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		return nil, fmt.Sprintf("expected HTTP 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var result []orders.Order
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		return nil, "decode orders: " + err.Error()
	}
	return result, recorder.Body.String()
}

func cleanupOrdersFixture(t *testing.T, database *pgxpool.Pool, fixture *ordersFixture) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if len(fixture.offerIDs) > 0 {
		if _, err := database.Exec(ctx, "UPDATE digital_keys SET order_item_id = NULL WHERE offer_id = ANY($1::bigint[])", fixture.offerIDs); err != nil {
			t.Errorf("unassign orders test keys: %v", err)
		}
	}
	if len(fixture.userIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM orders WHERE user_id = ANY($1::bigint[])", fixture.userIDs); err != nil {
			t.Errorf("remove orders test orders: %v", err)
		}
	}
	if len(fixture.offerIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM digital_keys WHERE offer_id = ANY($1::bigint[])", fixture.offerIDs); err != nil {
			t.Errorf("remove orders test keys: %v", err)
		}
		if _, err := database.Exec(ctx, "DELETE FROM offers WHERE id = ANY($1::bigint[])", fixture.offerIDs); err != nil {
			t.Errorf("remove orders test offers: %v", err)
		}
	}
	if len(fixture.productIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM products WHERE id = ANY($1::bigint[])", fixture.productIDs); err != nil {
			t.Errorf("remove orders test products: %v", err)
		}
	}
	if fixture.sellerID > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM sellers WHERE id = $1", fixture.sellerID); err != nil {
			t.Errorf("remove orders test seller: %v", err)
		}
	}
	if len(fixture.userIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM users WHERE id = ANY($1::bigint[])", fixture.userIDs); err != nil {
			t.Errorf("remove orders test users: %v", err)
		}
	}
}
