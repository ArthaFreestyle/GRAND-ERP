package entity

import "time"

// ProductGambar maps product_gambar: one picture of a product. The bytes live in the
// same storage as dokumen, under PathSimpan.
type ProductGambar struct {
	ID         int64
	IDProduct  int64
	NamaAsli   string
	PathSimpan string
	Mime       string
	UkuranByte int64
	CreatedAt  time.Time
	CreatedBy  int64

	// IsThumbnail is not a column; product.thumbnail is the only record of it.
	IsThumbnail bool
}
