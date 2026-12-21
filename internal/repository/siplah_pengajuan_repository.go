package repository

import (
	"context"
	"fmt"
	"time"

	"Arthafreestyle/ERP/internal/entity"
)

// SiplahPengajuanRepository owns siplah_pengajuan, siplah_kategori, and this channel's
// rows in product_kanal. It reads siplah_etalase, which the worker's mirror writes.
type SiplahPengajuanRepository struct{}

func NewSiplahPengajuanRepository() *SiplahPengajuanRepository {
	return &SiplahPengajuanRepository{}
}

const siplahPengajuanColumns = `
	a.id_product, a.id_kategori, a.id_etalase, a.id_pajak, a.qty_tersedia, a.ketersediaan,
	a.min_pesan, a.is_bekas, a.is_ongkir,
	a.status, a.pesan_gagal, a.dikirim_at, a.created_at, a.created_by, a.updated_at, a.updated_by`

func siplahPengajuanTujuan(a *entity.SiplahPengajuan) []any {
	return []any{
		&a.IDProduct, &a.IDKategori, &a.IDEtalase, &a.IDPajak, &a.QtyTersedia, &a.Ketersediaan,
		&a.MinPesan, &a.IsBekas, &a.IsOngkir,
		&a.Status, &a.PesanGagal, &a.DikirimAt, &a.CreatedAt, &a.CreatedBy, &a.UpdatedAt, &a.UpdatedBy,
	}
}

// Shared by COUNT and rows. Filter owns $1..$3; pagination follows.
const siplahPengajuanFrom = `
	FROM siplah_pengajuan a
	JOIN product p ON p.id = a.id_product
	JOIN siplah_kategori k ON k.id = a.id_kategori
	LEFT JOIN siplah_etalase e ON e.id = a.id_etalase
	WHERE ($1 = '' OR p.nama ILIKE '%' || $1 || '%' OR p.kode_barang ILIKE '%' || $1 || '%')
	  AND ($2 = '' OR a.status = $2)
	  AND ($3::BIGINT[] IS NULL OR a.id_product = ANY($3))`

// Search lists submissions, newest first. A nil ids means "every product".
func (r *SiplahPengajuanRepository) Search(ctx context.Context, db DBTX, search, status string, ids []int64, limit, offset int) ([]entity.SiplahPengajuan, int64, error) {
	search = EscapeLike(search)

	var total int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*)`+siplahPengajuanFrom, search, status, ids).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count siplah_pengajuan: %w", err)
	}

	// A product may hold several listings, hence a scalar subquery rather than a join that
	// would multiply rows.
	const query = `SELECT ` + siplahPengajuanColumns + `, p.kode_barang, p.nama, k.nama, e.nama,
		(SELECT MIN(l.id_listing) FROM product_kanal l
		 WHERE l.id_product = a.id_product AND l.kanal = $6)` +
		siplahPengajuanFrom + ` ORDER BY a.created_at DESC, a.id_product LIMIT $4 OFFSET $5`

	rows, err := db.QueryContext(ctx, query, search, status, ids, limit, offset, entity.KanalSiplahTokoladang)
	if err != nil {
		return nil, 0, fmt.Errorf("select siplah_pengajuan: %w", err)
	}
	defer rows.Close()

	list := []entity.SiplahPengajuan{}

	for rows.Next() {
		var a entity.SiplahPengajuan
		if err := rows.Scan(append(siplahPengajuanTujuan(&a), &a.KodeBarang, &a.NamaProduct, &a.NamaKategori, &a.NamaEtalase, &a.IDListing)...); err != nil {
			return nil, 0, fmt.Errorf("scan siplah_pengajuan: %w", err)
		}

		list = append(list, a)
	}

	return list, total, rows.Err()
}

func (r *SiplahPengajuanRepository) SearchKategori(ctx context.Context, db DBTX, search string, limit, offset int) ([]entity.SiplahKategori, int64, error) {
	const dari = ` FROM siplah_kategori WHERE ($1 = '' OR nama ILIKE '%' || $1 || '%')`

	search = EscapeLike(search)

	var total int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*)`+dari, search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count siplah_kategori: %w", err)
	}

	rows, err := db.QueryContext(ctx, `SELECT id, nama`+dari+` ORDER BY nama, id LIMIT $2 OFFSET $3`, search, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("select siplah_kategori: %w", err)
	}
	defer rows.Close()

	list := []entity.SiplahKategori{}

	for rows.Next() {
		var k entity.SiplahKategori
		if err := rows.Scan(&k.ID, &k.Nama); err != nil {
			return nil, 0, fmt.Errorf("scan siplah_kategori: %w", err)
		}

		list = append(list, k)
	}

	return list, total, rows.Err()
}

