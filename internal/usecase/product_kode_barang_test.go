package usecase_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"Arthafreestyle/ERP/internal/model"

	"github.com/jackc/pgx/v5/stdlib"
)

func gantiKode(testApp *app, actor, id int64, kode *string) (*model.ProductResponse, error) {
	return testApp.product.Update(ctx(), &model.UpdateProductRequest{
		ID:         id,
		ActorID:    actor,
		KodeBarang: model.Optional[string]{Present: true, Value: kode},
	})
}

func TestProductGantiKodeBarang(t *testing.T) {
	testApp := newApp(t)
	actor, pcs, _ := productFixture(t, testApp)

	buat := func(kode, nama string) *model.ProductResponse {
		p, err := testApp.product.Create(ctx(), &model.CreateProductRequest{
			ActorID: actor, KodeBarang: kode, Nama: nama, IDSatuanDasar: pcs,
		})
		if err != nil {
			t.Fatalf("create product %s: %v", kode, err)
		}

		return p
	}

	pensil := buat("SIPLAH-1", "Pensil 2B")
	buku := buat("ABC-1", "Buku Tulis")

	// Leading zeros are part of a barcode.
	hasil, err := gantiKode(testApp, actor, pensil.ID, ptr("000899"))
	if err != nil {
		t.Fatalf("ganti kode: %v", err)
	}
	if hasil.KodeBarang != "000899" || hasil.Nama != "Pensil 2B" {
		t.Errorf("hasil = {%q, %q}, want {000899, Pensil 2B}", hasil.KodeBarang, hasil.Nama)
	}

	// Its own code is not a clash, in any case.
	if _, err := gantiKode(testApp, actor, pensil.ID, ptr("000899")); err != nil {
		t.Errorf("kode sendiri ditolak: %v", err)
	}
	if _, err := gantiKode(testApp, actor, buku.ID, ptr("abc-1")); err != nil {
		t.Errorf("kode sendiri beda huruf ditolak: %v", err)
	}

	// Another product's code is, and the refusal names that product — on create too.
	assertMenyebut := func(err error, potongan ...string) {
		t.Helper()
		assertKind(t, err, model.KindConflict)
		for _, p := range potongan {
			if !strings.Contains(err.Error(), p) {
				t.Errorf("pesan %q tidak menyebut %q", err.Error(), p)
			}
		}
	}

	_, err = gantiKode(testApp, actor, pensil.ID, ptr("ABC-1"))
	assertMenyebut(err, "Buku Tulis", "id "+strconv.FormatInt(buku.ID, 10))

	if _, err := testApp.product.Update(ctx(), &model.UpdateProductRequest{
		ID: buku.ID, ActorID: actor, IsAktif: model.Optional[bool]{Present: true, Value: ptr(false)},
	}); err != nil {
		t.Fatalf("nonaktifkan: %v", err)
	}

	_, err = testApp.product.Create(ctx(), &model.CreateProductRequest{
		ActorID: actor, KodeBarang: "abc-1", Nama: "Buku Lagi", IDSatuanDasar: pcs,
	})
	assertMenyebut(err, "Buku Tulis", "nonaktif")

	// NOT NULL, and POST's `required` refuses an empty one; POST's max applies as well.
	_, err = gantiKode(testApp, actor, pensil.ID, nil)
	assertKind(t, err, model.KindInvalid)
	_, err = gantiKode(testApp, actor, pensil.ID, ptr(""))
	assertKind(t, err, model.KindInvalid)
	if _, err = gantiKode(testApp, actor, pensil.ID, ptr(strings.Repeat("9", 65))); err == nil {
		t.Error("kode 65 karakter diterima")
	}

	_, err = gantiKode(testApp, actor, 999_999, ptr("BEBAS"))
	assertKind(t, err, model.KindNotFound)
}

// The pre-check cannot stop two requests that race for one free code; the loser must still
// get a 409 naming the winner rather than a 500.
func TestProductGantiKodeBarangBersamaan(t *testing.T) {
	testApp := newApp(t)
	actor, pcs, _ := productFixture(t, testApp)

	const jumlah = 8

	ids := make([]int64, jumlah)
	for i := range ids {
		p, err := testApp.product.Create(ctx(), &model.CreateProductRequest{
			ActorID: actor, KodeBarang: "K-" + strconv.Itoa(i), Nama: "Barang " + strconv.Itoa(i), IDSatuanDasar: pcs,
		})
		if err != nil {
			t.Fatalf("create product: %v", err)
		}
		ids[i] = p.ID
	}

	galat := make([]error, jumlah)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, galat[i] = gantiKode(testApp, actor, ids[i], ptr("899"))
		}()
	}
	wg.Wait()

	lolos := 0
	for _, err := range galat {
		if err == nil {
			lolos++
			continue
		}
		assertKind(t, err, model.KindConflict)
		if !strings.Contains(err.Error(), "Barang ") {
			t.Errorf("pesan %q tidak menyebut pemenangnya", err.Error())
		}
	}
	if lolos != 1 {
		t.Errorf("%d request lolos, want 1", lolos)
	}
}

