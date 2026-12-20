# GRAND-ERP

An inventory-centric ERP backend for retail and distribution: purchasing, sales, stock movement, payables/receivables, and multi-outlet operations. Built with **Go + Fiber v3** on **PostgreSQL**, with hand-written SQL and no ORM.

> [!WARNING]
> The seeder installs a default superadmin, **`admin` / `admin12345`**. Change or disable it before the server is reachable by anyone else.

## Highlights

- **Append-only stock ledger.** `kartu_stok` is the single source of truth for quantity and value. A PostgreSQL trigger computes every balance using moving-average costing and rejects negative stock. Corrections are made with reversing rows, never edits.
- **Exact money arithmetic.** All money and quantities use `math/big.Rat` and are rounded once. Proportional allocations (freight, discounts, VAT) always add up to the exact total.
- **Document workflows.** Each document follows a `DRAFT → DIAJUKAN → POSTED → BATAL` state machine with row-locked transitions and per-unit numbering (`PREFIX/UNIT/YYYY/MM/NNNN`).
- **Period closing and stock-count freezes**, both enforced inside the ledger trigger, so no module can bypass them.
- **Multi-outlet scoping.** A grant is a `(role, unit_kerja)` pair, and each session acts as exactly one active grant. Writes are validated and reads are filtered against that unit.
- **Auth.** Short-lived JWT access tokens, revocable refresh tokens stored in Redis, and per-`(ip, username)` login throttling.
- **Background worker** with three daily jobs: orphan-attachment cleanup, ledger-chain reconciliation, and auto-closing forgotten attendance clock-outs. A fourth, optional SIPLah sync job mirrors the seller's product list into `siplah_product` and, when switched on, creates queued products on that storefront.
- **Optional OCR.** Gemini reads photos of supplier invoices and proposes a purchase form without writing anything.

## Modules

| Area | Modules |
|---|---|
| Master data | `satuan`, `ekspedisi`, `supplier`, `pelanggan`, `unit_kerja`, `ruang`, `role`, `user`, `product` (units, versioned selling prices, per-unit catalog) |
| Purchasing | `pembelian`, `penerimaan_susulan` (late deliveries), `retur_pembelian`, `pembayaran_utang` |
| Sales | `penjualan` (cash/credit with credit limit), `penerimaan_pembayaran` |
| Stock | `mutasi` (room-to-room transfers), `pemakaian` (internal use), `stok_opname` (physical count), `saldo_awal` (opening stock) |
| Other | `periode` (month closing), `dokumen` (file attachments), `presensi` (attendance) |
| Reports | stock per room, stock ledger history, reorder list, purchase price history, POS catalog, inventory value, gross margin, movement recap, stock health score |

Domain identifiers are kept in Indonesian (`pembelian` = purchase, `penjualan` = sale, `ruang` = room/location, `kartu_stok` = stock ledger).

**Not yet implemented:** `retur_penjualan` (sales returns). Its schema already exists; the Go layer does not.

## Tech stack

