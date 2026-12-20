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
