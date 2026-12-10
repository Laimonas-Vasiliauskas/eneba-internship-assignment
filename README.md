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

The Go process does not load `.env` files. Set its variables in the process environment before starting it. `backend/.env.example` lists the same settings for reference. When `DATABASE_URL` is nonempty, it takes precedence over all `POSTGRES_*` settings; otherwise, the local host/port/name/user/password configuration is used.

| Variable | Required | Default / purpose |
| --- | --- | --- |
| `PORT` | No | `8080`; HTTP listen port, from 1 to 65535. |
| `DATABASE_URL` | Conditional | PostgreSQL connection URL; when set, overrides `POSTGRES_*`. Use Render's internal database URL for the hosted backend and keep it secret. |
| `POSTGRES_HOST` | No | `localhost`. |
| `POSTGRES_PORT` | No | `5433`; PostgreSQL port. |
| `POSTGRES_SSLMODE` | No | `disable` locally; used only when `DATABASE_URL` is empty. Supported values are `disable`, `allow`, `prefer`, `require`, `verify-ca`, and `verify-full`. |
| `POSTGRES_DB` | Conditional | PostgreSQL database name; required with `POSTGRES_USER` and `POSTGRES_PASSWORD` when `DATABASE_URL` is empty. |
| `POSTGRES_USER` | Conditional | PostgreSQL username; required with the other local `POSTGRES_*` credentials when `DATABASE_URL` is empty. |
| `POSTGRES_PASSWORD` | Conditional | PostgreSQL password; required with the other local `POSTGRES_*` credentials when `DATABASE_URL` is empty. |
| `JWT_SECRET` | Yes | Secret of at least 32 bytes. Keep it private; do not commit or log it. |
| `CORS_ALLOWED_ORIGIN` | No | `http://localhost:5173`; the one permitted frontend origin. |

Compose reads the root `.env` for database creation and host-port mapping. Only the PostgreSQL name, user, password, and port are used by `compose.yaml`; set backend-only values separately for Go, and set the local `POSTGRES_*` credentials when `DATABASE_URL` is unset. Changing Compose credentials after a database volume has been initialized does not update that database.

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
9. `009_add_checkout_idempotency.sql`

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
5. `005_product_image_urls.sql` — idempotent image URL backfill for the 30 marketplace products; it updates only `image_url` and is a no-op after the updated marketplace seed.
6. `006_banner_css_background.sql` — clears the sample banner image URL so the frontend CSS background is used.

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

Seed scripts are designed to be safely rerun. The generated digital keys are fake test data, not usable product keys; checkout only reserves keys with the `FAKE-KEY-` prefix. Checkout is a demo simulation and does not process payments. Never use it for real sales or redeemable inventory, and do not load fake keys into a production database. SQL assertion scripts ending in `_test.sql` roll back their test fixtures; run them against a non-production database after applying the corresponding migrations/seeds.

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

CORS allows only the configured origin, with `GET`, `POST`, and `OPTIONS` and the `Content-Type`, `Authorization`, and `Idempotency-Key` headers. Login and registration share an in-memory limit of 10 requests per minute per client IP; excess requests return `429` and `Retry-After`.

## Start the frontend

Requirements: Node.js 20.19 or later in the 20.x line, or Node.js 22.12 or later, and npm. From the repository root, install the lockfile-pinned dependencies and start Vite:

```powershell
Set-Location .\frontend
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
npm ci
npm run dev
```

Open `http://localhost:5173`. The example environment file points the frontend to `http://localhost:8080`; update `VITE_API_URL` in `frontend/.env` if the backend uses another address. Ensure `CORS_ALLOWED_ORIGIN` on the backend matches the frontend origin.

## Deployment preparation (Render and Vercel)

No deployment is performed by these instructions. Keep database URLs and JWT secrets in the hosting providers' environment-variable settings; never commit them or print them in build logs.

### Render backend and PostgreSQL

Create a Render PostgreSQL database and a Go Web Service in the same region, then use the database's **Internal Database URL** for the service. Configure the service with:

- Root directory: `backend`
- Build command: `go build -o server ./cmd/server`
- Start command: `./server`
- `DATABASE_URL`: the Render database's internal connection URL. This overrides `POSTGRES_*`; its URL query parameters, including `sslmode` if supplied, are passed through to `pgx`.
- `PORT`: supplied by Render; the server listens on it (and defaults to `8080` for local use).
- `JWT_SECRET`: a private random value of at least 32 bytes.
- `CORS_ALLOWED_ORIGIN`: the exact production Vercel origin, such as `https://your-marketplace.vercel.app`, without a trailing slash.

