package repository

import (
	"context"
	"fmt"

	"Arthafreestyle/ERP/internal/entity"
)

// SiplahProductRepository owns siplah_product, the local mirror of the portal's list.
type SiplahProductRepository struct{}

func NewSiplahProductRepository() *SiplahProductRepository {
	return &SiplahProductRepository{}
}

// UpsertEtalase writes one shelf, stamped like Upsert with the transaction's start.
func (r *SiplahProductRepository) UpsertEtalase(ctx context.Context, db DBTX, e *entity.SiplahEtalase) error {
	if _, err := db.ExecContext(ctx, `
		INSERT INTO siplah_etalase (id, nama, disinkronkan_at) VALUES ($1, $2, now())
		ON CONFLICT (id) DO UPDATE SET nama = EXCLUDED.nama, disinkronkan_at = EXCLUDED.disinkronkan_at`,
		e.ID, e.Nama); err != nil {
		return fmt.Errorf("upsert siplah etalase %d: %w", e.ID, err)
	}

	return nil
}

// FindTertautNonaktif lists the listings still available on the storefront whose product
// we have retired. Only listings present in the last walk count: one that has gone from
// the portal has nothing left to switch off, and its status here is stale.
func (r *SiplahProductRepository) FindTertautNonaktif(ctx context.Context, db DBTX, batas int) ([]int64, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT sp.id
		FROM siplah_product sp
		JOIN product_kanal pk ON pk.kanal = $1 AND pk.id_listing = sp.id::TEXT
		JOIN product p ON p.id = pk.id_product
		WHERE NOT p.is_aktif
		  AND sp.status = $2
		  AND sp.disinkronkan_at = (SELECT MAX(disinkronkan_at) FROM siplah_product)
		ORDER BY sp.id
		LIMIT $3`,
		entity.KanalSiplahTokoladang, entity.SiplahStatusTersedia, batas)
	if err != nil {
		return nil, fmt.Errorf("select siplah listing nonaktif: %w", err)
	}
	defer rows.Close()

	var ids []int64

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan siplah listing nonaktif: %w", err)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate siplah listing nonaktif: %w", err)
	}

	return ids, nil
}

// SetStatus records a status the portal has just confirmed, so the listing is not
// switched again before the next walk.
func (r *SiplahProductRepository) SetStatus(ctx context.Context, db DBTX, id int64, status string) error {
	if _, err := db.ExecContext(ctx, `UPDATE siplah_product SET status = $2 WHERE id = $1`, id, status); err != nil {
		return fmt.Errorf("update siplah product %d status: %w", id, err)
	}

	return nil
}

// Upsert writes one listing. disinkronkan_at is now(), which PostgreSQL fixes at the
// start of the transaction, so every row of one sync carries the same instant.
func (r *SiplahProductRepository) Upsert(ctx context.Context, db DBTX, p *entity.SiplahProduct) error {
	const query = `
		INSERT INTO siplah_product (
			id, nama, jenis, harga,
			harga_zona_1, harga_zona_2, harga_zona_3, harga_zona_4, harga_zona_5a, harga_zona_5b,
			qty_tersedia, ketersediaan, status, kena_pajak,
			id_katalog, path_gambar, catatan_admin, disinkronkan_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, now())
		ON CONFLICT (id) DO UPDATE SET
			nama            = EXCLUDED.nama,
			jenis           = EXCLUDED.jenis,
			harga           = EXCLUDED.harga,
			harga_zona_1    = EXCLUDED.harga_zona_1,
			harga_zona_2    = EXCLUDED.harga_zona_2,
			harga_zona_3    = EXCLUDED.harga_zona_3,
			harga_zona_4    = EXCLUDED.harga_zona_4,
			harga_zona_5a   = EXCLUDED.harga_zona_5a,
			harga_zona_5b   = EXCLUDED.harga_zona_5b,
			qty_tersedia    = EXCLUDED.qty_tersedia,
			ketersediaan    = EXCLUDED.ketersediaan,
			status          = EXCLUDED.status,
			kena_pajak      = EXCLUDED.kena_pajak,
			id_katalog      = EXCLUDED.id_katalog,
			path_gambar     = EXCLUDED.path_gambar,
			catatan_admin   = EXCLUDED.catatan_admin,
			disinkronkan_at = EXCLUDED.disinkronkan_at`

	if _, err := db.ExecContext(ctx, query,
		p.ID, p.Nama, p.Jenis, p.Harga,
		p.HargaZona1, p.HargaZona2, p.HargaZona3, p.HargaZona4, p.HargaZona5A, p.HargaZona5B,
		p.QtyTersedia, p.Ketersediaan, p.Status, p.KenaPajak,
		p.IDKatalog, p.PathGambar, p.CatatanAdmin,
	); err != nil {
		return fmt.Errorf("upsert siplah product %d: %w", p.ID, err)
	}

	return nil
}
