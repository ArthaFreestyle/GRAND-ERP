package model

import (
	"io"
	"time"
)

// ProductGambarResponse is one picture's metadata. The bytes are served by
// GET /api/v1/product/{id}/gambar/{id_gambar}.
type ProductGambarResponse struct {
	ID          int64     `json:"id"`
	IDProduct   int64     `json:"id_product"`
	NamaAsli    string    `json:"nama_asli"`
	Mime        string    `json:"mime"`
	UkuranByte  int64     `json:"ukuran_byte"`
	IsThumbnail bool      `json:"is_thumbnail"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   int64     `json:"created_by"`
}

// UploadProductGambarRequest carries one multipart part, the shape
// UploadDokumenRequest uses and for the same reasons.
type UploadProductGambarRequest struct {
	IDProduct        int64     `json:"-" validate:"required,gt=0"`
	NamaAsli         string    `json:"nama_asli" validate:"required,max=255"`
	Berkas           io.Reader `json:"-" validate:"-"`
	UkuranDilaporkan int64     `json:"-"`
	ActorID          int64     `json:"-" validate:"required,gt=0"`
}

// ProductGambarRequest names one picture of one product, from the path.
type ProductGambarRequest struct {
	IDProduct int64 `json:"-" validate:"required,gt=0"`
	IDGambar  int64 `json:"-" validate:"required,gt=0"`
	ActorID   int64 `json:"-" validate:"required,gt=0"`
}

// SetProductThumbnailRequest picks which existing picture represents the product.
type SetProductThumbnailRequest struct {
	IDProduct int64 `json:"-" validate:"required,gt=0"`
	IDGambar  int64 `json:"id_gambar" validate:"required,gt=0"`
	ActorID   int64 `json:"-" validate:"required,gt=0"`
}