// FindEtalase lists the shelves the last sync saw, by name. A shelf gone from the portal is
// left out: a product sent to it would be refused.
func (r *SiplahPengajuanRepository) FindEtalase(ctx context.Context, db DBTX) ([]entity.SiplahEtalase, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, nama FROM siplah_etalase
		WHERE disinkronkan_at = (SELECT MAX(disinkronkan_at) FROM siplah_etalase)
		ORDER BY lower(nama), id`)
	if err != nil {
		return nil, fmt.Errorf("select siplah_etalase: %w", err)
	}
	defer rows.Close()

	list := []entity.SiplahEtalase{}

	for rows.Next() {
		var e entity.SiplahEtalase
		if err := rows.Scan(&e.ID, &e.Nama); err != nil {
			return nil, fmt.Errorf("scan siplah_etalase: %w", err)
		}

		list = append(list, e)
	}

	return list, rows.Err()
}

// FindKategoriBatch maps the ids that exist to their names; an absent key is unknown.
func (r *SiplahPengajuanRepository) FindKategoriBatch(ctx context.Context, db DBTX, ids []int64) (map[int64]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, nama FROM siplah_kategori WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("select siplah_kategori batch: %w", err)
	}
	defer rows.Close()

	hasil := make(map[int64]string, len(ids))

	for rows.Next() {
		var id int64
		var nama string
		if err := rows.Scan(&id, &nama); err != nil {
			return nil, fmt.Errorf("scan siplah_kategori batch: %w", err)
		}

		hasil[id] = nama
	}

	return hasil, rows.Err()
}

// FindCalonBatch reads the product side of many submissions at once. tanggal picks the
// price in force; product_harga_jual_no_overlap makes it at most one row.
func (r *SiplahPengajuanRepository) FindCalonBatch(ctx context.Context, db DBTX, ids []int64, tanggal time.Time) (map[int64]entity.SiplahCalonProduk, error) {
	const query = `
		SELECT p.id, p.kode_barang, p.nama, p.is_aktif, s.nama, h.harga::TEXT,
		       EXISTS (SELECT 1 FROM product_kanal l WHERE l.id_product = p.id AND l.kanal = $3),
		       p.deskripsi, p.berat_gram, p.panjang_cm, p.lebar_cm, p.tinggi_cm,
		       p.is_domestik, p.is_umkm, p.garansi, p.merek
		FROM product p
		JOIN satuan s ON s.id = p.id_satuan_dasar
		LEFT JOIN product_harga_jual h
			ON h.id_product = p.id AND h.id_satuan = p.id_satuan_dasar
			AND h.berlaku_dari <= $2 AND (h.berlaku_sampai IS NULL OR h.berlaku_sampai > $2)
		WHERE p.id = ANY($1)`

	rows, err := db.QueryContext(ctx, query, ids, tanggal, entity.KanalSiplahTokoladang)
	if err != nil {
		return nil, fmt.Errorf("select calon siplah: %w", err)
	}
	defer rows.Close()

	hasil := make(map[int64]entity.SiplahCalonProduk, len(ids))

	for rows.Next() {
		var c entity.SiplahCalonProduk
		if err := rows.Scan(
			&c.IDProduct, &c.KodeBarang, &c.Nama, &c.IsAktif, &c.Satuan, &c.Harga, &c.Tertaut,
			&c.Deskripsi, &c.BeratGram, &c.PanjangCM, &c.LebarCM, &c.TinggiCM,
			&c.IsDomestik, &c.IsUMKM, &c.Garansi, &c.Merek,
		); err != nil {
			return nil, fmt.Errorf("scan calon siplah: %w", err)
		}

		hasil[c.IDProduct] = c
	}

	return hasil, rows.Err()
}

// Simpan queues a submission, or replaces one that has not left yet. False means the
// existing row is already being sent or was sent, and nothing was written.
func (r *SiplahPengajuanRepository) Simpan(ctx context.Context, db DBTX, a *entity.SiplahPengajuan) (bool, error) {
	const query = `
		INSERT INTO siplah_pengajuan (
			id_product, id_kategori, id_pajak, qty_tersedia, ketersediaan,
			min_pesan, is_bekas, is_ongkir, created_by, id_etalase
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (id_product) DO UPDATE SET
			id_kategori  = EXCLUDED.id_kategori,
			id_etalase   = EXCLUDED.id_etalase,
			id_pajak     = EXCLUDED.id_pajak,
			qty_tersedia = EXCLUDED.qty_tersedia,
			ketersediaan = EXCLUDED.ketersediaan,
			min_pesan    = EXCLUDED.min_pesan,
			is_bekas     = EXCLUDED.is_bekas,
			is_ongkir    = EXCLUDED.is_ongkir,
			status       = 'ANTRE',
			pesan_gagal  = NULL,
			updated_by   = EXCLUDED.created_by
		WHERE siplah_pengajuan.status IN ('ANTRE', 'GAGAL')`

	res, err := db.ExecContext(ctx, query,
		a.IDProduct, a.IDKategori, a.IDPajak, a.QtyTersedia, a.Ketersediaan,
		a.MinPesan, a.IsBekas, a.IsOngkir, a.CreatedBy, a.IDEtalase,
	)
	if err != nil {
		return false, fmt.Errorf("simpan siplah_pengajuan: %w", err)
	}

	n, err := res.RowsAffected()

	return n == 1, err
}

// Hapus withdraws a submission that has not left yet, and reports whether it did.
func (r *SiplahPengajuanRepository) Hapus(ctx context.Context, db DBTX, idProduct int64) (bool, error) {
	res, err := db.ExecContext(ctx,
		`DELETE FROM siplah_pengajuan WHERE id_product = $1 AND status IN ('ANTRE', 'GAGAL')`, idProduct)
	if err != nil {
		return false, fmt.Errorf("delete siplah_pengajuan: %w", err)
	}

	n, err := res.RowsAffected()

	return n == 1, err
}

// AmbilAntrean claims the oldest queued row by moving it to MENGIRIM. SKIP LOCKED is what
// keeps two workers off the same product. sql.ErrNoRows means the queue is empty.
func (r *SiplahPengajuanRepository) AmbilAntrean(ctx context.Context, db DBTX) (*entity.SiplahPengajuan, error) {
	const query = `
		UPDATE siplah_pengajuan a SET status = 'MENGIRIM', dikirim_at = now(), pesan_gagal = NULL
		WHERE a.id_product = (
			SELECT id_product FROM siplah_pengajuan WHERE status = 'ANTRE'
			ORDER BY created_at, id_product LIMIT 1 FOR UPDATE SKIP LOCKED
		)
		RETURNING ` + siplahPengajuanColumns

	a := new(entity.SiplahPengajuan)
	if err := db.QueryRowContext(ctx, query).Scan(siplahPengajuanTujuan(a)...); err != nil {
		return nil, err
	}

	return a, nil
}

// SetStatus closes a claim. Only a MENGIRIM row moves, which is all a claimer holds.
func (r *SiplahPengajuanRepository) SetStatus(ctx context.Context, db DBTX, idProduct int64, status string, pesan *string) error {
	if _, err := db.ExecContext(ctx, `
		UPDATE siplah_pengajuan SET status = $2, pesan_gagal = $3
		WHERE id_product = $1 AND status = 'MENGIRIM'`, idProduct, status, pesan); err != nil {
		return fmt.Errorf("set status siplah_pengajuan: %w", err)
	}

	return nil
}

// Tautkan records which listing a product became.
func (r *SiplahPengajuanRepository) Tautkan(ctx context.Context, db DBTX, idListing string, idProduct int64) error {
	if _, err := db.ExecContext(ctx,
		`INSERT INTO product_kanal (kanal, id_listing, id_product) VALUES ($1, $2, $3)`,
		entity.KanalSiplahTokoladang, idListing, idProduct); err != nil {
		return fmt.Errorf("insert product_kanal: %w", err)
	}

	return nil
}

// ListingPerProduk returns every SIPLah Tokoladang listing linked to each product, one
// query for a whole basket. A product with no listing is absent from the map.
func (r *SiplahPengajuanRepository) ListingPerProduk(ctx context.Context, db DBTX, ids []int64) (map[int64][]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id_product, id_listing FROM product_kanal
		WHERE kanal = $1 AND id_product = ANY($2)
		ORDER BY id_product, id_listing`, entity.KanalSiplahTokoladang, ids)
	if err != nil {
		return nil, fmt.Errorf("listing per produk: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	hasil := make(map[int64][]string)
	for rows.Next() {
		var idProduct int64
		var idListing string
		if err := rows.Scan(&idProduct, &idListing); err != nil {
			return nil, fmt.Errorf("scan listing per produk: %w", err)
		}
		hasil[idProduct] = append(hasil[idProduct], idListing)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing per produk: %w", err)
	}

	return hasil, nil
}

// TautkanTertunda settles rows stuck in MENGIRIM: the answer was lost, so the portal's
// own list decides. That list carries no SKU, so the match is an unlinked listing of the
// same name first seen after the request left. Returns how many were found and how many
// were not. Call it right after a full walk, or "not found" means nothing.
//
// The ten minutes keep it away from a request another worker still has in flight.
func (r *SiplahPengajuanRepository) TautkanTertunda(ctx context.Context, db DBTX, pesanTidakAda string) (ada, tidakAda int64, err error) {
	const tertunda = ` a.status = 'MENGIRIM' AND a.dikirim_at < now() - INTERVAL '10 minutes'`

	if _, err = db.ExecContext(ctx, `
		INSERT INTO product_kanal (kanal, id_listing, id_product)
		SELECT DISTINCT ON (a.id_product) $1::TEXT, l.id::TEXT, a.id_product
		FROM siplah_pengajuan a
		JOIN product p ON p.id = a.id_product
		JOIN siplah_product l
			ON lower(regexp_replace(btrim(l.nama), '\s+', ' ', 'g')) = lower(regexp_replace(btrim(p.nama), '\s+', ' ', 'g'))
			AND l.created_at >= a.dikirim_at
		WHERE`+tertunda+`
		  AND NOT EXISTS (SELECT 1 FROM product_kanal x WHERE x.kanal = $1 AND x.id_listing = l.id::TEXT)
		ORDER BY a.id_product, l.id
		ON CONFLICT (kanal, id_listing) DO NOTHING`, entity.KanalSiplahTokoladang); err != nil {
		return 0, 0, fmt.Errorf("tautkan siplah tertunda: %w", err)
	}

	res, err := db.ExecContext(ctx, `
		UPDATE siplah_pengajuan a SET status = 'TERKIRIM'
		WHERE`+tertunda+`
		  AND EXISTS (SELECT 1 FROM product_kanal x WHERE x.kanal = $1 AND x.id_product = a.id_product)`,
		entity.KanalSiplahTokoladang)
	if err != nil {
		return 0, 0, fmt.Errorf("selesaikan siplah tertunda: %w", err)
	}
	if ada, err = res.RowsAffected(); err != nil {
		return 0, 0, err
	}

	res, err = db.ExecContext(ctx,
		`UPDATE siplah_pengajuan a SET status = 'GAGAL', pesan_gagal = $1 WHERE`+tertunda, pesanTidakAda)
	if err != nil {
		return 0, 0, fmt.Errorf("gagalkan siplah tertunda: %w", err)
	}
	tidakAda, err = res.RowsAffected()

	return ada, tidakAda, err
}
