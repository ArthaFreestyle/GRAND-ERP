package entity

import "time"

// Statuses of siplah_pengajuan. MENGIRIM is committed before the request leaves, so a row
// found there later is one whose answer never arrived.
const (
	SiplahPengajuanAntre    = "ANTRE"
	SiplahPengajuanMengirim = "MENGIRIM"
	SiplahPengajuanTerkirim = "TERKIRIM"
	SiplahPengajuanGagal    = "GAGAL"
)

// KanalSiplahTokoladang is this channel's value in product_kanal.kanal.
const KanalSiplahTokoladang = "SIPLAH_TOKOLADANG"

// SiplahPengajuan maps siplah_pengajuan: what SIPLah Tokoladang requires to create one
// product and product itself does not know, because it is this channel's own.
type SiplahPengajuan struct {
	IDProduct    int64
	IDKategori   int64
	IDEtalase    *int64
	IDPajak      int
	QtyTersedia  int64 // storefront figure, never stock
	Ketersediaan string
	MinPesan     int64
	IsBekas      bool
	IsOngkir     bool
	Status       string
	PesanGagal   *string
	DikirimAt    *time.Time
	CreatedAt    time.Time
	CreatedBy    int64
	UpdatedAt    time.Time
	UpdatedBy    *int64

	// Not columns. Filled by the list query.
	KodeBarang   string
	NamaProduct  string
	NamaKategori string
	NamaEtalase  *string
	IDListing    *string
}

// SiplahEtalase is one of the seller's storefront shelves (the portal's merchant storage),
// mirrored as is.
type SiplahEtalase struct {
	ID   int64
	Nama string
}

// SiplahKategori maps siplah_kategori; both fields are SIPLah's.
type SiplahKategori struct {
	ID   int64
	Nama string
}

// SiplahCalonProduk is the product side of one submission, read fresh each time so a
// price or name changed while queued is the one sent.
type SiplahCalonProduk struct {
	IDProduct  int64
	KodeBarang string
	Nama       string
	IsAktif    bool
	Satuan     string
	Harga      *string // price in force for the base unit, nil when there is none

	ProductSpesifikasi

	Tertaut bool // already has a listing on this channel
}
