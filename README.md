# Marketplace backend

The backend is a Go HTTP API backed by PostgreSQL 16. It uses `pgx` to connect to the database and verifies the connection before listening. The local database is managed with Docker Compose; the Go server runs directly on your machine.

## Local setup

Requirements: Go 1.22 or later, Docker Desktop with Compose, and PowerShell. Run commands below from the repository root unless noted otherwise.

Copy the Compose environment example and replace the sample password with a local development password:

```powershell
Copy-Item .env.example .env
```

Start PostgreSQL and check that it is ready:

```powershell
docker compose up -d db
docker compose ps
docker compose exec db pg_isready -U app -d app
docker compose exec db psql -U app -d app -c "SELECT 1;"
```

The default connection is `localhost:5433`, with database and user `app`. The host port can be changed with `POSTGRES_PORT` in the root `.env`. Compose stores data in the named `postgres_data` volume. `docker compose down` preserves it; `docker compose down -v` deletes it. Database credentials in `.env` initialize a new volume and do not change credentials in an existing database.

## Environment variables

The Go process does not load `.env` files. Set its variables in the process environment before starting it. `backend/.env.example` lists the same settings for reference.

| Variable | Required | Default / purpose |
| --- | --- | --- |
| `PORT` | No | `8080`; HTTP listen port, from 1 to 65535. |
| `POSTGRES_HOST` | No | `localhost`. |
| `POSTGRES_PORT` | No | `5433`; PostgreSQL port. |
| `POSTGRES_SSLMODE` | No | `disable` locally; supported values are `disable`, `allow`, `prefer`, `require`, `verify-ca`, and `verify-full`. Use `verify-full` for deployed TLS connections and ensure the CA is trusted. |
| `POSTGRES_DB` | Yes | PostgreSQL database name; `app` in the Compose example. |
| `POSTGRES_USER` | Yes | PostgreSQL username; `app` in the Compose example. |
| `POSTGRES_PASSWORD` | Yes | PostgreSQL password; set it to the same value as in the root `.env`. |
| `JWT_SECRET` | Yes | Secret of at least 32 bytes. Keep it private; do not commit or log it. |
| `CORS_ALLOWED_ORIGIN` | No | `http://localhost:5173`; the one permitted frontend origin. |

Compose reads the root `.env` for database creation and host-port mapping. Only the PostgreSQL name, user, password, and port are used by `compose.yaml`; set all required backend values separately for Go. Changing Compose credentials after a database volume has been initialized does not update that database.

## Apply migrations and seeds

Apply the production migrations once, in this order, to a new/empty database:

1. `001_create_marketplace.sql`
2. `002_enable_trigram_search.sql`
3. `003_create_banners.sql`
4. `004_add_product_best_seller.sql`
5. `005_create_users.sql`
6. `006_create_orders.sql`
7. `007_create_digital_keys.sql`
8. `008_enforce_digital_key_offer_match.sql`

From the repository root, this PowerShell loop applies the numbered migrations and skips the rollback-only SQL test scripts:

```powershell
Get-ChildItem .\backend\migrations\*.sql |
  Where-Object { $_.Name -notmatch '_test\.sql$' } |
  Sort-Object Name |
  ForEach-Object {
    Write-Host "Applying $($_.Name)"
    Get-Content -Raw $_.FullName | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U app -d app
    if ($LASTEXITCODE -ne 0) { throw "Migration failed: $($_.Name)" }
  }
```

Do not rerun table-creation migrations on an already migrated database. Once migrations are applied, load the seed files in order:

1. `001_marketplace.sql` — 30 products, five sellers, and EUR offers.
2. `002_banner.sql` — sample banner.
3. `003_best_sellers.sql` — marks eight seeded products.
4. `004_digital_keys.sql` — five fake keys per offer for local testing.

```powershell
Get-ChildItem .\backend\seeds\*.sql |
  Where-Object { $_.Name -notmatch '_test\.sql$' } |
  Sort-Object Name |
  ForEach-Object {
    Write-Host "Applying $($_.Name)"
    Get-Content -Raw $_.FullName | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U app -d app
    if ($LASTEXITCODE -ne 0) { throw "Seed failed: $($_.Name)" }
  }
```

Seed scripts are designed to be safely rerun. The generated digital keys are fake test data, not usable product keys. SQL assertion scripts ending in `_test.sql` roll back their test fixtures; run them against a non-production database after applying the corresponding migrations/seeds.

## Start the backend