| | |
|---|---|
| Language | Go 1.25 (required by Fiber v3) |
| HTTP | [Fiber v3](https://github.com/gofiber/fiber) |
| Database | PostgreSQL 17 via `database/sql` + [pgx/v5](https://github.com/jackc/pgx) |
| Cache | Redis 7 (refresh tokens, login throttling) |
| Migrations | [golang-migrate](https://github.com/golang-migrate/migrate) |
| Config / logs | viper / logrus |
| OCR (optional) | Gemini via [google.golang.org/genai](https://pkg.go.dev/google.golang.org/genai) |

## Quick start (Docker)

```bash
cp .env.example .env        # optional, every value has a default
docker compose up -d --build
curl http://127.0.0.1:3000/health
```

Open **<http://127.0.0.1:3000>** for Swagger UI.

Compose starts PostgreSQL, Redis, migrations, seeders, the web server, and the worker, in that order. A few things to know:

- **Use `127.0.0.1`, not `localhost`.** On many Windows and macOS machines `localhost` resolves to IPv6 first, and the connection is reset.
- **PostgreSQL is published on host port `5433`**, so it doesn't clash with a local install on 5432. Change it with `POSTGRES_HOST_PORT`.
- `docker compose down -v` deletes all data, including the test database.

<details>
<summary>Common commands</summary>

```bash
docker compose logs -f web           # follow server logs
docker compose up -d --build web     # rebuild after a Go change
docker compose down                  # stop, keep data

# run migrate inside the compose network
docker compose run --rm migrate -path=/migrations \
  -database "postgres://postgres:postgres@postgres:5432/grand_erp?sslmode=disable" down 1
```
</details>

## Local development

**Prerequisites:** Go 1.25+, PostgreSQL 14+, Redis, and the `migrate` CLI built with the postgres driver:

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
```

**Configure:**

```bash
cp config.example.json config.json
openssl rand -base64 48   # paste into jwt.secret (required, at least 32 chars)
```

Every key can be overridden by an environment variable, with `.` replaced by `_` (for example `DATABASE_HOST`, `WEB_PORT`). The example config points to the compose database at `127.0.0.1:5433`.

**Migrate and seed**, if you're not using the compose database:

```bash
export DSN="postgres://postgres:PASSWORD@127.0.0.1:5432/grand_erp?sslmode=disable"
migrate -path db/migrations_postgres -database "$DSN" up
for f in db/seeder_postgres/*.sql; do psql "$DSN" -f "$f"; done
```

The seeders are idempotent. They install rooms, units of measure, the three roles (`SUPERADMIN`, `CASHIER`, `INVENTARIS`), the superadmin user, and a starter catalog of 585 products plus 453 more taken from the SIPLah storefront, all with no stock.

**Run:**

```bash
go run ./cmd/web       # HTTP server on :3000
go run ./cmd/worker    # background jobs
```

`web` and `worker` must share the same `dokumen.storage_path`.

## Testing

```bash
go build ./... && go vet ./...
go test ./...
go test ./internal/usecase -run TestPembelian -v
```

Usecase tests run against **real PostgreSQL and Redis**. Without the variables below they are skipped, not passed, so use `-v` to check. Compose already creates and migrates `grand_erp_test`:

```bash
export TEST_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:5433/grand_erp_test?sslmode=disable'
export TEST_REDIS_ADDR='127.0.0.1:6379'
go test ./...
```

## API

The contract is [`docs/openapi.yaml`](docs/openapi.yaml). It is embedded in the binary and served with Swagger UI at `/`; set `WEB_SWAGGER=false` to turn the docs off.

Every `/api/v1` route needs a bearer token, except login, refresh, and logout:

```bash
TOKEN=$(curl -s -X POST http://127.0.0.1:3000/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin12345"}' | jq -r .data.token)

curl -s http://127.0.0.1:3000/api/v1/product -H "Authorization: Bearer $TOKEN"
```

Every response uses one envelope:

```json
{
  "data": {},
  "paging": { "page": 1, "size": 20, "total_item": 5, "total_page": 1 },
  "errors": "supplier not found",
  "validation_errors": { "Nama": "required" }
}
```

Money is sent as decimal strings, never as floats.

### Authorization

Any authenticated user can read. Writes are split by data owner, and for documents that move stock, by workflow stage: the clerk drafts and submits, and the supervisor posts or voids.

| Resource | Write access |
|---|---|
| Products, units, rooms, carriers, suppliers | `INVENTARIS` |
| Customers, payments | `CASHIER` (draft) / `SUPERADMIN` (post, void) |
| Purchases, transfers, internal use, stock counts, opening stock | `INVENTARIS` (draft, submit) / `SUPERADMIN` (approve, post, void) |
| Sales | `CASHIER` (draft and post) / `SUPERADMIN` (void) |
| Period closing, users, roles | `SUPERADMIN` only (users and roles also for reading) |
| Attendance clock-in/out | any authenticated user; other people's records are `SUPERADMIN` only |

`SUPERADMIN` can do everything. The whole policy lives in one function, `setupAuthRoute` in [`internal/delivery/http/route/route.go`](internal/delivery/http/route/route.go).

## Project structure

```
cmd/web, cmd/worker      entrypoints
internal/config          wiring (viper, db, redis, fiber, Bootstrap)
internal/delivery        Fiber handlers and routes
internal/usecase         business logic and transaction boundaries
internal/repository      all SQL
internal/model           request/response DTOs, domain errors
internal/entity          table-mapped structs
db/migrations_postgres   schema
db/seeder_postgres       seed data
docs/openapi.yaml        API contract
```

Dependencies flow one way: `delivery → usecase → repository`. Handlers never touch SQL, usecases own transactions and never import Fiber, and entities never leave the usecase layer.

## Contributing

- Add a module by copying an existing one of the **same shape**: `supplier` for master data, `pembelian` for a stock-moving document, `pembayaran_utang` for money-only documents. See the template table in [CLAUDE.md](CLAUDE.md).
- Update `docs/openapi.yaml` in the same change as any route or payload change.
- Master data is retired with `is_aktif = false`, never deleted.
- Partial updates use `model.Optional[T]`, so an absent field and an explicit `null` are handled differently.

[CLAUDE.md](CLAUDE.md) records the design decisions and invariants behind each module. Read it before changing anything that writes `kartu_stok`.
