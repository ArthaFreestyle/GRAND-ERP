package usecase_test

import (
	"bytes"
	"io"
	"sync"
	"testing"

	"Arthafreestyle/ERP/internal/model"
)

// produkGambar creates a product with nothing but what a picture needs to hang off.
func produkGambar(t *testing.T, testApp *app, actor int64, kode string) int64 {
	t.Helper()

	var idSatuan int64
	if err := testDB.QueryRow(
		`INSERT INTO satuan (nama) VALUES ($1) RETURNING id`, "satuan "+kode,
	).Scan(&idSatuan); err != nil {
		t.Fatalf("create satuan: %v", err)
	}

	product, err := testApp.product.Create(ctx(), &model.CreateProductRequest{
		KodeBarang: kode, Nama: "Produk " + kode, IDSatuanDasar: idSatuan, ActorID: actor,
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}

	return product.ID
}

func unggahGambar(testApp *app, actor, idProduct int64, isi []byte) (*model.ProductGambarResponse, error) {
	return testApp.gambar.Upload(ctx(), &model.UploadProductGambarRequest{
		IDProduct: idProduct, NamaAsli: "../foto.png", Berkas: bytes.NewReader(isi),
		UkuranDilaporkan: int64(len(isi)), ActorID: actor,
	})
}

// periksaThumbnail asserts what GET /product/{id} reports: 0 means no thumbnail.
func periksaThumbnail(t *testing.T, testApp *app, idProduct, want int64, jumlah int) {
	t.Helper()

	product, err := testApp.product.Get(ctx(), &model.GetProductRequest{ID: idProduct})
	if err != nil {
		t.Fatalf("get product: %v", err)
	}

	var got int64
	if product.Thumbnail != nil {
		got = *product.Thumbnail
	}
	if got != want {
		t.Errorf("thumbnail = %d, want %d", got, want)
	}

	if product.Gambar == nil || len(*product.Gambar) != jumlah {
		t.Fatalf("gambar = %+v, want %d", product.Gambar, jumlah)
	}
	for _, g := range *product.Gambar {
		if g.IsThumbnail != (g.ID == want) {
			t.Errorf("gambar %d is_thumbnail = %v", g.ID, g.IsThumbnail)
		}
	}
}

func TestProductGambarThumbnailMengikutiGambar(t *testing.T) {
	testApp := newApp(t)
	actor := testActor(t)
	produk := produkGambar(t, testApp, actor, "GBR-1")

	periksaThumbnail(t, testApp, produk, 0, 0)

	a, err := unggahGambar(testApp, actor, produk, isiPNG)
	if err != nil {
		t.Fatalf("upload a: %v", err)
	}
	b, err := unggahGambar(testApp, actor, produk, isiJPEG)
	if err != nil {
		t.Fatalf("upload b: %v", err)
	}
	periksaThumbnail(t, testApp, produk, a.ID, 2)

	if _, err := testApp.gambar.SetThumbnail(ctx(), &model.SetProductThumbnailRequest{
		IDProduct: produk, IDGambar: b.ID, ActorID: actor,
	}); err != nil {
		t.Fatalf("set thumbnail: %v", err)
	}
	periksaThumbnail(t, testApp, produk, b.ID, 2)

	_, isi, err := testApp.gambar.Isi(ctx(), &model.ProductGambarRequest{IDProduct: produk, IDGambar: b.ID, ActorID: actor})
	if err != nil {
		t.Fatalf("isi: %v", err)
	}
	got, _ := io.ReadAll(isi)
	_ = isi.Close()
	if !bytes.Equal(got, isiJPEG) {
		t.Error("stored bytes differ from the upload")
	}

	// Deleting the thumbnail hands the role over; deleting the last clears it.
	for _, langkah := range []struct {
		hapus, thumbnail int64
		sisa             int
	}{{b.ID, a.ID, 1}, {a.ID, 0, 0}} {
		if _, err := testApp.gambar.Hapus(ctx(), &model.ProductGambarRequest{
			IDProduct: produk, IDGambar: langkah.hapus, ActorID: actor,
		}); err != nil {
			t.Fatalf("hapus %d: %v", langkah.hapus, err)
		}
		periksaThumbnail(t, testApp, produk, langkah.thumbnail, langkah.sisa)

		if sisa := berkasTersimpan(t, testApp.dokumenDir); len(sisa) != langkah.sisa {
			t.Errorf("files left = %v, want %d", sisa, langkah.sisa)
		}
	}
}

func TestProductGambarPenolakanTidakMeninggalkanBerkas(t *testing.T) {
	testApp := newApp(t)
	actor := testActor(t)
	produk := produkGambar(t, testApp, actor, "GBR-1")

	terlaluBesar := append(append([]byte{}, isiPNG...), make([]byte, testMaxUkuranDokumen)...)

	for nama, isi := range map[string][]byte{
		"pdf": isiPDF, "html": isiHTML, "kosong": {}, "terlalu besar": terlaluBesar,
	} {
		if _, err := unggahGambar(testApp, actor, produk, isi); err == nil {
			t.Errorf("%s accepted", nama)
		}
	}

	// A lying size header must not get past the limit on the stream itself.
	if _, err := testApp.gambar.Upload(ctx(), &model.UploadProductGambarRequest{
		IDProduct: produk, NamaAsli: "a.png", Berkas: bytes.NewReader(terlaluBesar),
		UkuranDilaporkan: 1, ActorID: actor,
	}); err == nil {
		t.Error("oversized stream accepted")
	}

	if _, err := unggahGambar(testApp, actor, 999999, isiPNG); err == nil {
		t.Error("unknown product accepted")
	}

	if sisa := berkasTersimpan(t, testApp.dokumenDir); len(sisa) != 0 {
		t.Errorf("rejected uploads left %v", sisa)
	}
}

func TestProductGambarProdukLainDitolak(t *testing.T) {
	testApp := newApp(t)
	actor := testActor(t)
	produk := produkGambar(t, testApp, actor, "GBR-1")
	lain := produkGambar(t, testApp, actor, "GBR-2")

	g, err := unggahGambar(testApp, actor, produk, isiPNG)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	if _, err := testApp.gambar.SetThumbnail(ctx(), &model.SetProductThumbnailRequest{
		IDProduct: lain, IDGambar: g.ID, ActorID: actor,
	}); err == nil {
		t.Error("another product's picture accepted as thumbnail")
	}
	if _, err := testApp.gambar.Hapus(ctx(), &model.ProductGambarRequest{
		IDProduct: lain, IDGambar: g.ID, ActorID: actor,
	}); err == nil {
		t.Error("deleted a picture through another product")
	}

	// The same rule, held by the database when the usecase is bypassed.
	if _, err := testDB.Exec(`UPDATE product SET thumbnail = $1 WHERE id = $2`, g.ID, lain); err == nil {
		t.Error("product_thumbnail_fkey let a foreign picture through")
	}
}

// Parallel uploads must neither pass the cap together nor leave the thumbnail unset.
func TestProductGambarUnggahBersamaanMenghormatiBatas(t *testing.T) {
	testApp := newApp(t)
	actor := testActor(t)
	produk := produkGambar(t, testApp, actor, "GBR-1")

	var wg sync.WaitGroup
	for range 13 {
		wg.Go(func() {
			_, _ = unggahGambar(testApp, actor, produk, isiPNG)
		})
	}
	wg.Wait()

	product, err := testApp.product.Get(ctx(), &model.GetProductRequest{ID: produk})
	if err != nil {
		t.Fatalf("get product: %v", err)
	}
	if len(*product.Gambar) != 10 || product.Thumbnail == nil {
		t.Errorf("gambar = %d, thumbnail = %v", len(*product.Gambar), product.Thumbnail)
	}
	if sisa := berkasTersimpan(t, testApp.dokumenDir); len(sisa) != 10 {
		t.Errorf("%d files on disk, want 10", len(sisa))
	}
}