Generate a random secret and set backend environment variables to match the Compose database. Replace `change-me` below if you changed the password in `.env`:

```powershell
$jwtBytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
$rng.GetBytes($jwtBytes)
$env:JWT_SECRET = [Convert]::ToBase64String($jwtBytes)
$rng.Dispose()

$env:PORT = "8080"
$env:POSTGRES_HOST = "localhost"
$env:POSTGRES_PORT = "5433"
$env:POSTGRES_SSLMODE = "disable"
$env:POSTGRES_DB = "app"
$env:POSTGRES_USER = "app"
$env:POSTGRES_PASSWORD = "change-me"
$env:CORS_ALLOWED_ORIGIN = "http://localhost:5173"
Set-Location .\backend
go run ./cmd/server
```

The server listens on port `8080` by default and exits if configuration is invalid or PostgreSQL cannot be reached. The HTTP server has read, read-header, write, and idle timeouts. To check it from another PowerShell window, run `Invoke-RestMethod http://localhost:8080/api/health`.

CORS allows only the configured origin, with `GET`, `POST`, and `OPTIONS` and the `Content-Type` and `Authorization` headers. Login and registration share an in-memory limit of 10 requests per minute per client IP; excess requests return `429` and `Retry-After`.

## API

Successful responses use JSON; API errors use `{"error":"message"}`. Product prices are stored as integer minor units, not decimal amounts: for EUR, `1234` means €12.34. Price fields and `min_price`/`max_price` filters use the same units.

| Method and path | Authentication | Description |
| --- | --- | --- |
| `GET /api/health` | Public | Health check. |
| `GET /api/products` | Public | List/search/filter products; supports `platform`, `region`, `search`, `min_price`, `max_price`, and `sort` (`price_asc`, `price_desc`, or `name_asc`). Prices use minor units. |
| `GET /api/products/{id}` | Public | Product details and lowest in-stock EUR price; price is `null` if there is no available EUR offer. |
| `GET /api/products/{id}/offers` | Public | Offers and `available_stock` for a product. |
| `GET /api/homepage/banner` | Public | Active homepage banner. |
| `GET /api/homepage/best-sellers` | Public | Up to eight marked products with their lowest in-stock EUR offer. |
| `GET /api/homepage/deals` | Public | Up to eight cheapest products with in-stock EUR offers. |
| `POST /api/auth/register` | Public | Register with JSON `email` and `password`; email is normalized, password must be at least 8 characters and no more than 72 bytes. |
| `POST /api/auth/login` | Public | Verify credentials and return an HS256 JWT access token. |
| `GET /api/auth/me` | Bearer token | Return the authenticated user's ID and email. |
| `POST /api/checkout` | Bearer token | Create a simulated paid EUR order and assign digital keys. |
| `GET /api/orders` | Bearer token | List only the authenticated user's orders and purchased keys. |

Login tokens expire after one hour and use the user ID as the JWT subject. Send protected requests with `Authorization: Bearer <access_token>`. Checkout accepts `{"items":[{"offer_id":1,"quantity":1}]}`; the body is limited to 16 KiB, at most 20 distinct offers are allowed, and quantity is limited to 10 per offer. Checkout uses current EUR offer prices and available keys inside a transaction; it simulates payment rather than contacting a payment provider. Order history reports the stored purchase prices.

## Tests

From the `backend` directory, run the Go unit and package tests and static analysis:

```powershell
go test ./...
go vet ./...
```

PostgreSQL integration tests are opt-in. They run only when the corresponding variables are set: `PRODUCT_STOCK_TEST_DATABASE_URL`, `CHECKOUT_TEST_DATABASE_URL`, and `ORDERS_TEST_DATABASE_URL`. Point them at a dedicated, disposable database with all eight migrations applied; the tests create and clean up fixture rows. For example, create a local test database with `docker compose exec db createdb -U app app_test`, apply the same ordered migrations above to `app_test` (change the `psql -d app` argument to `-d app_test`), then from `backend` set the variables and run the suite:

```powershell
$testURL = "postgres://app:change-me@localhost:5433/app_test?sslmode=disable"
$env:PRODUCT_STOCK_TEST_DATABASE_URL = $testURL
$env:CHECKOUT_TEST_DATABASE_URL = $testURL
$env:ORDERS_TEST_DATABASE_URL = $testURL
go test ./...
```

Do not point integration tests at production or data you cannot afford to modify. The SQL test scripts under `migrations` and `seeds` provide additional database constraint and seed assertions.