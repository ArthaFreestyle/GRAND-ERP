package model

// JenisTugasSiplahKeranjang is TugasResponse.Jenis for a SIPLah cart fill.
const JenisTugasSiplahKeranjang = "SIPLAH_KERANJANG"

// Per-item outcomes of a cart fill.
const (
	// KeranjangBelumDikirim: not sent (yet, or ever, if the task stopped first).
	KeranjangBelumDikirim = "BELUM_DIKIRIM"
	// KeranjangBerhasil: the portal confirmed it is in the cart.
	KeranjangBerhasil = "BERHASIL"
	// KeranjangDitolak: the portal read it and refused; pesan says why.
	KeranjangDitolak = "DITOLAK"
	// KeranjangTidakPasti: no answer came back, so it may or may not be in the cart.
	// Check the cart before sending it again, or it goes in twice.
	KeranjangTidakPasti = "TIDAK_PASTI"
)

// IsiKeranjangSiplahRequest asks for items to be put into a buyer's SIPLah cart, one at
// a time, in the background.
type IsiKeranjangSiplahRequest struct {
	ActorID int64 `json:"-"`
	// Cookie is the buyer's session, held in memory for this task only; never stored or
	// logged.
	Cookie CookieSiplahPembeliReq     `json:"cookie"`
	Barang []BarangKeranjangSiplahReq `json:"barang" validate:"required,min=1,max=200,dive"`
}

// CookieSiplahPembeliReq is each cookie's Value as the browser's Application → Cookies
// panel shows it, for siplah.tokoladang.co.id. X-XSRF-TOKEN is derived from xsrf_token.
type CookieSiplahPembeliReq struct {
	XSRFToken        string `json:"xsrf_token" validate:"required,max=4096"`
	APISiplahSession string `json:"api_siplah_session" validate:"required,max=4096"`
	BuyerRead        string `json:"buyer_read" validate:"max=4096"`
}

// BarangKeranjangSiplahReq names one item by exactly one of id_product (our product,
// resolved through product_kanal) or id_listing (SIPLah's product_id).
type BarangKeranjangSiplahReq struct {
	IDProduct *int64 `json:"id_product" validate:"omitempty,gt=0"`
	IDListing *int64 `json:"id_listing" validate:"omitempty,gt=0"`
	Qty       int64  `json:"qty" validate:"required,gt=0,max=1000000"`
}

// SiplahKeranjangHasil is TugasResponse.Hasil for JenisTugasSiplahKeranjang, rewritten
// after every item so a client polling mid-way sees each answer as it lands.
type SiplahKeranjangHasil struct {
	Berhasil     int                     `json:"berhasil"`
	Ditolak      int                     `json:"ditolak"`
	TidakPasti   int                     `json:"tidak_pasti"`
	BelumDikirim int                     `json:"belum_dikirim"`
	Barang       []SiplahKeranjangBarang `json:"barang"`
}

type SiplahKeranjangBarang struct {
	IDProduct *int64 `json:"id_product"`
	IDListing int64  `json:"id_listing"`
	Qty       int64  `json:"qty"`
	Status    string `json:"status"`
	Pesan     string `json:"pesan"`
}