// jalankanSeeder runs the real seeder files the way the compose `seed` service does: in
// order, in one session. 001 is left out because it only needs rooms, and 008 because it
// only fills siplah_kategori.
func jalankanSeeder(t *testing.T) {
	t.Helper()

	conn, err := testDB.Conn(ctx())
	if err != nil {
		t.Fatalf("conn: %v", err)
	}
	defer func() {
		_ = conn.Close()
	}()

	for _, berkas := range []string{
		"002_satuan.sql", "003_role.sql", "004_superadmin.sql",
		"005_product.sql", "006_product_siplah.sql", "007_product_siplah_link.sql",
	} {
		isi, err := os.ReadFile(filepath.Join("..", "..", "db", "seeder_postgres", berkas))
		if err != nil {
			t.Fatalf("baca %s: %v", berkas, err)
		}

		// Through the raw connection: a file is many statements, which database/sql cannot send.
		if err := conn.Raw(func(driver any) error {
			_, err := driver.(*stdlib.Conn).Conn().PgConn().Exec(ctx(), string(isi)).ReadAll()
			return err
		}); err != nil {
			t.Fatalf("seed %s: %v", berkas, err)
		}
	}
}

// The seed service runs on every `docker compose up`. A product whose code was changed
// must not come back under its old one, and nothing attached to it may move.
func TestSeederTidakMembuatUlangProdukYangGantiKode(t *testing.T) {
	testApp := newApp(t)
	if _, err := testDB.Exec(`INSERT INTO unit_kerja (kode, nama) VALUES ('PUSAT', 'Pusat')`); err != nil {
		t.Fatalf("unit_kerja: %v", err)
	}

	jalankanSeeder(t)

	// Everything the product seeders write except the code itself, as one fingerprint.
	const sidik = `
		SELECT (SELECT count(*) FROM product),
			md5(concat(
				(SELECT string_agg(concat_ws('|', id, nama, id_satuan_dasar), ';' ORDER BY id) FROM product),
				(SELECT string_agg(concat_ws('|', id, id_product, id_satuan, faktor), ';' ORDER BY id) FROM product_satuan),
				(SELECT string_agg(concat_ws('|', id, id_product, harga, berlaku_dari, berlaku_sampai), ';' ORDER BY id) FROM product_harga_jual),
				(SELECT string_agg(concat_ws('|', id_product, id_unit_kerja), ';' ORDER BY id_product, id_unit_kerja) FROM product_unit_kerja),
				(SELECT string_agg(concat_ws('|', kanal, id_listing, id_product), ';' ORDER BY kanal, id_listing) FROM product_kanal)))`

	baca := func() (jumlah int, hash string) {
		t.Helper()
		if err := testDB.QueryRow(sidik).Scan(&jumlah, &hash); err != nil {
			t.Fatalf("sidik: %v", err)
		}

		return jumlah, hash
	}

	idDari := func(kode string) (id int64) {
		t.Helper()
		if err := testDB.QueryRow(`SELECT id FROM product WHERE kode_barang = $1`, kode).Scan(&id); err != nil {
			t.Fatalf("produk %s: %v", kode, err)
		}

		return id
	}

	jumlahAwal, sidikAwal := baca()
	if jumlahAwal != 585+453 {
		t.Fatalf("seed dari kosong = %d produk, want %d", jumlahAwal, 585+453)
	}

	var actor int64
	if err := testDB.QueryRow(`SELECT id FROM users WHERE username = 'admin'`).Scan(&actor); err != nil {
		t.Fatalf("admin: %v", err)
	}

	umum, siplah := idDari("000000000101"), idDari("SIPLAH-19107262")
	for _, ganti := range []struct {
		id   int64
		kode string
	}{
		// Twice, because the trace must keep the first code and not the one in between.
		{umum, "SEMENTARA"}, {umum, "0089912345"}, {siplah, "0089900001"},
	} {
		if _, err := gantiKode(testApp, actor, ganti.id, &ganti.kode); err != nil {
			t.Fatalf("ganti kode %d: %v", ganti.id, err)
		}
	}

	jalankanSeeder(t)

	if jumlah, hash := baca(); jumlah != jumlahAwal || hash != sidikAwal {
		t.Errorf("sesudah seed ulang: %d produk, berubah = %v; want %d dan tidak berubah", jumlah, hash != sidikAwal, jumlahAwal)
	}
	if idDari("0089912345") != umum || idDari("0089900001") != siplah {
		t.Error("kode baru tidak lagi menunjuk produk semula")
	}

	// An abandoned code is free for another product, which the seeder must then leave
	// alone, and a listing that lost its pair still goes to the code's first owner.
	if _, err := testApp.product.Create(ctx(), &model.CreateProductRequest{
		ActorID: actor, KodeBarang: "SIPLAH-19107262", Nama: "Barang Lain", IDSatuanDasar: idSatuan(t, "PCS"),
	}); err != nil {
		t.Fatalf("pakai ulang kode: %v", err)
	}
	lain := idDari("SIPLAH-19107262")
	if _, err := testDB.Exec(`DELETE FROM product_kanal WHERE id_listing = '19107262'`); err != nil {
		t.Fatalf("lepas pasangan: %v", err)
	}

	jalankanSeeder(t)

	var hargaLain, tertaut int64
	if err := testDB.QueryRow(`
		SELECT (SELECT count(*) FROM product_harga_jual WHERE id_product = $1),
			(SELECT id_product FROM product_kanal WHERE id_listing = '19107262')`, lain).Scan(&hargaLain, &tertaut); err != nil {
		t.Fatalf("periksa produk pemakai ulang: %v", err)
	}
	if hargaLain != 0 {
		t.Error("seeder memberi harga pada produk lain yang memakai kode lama")
	}
	if tertaut != siplah {
		t.Errorf("listing 19107262 menunjuk produk %d, want %d", tertaut, siplah)
	}
}

func idSatuan(t *testing.T, nama string) (id int64) {
	t.Helper()
	if err := testDB.QueryRow(`SELECT id FROM satuan WHERE nama = $1`, nama).Scan(&id); err != nil {
		t.Fatalf("satuan %s: %v", nama, err)
	}

	return id
}
