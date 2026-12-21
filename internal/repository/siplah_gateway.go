package repository

import (
	"context"
	"errors"

	"Arthafreestyle/ERP/internal/entity"
)

// ErrSiplahKredensialDitolak means SIPLah answered the login and said no — a wrong
// email or password, not an outage. Kept apart from every other failure because the
// remedy differs: this one needs siplah.email/siplah.password fixed, while the rest
// are usually cured by the next scheduled run.
var ErrSiplahKredensialDitolak = errors.New("siplah: email atau password ditolak")

// SiplahAkun is the seller account SIPLah reports for the session in force.
type SiplahAkun struct {
	ID         int64  `json:"id"`
	MerchantID int64  `json:"merchant_id"`
	Nama       string `json:"name"`
}

// SiplahGateway is the SIPLah seller portal, an interface for the same reason
// FakturReader is one: it lives outside this process, and no usecase test may ever
// call it for real.
type SiplahGateway interface {
	// SesiAktif reports whether the session already held is still accepted. False
	// with a nil error is the ordinary "log in first" answer.
	SesiAktif(ctx context.Context) (bool, error)
	// Login opens a new session, replacing any held before. The session stays inside
	// the implementation; callers never see a cookie.
	Login(ctx context.Context, email, password string) (*SiplahAkun, error)
	// DaftarProduk returns one page of the seller's products, newest first, counting
	// from 1. The portal reports no total: an empty page is what marks the end.
	DaftarProduk(ctx context.Context, halaman int) ([]entity.SiplahProduct, error)
	// BuatProduk creates one listing on the live storefront. The error decides what may
	// happen next: ErrSiplahProdukDitolak and ErrSiplahBelumTerkirim both guarantee
	// nothing was created, and anything else means nobody knows.
	BuatProduk(ctx context.Context, p *SiplahProdukBaru) (*entity.SiplahProduct, error)
	// UnggahGambar uploads one picture and returns the portal's own path for it, which
	// BuatProduk then names. An upload creates no product, so whatever goes wrong here
	// the product may be sent again; ErrSiplahProdukDitolak means this file was refused.
	UnggahGambar(ctx context.Context, nama, mime string, isi []byte) (string, error)
	// UbahStatusProduk sets a listing's status on the storefront, e.g. "unavailable".
	// Setting the status it already has changes nothing, so a retry is always safe.
	UbahStatusProduk(ctx context.Context, idListing int64, status string) error
	// DaftarEtalase lists every storefront shelf the seller has; the portal does not page it.
	DaftarEtalase(ctx context.Context) ([]entity.SiplahEtalase, error)
}

// ErrSiplahProdukDitolak means the portal read this product and refused it. Sending the
// same data again would be refused again.
var ErrSiplahProdukDitolak = errors.New("siplah: produk ditolak")

// ErrSiplahBelumTerkirim means the request was turned away before the product was looked
// at: an expired session, a rate limit. Safe to send again later.
var ErrSiplahBelumTerkirim = errors.New("siplah: produk belum terkirim")

// SiplahProdukBaru is one product to create, in this system's vocabulary. Turning it into
// the portal's own field names and flags is the client's job.
type SiplahProdukBaru struct {
	SKU    string
	Nama   string
	Harga  string // whole rupiah, e.g. "99000"
	Satuan string // one of the portal's units, e.g. "PCS"

	Deskripsi  string
	BeratGram  int64
	PanjangCM  int64
	LebarCM    int64
	TinggiCM   int64
	IsDomestik bool
	IsUMKM     bool
	Garansi    string // empty when there is none
	Merek      string // empty when there is none

	// Gambar holds portal paths from UnggahGambar, the listing's main picture first.
	// Empty means the listing goes up without pictures.
	Gambar []string

	Pengajuan entity.SiplahPengajuan
}
