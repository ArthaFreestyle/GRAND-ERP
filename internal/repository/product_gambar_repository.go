package repository

import (
	"context"
	"fmt"

	"Arthafreestyle/ERP/internal/entity"
)

// ProductGambarRepository owns product_gambar and the product.thumbnail pointer into it.
type ProductGambarRepository struct{}

func NewProductGambarRepository() *ProductGambarRepository {
	return &ProductGambarRepository{}
}

// productGambarSelect derives is_thumbnail from product.thumbnail. The COALESCE matters:
// comparing against a NULL thumbnail yields NULL, which does not scan into a bool.
const productGambarSelect = `
	SELECT g.id, g.id_product, g.nama_asli, g.path_simpan, g.mime, g.ukuran_byte,
	       g.created_at, g.created_by, COALESCE(p.thumbnail = g.id, false)
	FROM product_gambar g
	JOIN product p ON p.id = g.id_product`

func scanProductGambar(row interface{ Scan(...any) error }, g *entity.ProductGambar) error {
	return row.Scan(
		&g.ID, &g.IDProduct, &g.NamaAsli, &g.PathSimpan, &g.Mime, &g.UkuranByte,
		&g.CreatedAt, &g.CreatedBy, &g.IsThumbnail,
	)
}

// LockProduct serialises every change to one product's pictures, so the count limit and
// the choice of thumbnail cannot be decided twice at once. It yields sql.ErrNoRows for an
// unknown product.
//
// NO KEY UPDATE rather than UPDATE: a plain FOR UPDATE would also block every document
// posting this product, whose foreign keys take FOR KEY SHARE on the same row.
func (r *ProductGambarRepository) LockProduct(ctx context.Context, db DBTX, idProduct int64) error {
	var id int64

	return db.QueryRowContext(
		ctx, `SELECT id FROM product WHERE id = $1 FOR NO KEY UPDATE`, idProduct,
	).Scan(&id)
}

func (r *ProductGambarRepository) Create(ctx context.Context, db DBTX, g *entity.ProductGambar) error {
	const query = `
		INSERT INTO product_gambar (id_product, nama_asli, path_simpan, mime, ukuran_byte, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at`

	if err := db.QueryRowContext(
		ctx, query, g.IDProduct, g.NamaAsli, g.PathSimpan, g.Mime, g.UkuranByte, g.CreatedBy,
	).Scan(&g.ID, &g.CreatedAt); err != nil {
		return fmt.Errorf("insert product_gambar: %w", err)
	}

	return nil
}

// FindByID returns sql.ErrNoRows when the picture is absent or belongs to another product.
func (r *ProductGambarRepository) FindByID(ctx context.Context, db DBTX, idProduct, id int64) (*entity.ProductGambar, error) {
	g := new(entity.ProductGambar)

	row := db.QueryRowContext(ctx, productGambarSelect+` WHERE g.id_product = $1 AND g.id = $2`, idProduct, id)
	if err := scanProductGambar(row, g); err != nil {
		return nil, err
	}

	return g, nil
}

// FindByProduct lists a product's pictures in upload order. Never nil. No pagination:
// the usecase caps how many a product may have.
func (r *ProductGambarRepository) FindByProduct(ctx context.Context, db DBTX, idProduct int64) ([]entity.ProductGambar, error) {
	rows, err := db.QueryContext(ctx, productGambarSelect+` WHERE g.id_product = $1 ORDER BY g.id`, idProduct)
	if err != nil {
		return nil, fmt.Errorf("select product_gambar: %w", err)
	}
	defer rows.Close()

	list := []entity.ProductGambar{}

	for rows.Next() {
		var g entity.ProductGambar
		if err := scanProductGambar(rows, &g); err != nil {
			return nil, fmt.Errorf("scan product_gambar: %w", err)
		}

		list = append(list, g)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate product_gambar: %w", err)
	}

	return list, nil
}

// SetThumbnail points the product at one of its pictures; nil clears it.
func (r *ProductGambarRepository) SetThumbnail(ctx context.Context, db DBTX, idProduct int64, idGambar *int64, actorID int64) error {
	if _, err := db.ExecContext(
		ctx, `UPDATE product SET thumbnail = $2, updated_by = $3 WHERE id = $1`, idProduct, idGambar, actorID,
	); err != nil {
		return fmt.Errorf("set product thumbnail: %w", err)
	}

	return nil
}

// Delete removes the row. The thumbnail must already point elsewhere, or
// product_thumbnail_fkey refuses.
func (r *ProductGambarRepository) Delete(ctx context.Context, db DBTX, id int64) error {
	if _, err := db.ExecContext(ctx, `DELETE FROM product_gambar WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete product_gambar: %w", err)
	}

	return nil
}
