package checkout

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"backend/internal/auth"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCheckoutAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("CHECKOUT_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set CHECKOUT_TEST_DATABASE_URL to run checkout integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	database, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("create PostgreSQL pool for checkout integration test")
	}
	defer database.Close()
	if err := database.Ping(ctx); err != nil {
		t.Fatal("connect to PostgreSQL for checkout integration test")
	}

	fixture := &checkoutFixture{}
	defer cleanupCheckoutFixture(t, database, fixture)
	if err := createCheckoutFixture(ctx, database, fixture); err != nil {
		t.Fatalf("create checkout fixture: %v", err)
	}
	nonFakeKeyCode := "NONFAKE-CODE-" + fixture.nonce
	if _, err := database.Exec(ctx, "INSERT INTO digital_keys (offer_id, key_code) VALUES ($1, $2)", fixture.offerIDs[1], nonFakeKeyCode); err != nil {
		t.Fatalf("create non-fake checkout key: %v", err)
	}

	const testSecret = "checkout-integration-test-secret-32-bytes"
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   fmt.Sprint(fixture.userID),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign integration token: %v", err)
	}
	handler := auth.AuthMiddleware(testSecret)(http.HandlerFunc(NewHandler(NewRepository(database)).Create))

	firstItems := []ItemRequest{{OfferID: fixture.offerIDs[1], Quantity: 1}, {OfferID: fixture.offerIDs[0], Quantity: 1}}
	status, body, err := executeCheckout(ctx, handler, token, firstItems)
	if err != nil {
		t.Fatalf("execute successful checkout: %v", err)
	}
	if status != http.StatusCreated {
		t.Fatalf("expected successful checkout status %d, got %d: %s", http.StatusCreated, status, body)
	}
	var order Order
	if err := json.Unmarshal(body, &order); err != nil {
		t.Fatalf("decode successful checkout: %v", err)
	}
	if order.ID <= 0 || order.Currency != "EUR" || order.TotalPriceMinor != 3000 || len(order.Items) != 2 {
		t.Fatalf("unexpected order response: %+v", order)
	}
	keyCount := 0
	for _, item := range order.Items {
		keyCount += len(item.Keys)
	}
	if keyCount != 2 {
		t.Fatalf("expected two purchased keys, got %d", keyCount)
	}
	for _, item := range order.Items {
		for _, key := range item.Keys {
			if !strings.HasPrefix(key, "FAKE-KEY-") {
				t.Fatalf("checkout returned a non-fake key: %q", key)
			}
		}
	}
	var nonFakeKeyAssigned bool
	if err := database.QueryRow(ctx, "SELECT order_item_id IS NOT NULL FROM digital_keys WHERE key_code = $1", nonFakeKeyCode).Scan(&nonFakeKeyAssigned); err != nil {
		t.Fatalf("check non-fake key assignment: %v", err)
	}
	if nonFakeKeyAssigned {
		t.Fatal("checkout assigned a non-fake key")
	}
	var orderStatus string
	if err := database.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", order.ID).Scan(&orderStatus); err != nil {
		t.Fatalf("read order status: %v", err)
	}
	if orderStatus != "paid" {
		t.Fatalf("expected paid order, got %q", orderStatus)
	}

	status, body, err = executeCheckout(ctx, handler, token, []ItemRequest{
		{OfferID: fixture.offerIDs[0], Quantity: 1},
		{OfferID: fixture.offerIDs[1], Quantity: 1},
	})
	if err != nil {
		t.Fatalf("execute insufficient-stock checkout: %v", err)
	}
	if status != http.StatusConflict {
		t.Fatalf("expected insufficient-stock status %d, got %d: %s", http.StatusConflict, status, body)
	}
	var orderCount int
	if err := database.QueryRow(ctx, "SELECT count(*) FROM orders WHERE user_id = $1", fixture.userID).Scan(&orderCount); err != nil {
		t.Fatalf("count orders after rollback: %v", err)
	}
	if orderCount != 1 {
		t.Fatalf("failed checkout left an order behind: found %d", orderCount)
	}
	var availableFirstOffer int
	if err := database.QueryRow(ctx, `
		SELECT count(*) FROM digital_keys
		WHERE offer_id = $1 AND order_item_id IS NULL AND key_code LIKE 'FAKE-KEY-%'
	`, fixture.offerIDs[0]).Scan(&availableFirstOffer); err != nil {
		t.Fatalf("count available keys after rollback: %v", err)
	}
	if availableFirstOffer != 2 {
		t.Fatalf("failed checkout did not roll back an earlier key lock: %d keys remain", availableFirstOffer)
	}

	var wait sync.WaitGroup
	results := make(chan checkoutResult, 2)
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			status, body, err := executeCheckout(ctx, handler, token, []ItemRequest{{OfferID: fixture.offerIDs[2], Quantity: 1}})
			results <- checkoutResult{status: status, body: body, err: err}
		}()
	}
	wait.Wait()
	close(results)
	successes, conflicts := 0, 0
	for result := range results {
		if result.err != nil {
			t.Fatalf("execute concurrent checkout: %v", result.err)
		}
		switch result.status {
		case http.StatusCreated:
			successes++
		case http.StatusConflict:
			conflicts++
		default:
			t.Fatalf("unexpected concurrent checkout status %d: %s", result.status, result.body)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("expected one successful purchase and one conflict, got successes=%d conflicts=%d", successes, conflicts)
	}
	var assignedConcurrentKeys int
	if err := database.QueryRow(ctx, `
		SELECT count(*) FROM digital_keys
		WHERE offer_id = $1 AND order_item_id IS NOT NULL
	`, fixture.offerIDs[2]).Scan(&assignedConcurrentKeys); err != nil {
		t.Fatalf("count concurrently assigned keys: %v", err)
	}
	if assignedConcurrentKeys != 1 {
		t.Fatalf("expected the single concurrent key to be assigned once, got %d assignments", assignedConcurrentKeys)
	}
}

func TestCheckoutIdempotentReplayAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("CHECKOUT_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set CHECKOUT_TEST_DATABASE_URL to run checkout integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	database, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal("create PostgreSQL pool for checkout idempotency test")
	}
	defer database.Close()
	if err := database.Ping(ctx); err != nil {
		t.Fatal("connect to PostgreSQL for checkout idempotency test")
	}

	fixture := &checkoutFixture{}
	defer cleanupCheckoutFixture(t, database, fixture)
	if err := createCheckoutFixture(ctx, database, fixture); err != nil {
		t.Fatalf("create checkout fixture: %v", err)
	}

	const testSecret = "checkout-integration-test-secret-32-bytes"
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   fmt.Sprint(fixture.userID),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign integration token: %v", err)
	}
	handler := auth.AuthMiddleware(testSecret)(http.HandlerFunc(NewHandler(NewRepository(database)).Create))
	items := []ItemRequest{{OfferID: fixture.offerIDs[1], Quantity: 1}, {OfferID: fixture.offerIDs[0], Quantity: 1}}
	const idempotencyKey = "2cb1dbb2-0fc7-4e31-bb3d-000000000001"

	status, firstBody, err := executeCheckoutWithKey(ctx, handler, token, idempotencyKey, items)
	if err != nil {
		t.Fatalf("execute initial checkout: %v", err)
	}
	if status != http.StatusCreated {
		t.Fatalf("expected initial checkout status %d, got %d: %s", http.StatusCreated, status, firstBody)
	}

	reorderedItems := []ItemRequest{{OfferID: fixture.offerIDs[0], Quantity: 1}, {OfferID: fixture.offerIDs[1], Quantity: 1}}
	status, replayBody, err := executeCheckoutWithKey(ctx, handler, token, idempotencyKey, reorderedItems)
	if err != nil {
		t.Fatalf("execute idempotent retry: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("expected replay status %d, got %d: %s", http.StatusOK, status, replayBody)
	}
	if string(replayBody) != string(firstBody) {
		t.Fatalf("replay did not return the original order: first=%s replay=%s", firstBody, replayBody)
	}

	var orderCount, assignedKeyCount int
	if err := database.QueryRow(ctx, "SELECT count(*) FROM orders WHERE user_id = $1", fixture.userID).Scan(&orderCount); err != nil {
		t.Fatalf("count idempotent orders: %v", err)
	}
	if orderCount != 1 {
		t.Fatalf("expected one order after retry, found %d", orderCount)
	}
	if err := database.QueryRow(ctx, `
		SELECT count(*) FROM digital_keys
		WHERE offer_id = $1 AND order_item_id IS NOT NULL
	`, fixture.offerIDs[0]).Scan(&assignedKeyCount); err != nil {
		t.Fatalf("count keys assigned by idempotent request: %v", err)
	}
	if assignedKeyCount != 1 {
		t.Fatalf("expected one key assignment after retry, found %d", assignedKeyCount)
	}

	status, changedCartBody, err := executeCheckoutWithKey(ctx, handler, token, idempotencyKey, []ItemRequest{{OfferID: fixture.offerIDs[0], Quantity: 2}})
	if err != nil {
		t.Fatalf("execute same-key request with changed cart: %v", err)
	}
	if status != http.StatusConflict {
		t.Fatalf("expected changed-cart status %d, got %d: %s", http.StatusConflict, status, changedCartBody)
	}
	if err := database.QueryRow(ctx, "SELECT count(*) FROM orders WHERE user_id = $1", fixture.userID).Scan(&orderCount); err != nil {
		t.Fatalf("count orders after changed-cart rejection: %v", err)
	}
	if orderCount != 1 {
		t.Fatalf("changed-cart retry created another order: found %d", orderCount)
	}

	const concurrentKey = "2cb1dbb2-0fc7-4e31-bb3d-000000000002"
	concurrentItems := []ItemRequest{{OfferID: fixture.offerIDs[2], Quantity: 1}}
	var wait sync.WaitGroup
	results := make(chan checkoutResult, 2)
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			status, body, err := executeCheckoutWithKey(ctx, handler, token, concurrentKey, concurrentItems)
			results <- checkoutResult{status: status, body: body, err: err}
		}()
	}
	wait.Wait()
	close(results)
	created, replayed := 0, 0
	var concurrentResponse []byte
	for result := range results {
		if result.err != nil {
			t.Fatalf("execute concurrent idempotent checkout: %v", result.err)
		}
		switch result.status {
		case http.StatusCreated:
			created++
		case http.StatusOK:
			replayed++
		default:
			t.Fatalf("unexpected concurrent idempotency status %d: %s", result.status, result.body)
		}
		if concurrentResponse == nil {
			concurrentResponse = result.body
		} else if string(concurrentResponse) != string(result.body) {
			t.Fatalf("concurrent requests returned different orders: %s and %s", concurrentResponse, result.body)
		}
	}
	if created != 1 || replayed != 1 {
		t.Fatalf("expected one created response and one replay, got created=%d replayed=%d", created, replayed)
	}
	if err := database.QueryRow(ctx, "SELECT count(*) FROM orders WHERE user_id = $1", fixture.userID).Scan(&orderCount); err != nil {
		t.Fatalf("count orders after concurrent idempotency requests: %v", err)
	}
	if orderCount != 2 {
		t.Fatalf("concurrent retry created an extra order: found %d", orderCount)
	}
	if err := database.QueryRow(ctx, `
		SELECT count(*) FROM digital_keys
		WHERE offer_id = $1 AND order_item_id IS NOT NULL
	`, fixture.offerIDs[2]).Scan(&assignedKeyCount); err != nil {
		t.Fatalf("count keys assigned by concurrent idempotent requests: %v", err)
	}
	if assignedKeyCount != 1 {
		t.Fatalf("expected one key assignment from concurrent retries, found %d", assignedKeyCount)
	}
}