The existing local `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_SSLMODE`, `POSTGRES_DB`, `POSTGRES_USER`, and `POSTGRES_PASSWORD` configuration remains available when `DATABASE_URL` is unset. Apply migrations `001` through `009` once, in numeric order, to the Render database before serving requests, using a migration runner with authorized database access. Do not run the rollback-only `_test.sql` files or the sample seed containing fake digital keys against production. Checkout is simulation-only, processes no payment, and can return only fake `FAKE-KEY-` test codes; it is not suitable for real commerce.

To remove the sample banner's remote image URL from an already deployed database, run `backend/seeds/006_banner_css_background.sql` once using an authorized database client. The script is idempotent and only clears `image_url` for the seeded sample banner; the homepage displays a CSS gradient instead. This repository change does not apply the script to any hosted database.

### Vercel frontend

Create a Vercel project with root directory `frontend`, build command `npm run build`, and output directory `dist` (framework preset: Vite). Set `VITE_API_URL` in the Vercel Production environment to the public HTTPS URL of the Render web service, for example `https://your-api.onrender.com`. Production builds fail when this variable is missing; local development retains the localhost default. `frontend/vercel.json` rewrites client-side routes to the SPA entry point.

The backend permits only the single exact origin in `CORS_ALLOWED_ORIGIN`. Verify the Vercel production URL exactly matches that value; other origins, including Vercel preview URLs, are rejected unless the configured origin is deliberately changed. The CORS tests cover the configured HTTPS origin and reject other origins.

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
| `POST /api/checkout` | Bearer token | Create a simulated EUR order using only fake `FAKE-KEY-` test keys; no payment is processed. Requires an `Idempotency-Key` UUID header. |
| `GET /api/orders` | Bearer token | List only the authenticated user's orders and purchased keys. |

Login tokens expire after one hour and use the user ID as the JWT subject. Send protected requests with `Authorization: Bearer <access_token>`. Checkout accepts `{"items":[{"offer_id":1,"quantity":1}]}` with a unique UUID in the `Idempotency-Key` header; the body is limited to 16 KiB, at most 20 distinct offers are allowed, and quantity is limited to 10 per offer. Repeating the same user's key and cart returns the original order and keys (`200`); reusing that key for different cart contents returns `409`. The key is serialized in the existing database transaction and uniquely constrained per user. Checkout uses current EUR offer prices and only unassigned `FAKE-KEY-` test keys inside a transaction; it does not process payments and must not be used for real sales. Order history reports the stored purchase prices.

## Tests

From the `backend` directory, run the Go unit and package tests and static analysis:

```powershell
go test ./...
go vet ./...
```

PostgreSQL integration tests are opt-in. They run only when the corresponding variables are set: `PRODUCT_STOCK_TEST_DATABASE_URL`, `CHECKOUT_TEST_DATABASE_URL`, and `ORDERS_TEST_DATABASE_URL`. Use a dedicated, disposable database: the tests create and clean up fixture rows, and require the seeded products and offers as stable test data. From the repository root, create the database, apply all nine migrations in the order above (change the migration loop's `-d app` argument to `-d app_test`), then apply all five seed scripts in order:

```powershell
docker compose exec -T db createdb -U app app_test

Get-ChildItem .\backend\seeds\*.sql |
  Where-Object { $_.Name -notmatch '_test\.sql$' } |
  Sort-Object Name |
  ForEach-Object {
    Write-Host "Applying test seed $($_.Name)"
    Get-Content -Raw $_.FullName | docker compose exec -T db psql -v ON_ERROR_STOP=1 -U app -d app_test
    if ($LASTEXITCODE -ne 0) { throw "Test seed failed: $($_.Name)" }
  }
```

Applying migrations without seeds is insufficient for the integration tests. After seeding, from `backend` set the variables and run the suite:

```powershell
$testURL = "postgres://app:change-me@localhost:5433/app_test?sslmode=disable"
$env:PRODUCT_STOCK_TEST_DATABASE_URL = $testURL
$env:CHECKOUT_TEST_DATABASE_URL = $testURL
$env:ORDERS_TEST_DATABASE_URL = $testURL
go test ./...
```

Do not point integration tests at production or data you cannot afford to modify. The SQL test scripts under `migrations` and `seeds` provide additional database constraint and seed assertions.