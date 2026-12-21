package model

import "time"

type SiplahKategoriResponse struct {
	ID   int64  `json:"id"`
	Nama string `json:"nama"`
}

type SiplahEtalaseResponse struct {
	ID   int64  `json:"id"`
	Nama string `json:"nama"`
}

type ListSiplahKategoriRequest struct {
	PageRequest
	Search string `query:"search" validate:"max=200"`
}

// AjukanSiplahRequest queues up to 120 products, the limit SIPLah's own bulk form has.
type AjukanSiplahRequest struct {
	Items   []SiplahPengajuanItem `json:"items" validate:"required,min=1,max=120,dive"`
	ActorID int64                 `json:"-"`
}

// SiplahPengajuanItem is the part of their template row product does not already hold. The numbers and flags are pointers
// because 0 and false are real answers that must not be mistaken for a field left out.
type SiplahPengajuanItem struct {
	IDProduct    int64  `json:"id_product" validate:"required,min=1"`
	IDKategori   int64  `json:"id_kategori" validate:"required,min=1"`
	IDEtalase    *int64 `json:"id_etalase" validate:"omitempty,min=1"` // nil: no shelf
	IDPajak      *int   `json:"id_pajak" validate:"required,min=0,max=26,ne=24"`
	QtyTersedia  *int64 `json:"qty_tersedia" validate:"required,min=0"`
	Ketersediaan string `json:"ketersediaan" validate:"required,oneof=TERSEDIA PREORDER"`
	MinPesan     int64  `json:"min_pesan" validate:"required,min=1"`
	IsBekas      *bool  `json:"is_bekas" validate:"required"`
	IsOngkir     *bool  `json:"is_ongkir" validate:"required"`
}

type ListSiplahPengajuanRequest struct {
	PageRequest
	Search string `query:"search" validate:"max=200"`
	Status string `query:"status" validate:"omitempty,oneof=ANTRE MENGIRIM TERKIRIM GAGAL"`
}

type HapusSiplahPengajuanRequest struct {
	IDProduct int64 `validate:"min=1"`
}

type SiplahPengajuanResponse struct {
	IDProduct    int64      `json:"id_product"`
	KodeBarang   string     `json:"kode_barang"`
	NamaProduct  string     `json:"nama_product"`
	IDKategori   int64      `json:"id_kategori"`
	NamaKategori string     `json:"nama_kategori"`
	IDEtalase    *int64     `json:"id_etalase"`
	NamaEtalase  *string    `json:"nama_etalase"`
	IDPajak      int        `json:"id_pajak"`
	QtyTersedia  int64      `json:"qty_tersedia"`
	Ketersediaan string     `json:"ketersediaan"`
	MinPesan     int64      `json:"min_pesan"`
	IsBekas      bool       `json:"is_bekas"`
	IsOngkir     bool       `json:"is_ongkir"`
	Status       string     `json:"status"`
	PesanGagal   *string    `json:"pesan_gagal"`
	IDListing    *string    `json:"id_listing"`
	DikirimAt    *time.Time `json:"dikirim_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
