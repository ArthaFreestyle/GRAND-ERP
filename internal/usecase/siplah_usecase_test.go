package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
	"time"

	"Arthafreestyle/ERP/internal/entity"
	"Arthafreestyle/ERP/internal/repository"
	"Arthafreestyle/ERP/internal/usecase"

	"github.com/sirupsen/logrus"
)

type siplahGatewayPalsu struct {
	aktif       bool
	galatCek    error
	galatLogin  error
	jumlahLogin int
	halaman     [][]entity.SiplahProduct
	// galatHalaman fails the page after the last one, i.e. midway through a walk.
	galatHalaman error
	// dibuat records every product sent; galatBuat fails the one with that SKU.
	dibuat    []repository.SiplahProdukBaru
	galatBuat map[string]error
	// diunggah records every upload as "nama mime bytes"; galatUnggah fails them all.
	diunggah    []string
	galatUnggah error
	// dinonaktifkan records every status change as "id status"; galatStatus fails that id.
	dinonaktifkan []string
	galatStatus   map[int64]error
	etalase       []entity.SiplahEtalase
}

func (g *siplahGatewayPalsu) DaftarEtalase(context.Context) ([]entity.SiplahEtalase, error) {
	return g.etalase, nil
}

func (g *siplahGatewayPalsu) UbahStatusProduk(_ context.Context, id int64, status string) error {
	g.dinonaktifkan = append(g.dinonaktifkan, fmt.Sprintf("%d %s", id, status))

	return g.galatStatus[id]
}

func (g *siplahGatewayPalsu) UnggahGambar(_ context.Context, nama, mime string, isi []byte) (string, error) {
	g.diunggah = append(g.diunggah, fmt.Sprintf("%s %s %d", nama, mime, len(isi)))
	if g.galatUnggah != nil {
		return "", g.galatUnggah
	}

	return fmt.Sprintf("merchant/1/product/%d.jpg", len(g.diunggah)), nil
}

func (g *siplahGatewayPalsu) BuatProduk(_ context.Context, p *repository.SiplahProdukBaru) (*entity.SiplahProduct, error) {
	g.dibuat = append(g.dibuat, *p)
	if err := g.galatBuat[p.SKU]; err != nil {
		return nil, err
	}

	listing := produkSiplah(1000+int64(len(g.dibuat)), p.Harga)
	listing.Nama = p.Nama

	return &listing, nil
}

func (g *siplahGatewayPalsu) DaftarProduk(_ context.Context, halaman int) ([]entity.SiplahProduct, error) {
	if halaman > len(g.halaman) {
		return nil, g.galatHalaman
	}

	return g.halaman[halaman-1], nil
}

func (g *siplahGatewayPalsu) SesiAktif(context.Context) (bool, error) { return g.aktif, g.galatCek }

func (g *siplahGatewayPalsu) Login(context.Context, string, string) (*repository.SiplahAkun, error) {
	g.jumlahLogin++
	if g.galatLogin != nil {
		return nil, g.galatLogin
	}
	g.aktif = true

	return &repository.SiplahAkun{ID: 1}, nil
}

func sinkronSiplah(g *siplahGatewayPalsu) *usecase.SiplahUseCase {
	return sinkronSiplahDi(g, os.TempDir())
}

// sinkronSiplahDi reads pictures from dir, which must be the app's own dokumenDir for a
// test whose products have any.
func sinkronSiplahDi(g *siplahGatewayPalsu, dir string) *usecase.SiplahUseCase {
	storage, err := repository.NewLocalDokumenStorage(dir)
	if err != nil {
		panic(err)
	}

	log := logrus.New()
	log.SetOutput(io.Discard)

	return usecase.NewSiplahUseCase(
		testDB, log, g, repository.NewSiplahProductRepository(),
		repository.NewSiplahPengajuanRepository(), "a@b.c", "rahasia", true, time.Millisecond,
		repository.NewProductGambarRepository(), storage,
	)
}