type checkoutFixture struct {
	userID   int64
	sellerID int64
	offerIDs []int64
	nonce    string
}

type checkoutResult struct {
	status int
	body   []byte
	err    error
}

func createCheckoutFixture(ctx context.Context, database *pgxpool.Pool, fixture *checkoutFixture) error {
	var nonceBytes [12]byte
	if _, err := rand.Read(nonceBytes[:]); err != nil {
		return err
	}
	fixture.nonce = hex.EncodeToString(nonceBytes[:])

	if err := database.QueryRow(ctx, `
		INSERT INTO users (email, password_hash)
		VALUES ($1, 'checkout-integration-test')
		RETURNING id
	`, "checkout-integration-"+fixture.nonce+"@example.invalid").Scan(&fixture.userID); err != nil {
		return err
	}
	if err := database.QueryRow(ctx, `
		INSERT INTO sellers (name)
		VALUES ($1)
		RETURNING id
	`, "checkout-integration-"+fixture.nonce).Scan(&fixture.sellerID); err != nil {
		return err
	}

	rows, err := database.Query(ctx, "SELECT id FROM products ORDER BY id LIMIT 3")
	if err != nil {
		return err
	}
	productIDs := make([]int64, 0, 3)
	for rows.Next() {
		var productID int64
		if err := rows.Scan(&productID); err != nil {
			rows.Close()
			return err
		}
		productIDs = append(productIDs, productID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(productIDs) != 3 {
		return fmt.Errorf("expected three existing products, found %d", len(productIDs))
	}

	prices := []int64{1000, 2000, 3000}
	keyCounts := []int{3, 1, 1}
	fixture.offerIDs = make([]int64, 0, len(productIDs))
	for i, productID := range productIDs {
		var offerID int64
		if err := database.QueryRow(ctx, `
			INSERT INTO offers (product_id, seller_id, price_minor, currency)
			VALUES ($1, $2, $3, 'EUR')
			RETURNING id
		`, productID, fixture.sellerID, prices[i]).Scan(&offerID); err != nil {
			return err
		}
		fixture.offerIDs = append(fixture.offerIDs, offerID)
		for keyNumber := 0; keyNumber < keyCounts[i]; keyNumber++ {
			keyCode := fmt.Sprintf("FAKE-KEY-checkout-integration-%s-%d-%d", fixture.nonce, i, keyNumber)
			if _, err := database.Exec(ctx, "INSERT INTO digital_keys (offer_id, key_code) VALUES ($1, $2)", offerID, keyCode); err != nil {
				return err
			}
		}
	}
	return nil
}

func cleanupCheckoutFixture(t *testing.T, database *pgxpool.Pool, fixture *checkoutFixture) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if len(fixture.offerIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM digital_keys WHERE offer_id = ANY($1::bigint[])", fixture.offerIDs); err != nil {
			t.Errorf("remove checkout test keys: %v", err)
		}
	}
	if fixture.userID > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM orders WHERE user_id = $1", fixture.userID); err != nil {
			t.Errorf("remove checkout test orders: %v", err)
		}
	}
	if len(fixture.offerIDs) > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM offers WHERE id = ANY($1::bigint[])", fixture.offerIDs); err != nil {
			t.Errorf("remove checkout test offers: %v", err)
		}
	}
	if fixture.sellerID > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM sellers WHERE id = $1", fixture.sellerID); err != nil {
			t.Errorf("remove checkout test seller: %v", err)
		}
	}
	if fixture.userID > 0 {
		if _, err := database.Exec(ctx, "DELETE FROM users WHERE id = $1", fixture.userID); err != nil {
			t.Errorf("remove checkout test user: %v", err)
		}
	}
}

var checkoutTestKeyCounter atomic.Uint64

func executeCheckout(ctx context.Context, handler http.Handler, token string, items []ItemRequest) (int, []byte, error) {
	idempotencyKey := fmt.Sprintf("00000000-0000-4000-8000-%012x", checkoutTestKeyCounter.Add(1))
	return executeCheckoutWithKey(ctx, handler, token, idempotencyKey, items)
}

func executeCheckoutWithKey(ctx context.Context, handler http.Handler, token, idempotencyKey string, items []ItemRequest) (int, []byte, error) {
	body, err := json.Marshal(struct {
		Items []ItemRequest `json:"items"`
	}{Items: items})
	if err != nil {
		return 0, nil, err
	}
	request := httptest.NewRequest(http.MethodPost, "/api/checkout", strings.NewReader(string(body))).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Idempotency-Key", idempotencyKey)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Code, recorder.Body.Bytes(), nil
}