func TestSiplahSinkronMemakaiUlangSesi(t *testing.T) {
	requireDB(t)

	g := &siplahGatewayPalsu{}
	uc := sinkronSiplah(g)

	for range 3 {
		if _, err := uc.Sinkron(context.Background()); err != nil {
			t.Fatalf("sinkron: %v", err)
		}
	}

	if g.jumlahLogin != 1 {
		t.Errorf("logged in %d times, want 1", g.jumlahLogin)
	}

	g.aktif = false // the session expired on their side
	if _, err := uc.Sinkron(context.Background()); err != nil {
		t.Fatalf("sinkron: %v", err)
	}
	if g.jumlahLogin != 2 {
		t.Errorf("logged in %d times, want 2", g.jumlahLogin)
	}
}

func TestSiplahSinkronMeneruskanGalat(t *testing.T) {
	g := &siplahGatewayPalsu{galatLogin: repository.ErrSiplahKredensialDitolak}
	if _, err := sinkronSiplah(g).Sinkron(context.Background()); !errors.Is(err, repository.ErrSiplahKredensialDitolak) {
		t.Errorf("err = %v", err)
	}

	// An outage is not an expired session, so it must not trigger a login.
	g = &siplahGatewayPalsu{galatCek: errors.New("timeout")}
	if _, err := sinkronSiplah(g).Sinkron(context.Background()); err == nil || g.jumlahLogin != 0 {
		t.Errorf("err = %v, logins = %d", err, g.jumlahLogin)
	}
}

func produkSiplah(id int64, harga string) entity.SiplahProduct {
	return entity.SiplahProduct{
		ID: id, Nama: "BUKU", Jenis: "Buku", Harga: harga,
		QtyTersedia: 1, Ketersediaan: "ready stock", Status: "available",
	}
}

func TestSiplahSinkronProduk(t *testing.T) {
	requireDB(t)
	truncateMaster(t)

	hargaTersimpan := func(id int64) string {
		t.Helper()

		var harga string
		if err := testDB.QueryRow(`SELECT harga::TEXT FROM siplah_product WHERE id = $1`, id).Scan(&harga); err != nil {
			t.Fatalf("read product %d: %v", id, err)
		}

		return harga
	}

	// Product 2 shows up on both pages, as it does when a listing is added mid-walk.
	g := &siplahGatewayPalsu{halaman: [][]entity.SiplahProduct{
		{produkSiplah(3, "300"), produkSiplah(2, "200")},
		{produkSiplah(2, "200"), produkSiplah(1, "100.50")},
	}}
	uc := sinkronSiplah(g)

	if n, err := uc.Sinkron(context.Background()); err != nil || n != 3 {
		t.Fatalf("first sync: n=%d err=%v", n, err)
	}
	if got := hargaTersimpan(1); got != "100.50" {
		t.Errorf("harga = %s", got)
	}

	// The oldest listing changes price and product 3 disappears from the portal.
	g.halaman = [][]entity.SiplahProduct{{produkSiplah(2, "200"), produkSiplah(1, "150")}}
	if n, err := uc.Sinkron(context.Background()); err != nil || n != 2 {
		t.Fatalf("second sync: n=%d err=%v", n, err)
	}
	if got := hargaTersimpan(1); got != "150.00" {
		t.Errorf("harga after resync = %s", got)
	}

	var tertinggal int64
	if err := testDB.QueryRow(`SELECT id FROM siplah_product
		WHERE disinkronkan_at < (SELECT MAX(disinkronkan_at) FROM siplah_product)`).Scan(&tertinggal); err != nil || tertinggal != 3 {
		t.Errorf("stale product = %d, err %v; want 3", tertinggal, err)
	}

	// A walk that breaks halfway must leave the stored rows alone.
	g.halaman = [][]entity.SiplahProduct{{produkSiplah(1, "999")}}
	g.galatHalaman = errors.New("timeout")
	if _, err := uc.Sinkron(context.Background()); err == nil {
		t.Error("expected an error")
	}
	if got := hargaTersimpan(1); got != "150.00" {
		t.Errorf("a failed walk wrote harga = %s", got)
	}
}
