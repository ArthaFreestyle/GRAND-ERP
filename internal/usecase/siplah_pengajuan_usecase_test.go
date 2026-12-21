package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"Arthafreestyle/ERP/internal/entity"
	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/repository"
)

const kategoriSiplahUji = 24

// produkSiplahSiap creates priced products in base unit PACK, and the one category the
// tests use.
func produkSiplahSiap(t *testing.T, testApp *app, jumlah int) (actor int64, ids []int64) {
	t.Helper()

	actor = buatUserPolos(t, testApp, "penjual")

	if _, err := testDB.Exec(`INSERT INTO siplah_kategori (id, nama) VALUES
		($1, 'Barang -> Alat Peraga Sekolah'), (200, 'Jasa -> Pulsa')`, kategoriSiplahUji); err != nil {
		t.Fatalf("kategori: %v", err)
	}

	var idSatuan int64
	if err := testDB.QueryRow(`INSERT INTO satuan (nama) VALUES ('PACK') RETURNING id`).Scan(&idSatuan); err != nil {
		t.Fatalf("satuan: %v", err)
	}

	for i := range jumlah {
		kode := fmt.Sprintf("K%d", i+1)

		p, err := testApp.product.Create(ctx(), &model.CreateProductRequest{
			KodeBarang: kode, Nama: "Produk  " + kode, IDSatuanDasar: idSatuan, ActorID: actor,
			ProductSpesifikasi: spesifikasiUji(),
		})
		if err != nil {
			t.Fatalf("product: %v", err)
		}

		if _, err := testDB.Exec(`INSERT INTO product_harga_jual (id_product, id_satuan, harga, berlaku_dari, created_by)
			VALUES ($1, $2, 99000, '2020-01-01', $3)`, p.ID, idSatuan, actor); err != nil {
			t.Fatalf("harga: %v", err)
		}

		ids = append(ids, p.ID)
	}

	return actor, ids
}

// spesifikasiUji carries a zero and a false on purpose: both are answers, not gaps.
func spesifikasiUji() model.ProductSpesifikasi {
	deskripsi, nol, berat, ya, tidak, merek := " Deskripsi ", int64(0), int64(250), true, false, " ASUS "

	return model.ProductSpesifikasi{
		Deskripsi: &deskripsi, BeratGram: &berat, PanjangCM: &berat, LebarCM: &berat, TinggiCM: &nol,
		IsDomestik: &ya, IsUMKM: &tidak, Merek: &merek,
	}
}

func itemSiplah(idProduct int64) model.SiplahPengajuanItem {
	nol, ya, tidak, pajak := int64(0), true, false, 0

	return model.SiplahPengajuanItem{
		IDProduct: idProduct, IDKategori: kategoriSiplahUji, IDPajak: &pajak,
		QtyTersedia: &nol, Ketersediaan: "TERSEDIA", MinPesan: 1,
		IsBekas: &tidak, IsOngkir: &ya,
	}
}

func ajukanSiplah(testApp *app, actor int64, items ...model.SiplahPengajuanItem) error {
	_, err := testApp.siplah.Ajukan(ctx(), &model.AjukanSiplahRequest{Items: items, ActorID: actor})

	return err
}

func statusSiplah(t *testing.T, idProduct int64) string {
	t.Helper()

	var status string
	if err := testDB.QueryRow(`SELECT status FROM siplah_pengajuan WHERE id_product = $1`, idProduct).Scan(&status); err != nil {
		t.Fatalf("status %d: %v", idProduct, err)
	}

	return status
}

func listingSiplah(t *testing.T, idProduct int64) string {
	t.Helper()

	var id string
	if err := testDB.QueryRow(`SELECT COALESCE(MIN(id_listing), '') FROM product_kanal
		WHERE id_product = $1 AND kanal = 'SIPLAH_TOKOLADANG'`, idProduct).Scan(&id); err != nil {
		t.Fatalf("listing %d: %v", idProduct, err)
	}

	return id
}

func TestSiplahAjukan(t *testing.T) {
	testApp := newApp(t)
	actor, ids := produkSiplahSiap(t, testApp, 3)

	// One bad row rejects the whole batch.
	jasa := itemSiplah(ids[1])
	jasa.IDKategori = 200
	tanpaKategori := itemSiplah(ids[1])
	tanpaKategori.IDKategori = 999
	pajakHilang := itemSiplah(ids[1])
	pajakHilang.IDPajak = nil
	pajakKosong := itemSiplah(ids[1])
	dua4 := 24 // the one gap in SIPLah's own tax list
	pajakKosong.IDPajak = &dua4

	for nama, buruk := range map[string]model.SiplahPengajuanItem{
		"jasa": jasa, "kategori": tanpaKategori, "pajak absen": pajakHilang, "pajak 24": pajakKosong,
		"ganda": itemSiplah(ids[0]), "produk": itemSiplah(999999),
	} {
		if err := ajukanSiplah(testApp, actor, itemSiplah(ids[0]), buruk); err == nil {
			t.Errorf("%s: accepted", nama)
		}
	}

	var n int
	if err := testDB.QueryRow(`SELECT count(*) FROM siplah_pengajuan`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows after rejected batches = %d, err %v", n, err)
	}

	// A product already linked on this channel is refused; a link on another one is not.
	if _, err := testDB.Exec(`INSERT INTO product_kanal (kanal, id_listing, id_product)
		VALUES ('SIPLAH_TOKOLADANG', '1', $1), ('SIPLAH_LAIN', '1', $2)`, ids[0], ids[1]); err != nil {
		t.Fatal(err)
	}
	assertKind(t, ajukanSiplah(testApp, actor, itemSiplah(ids[0])), model.KindConflict)
	if err := ajukanSiplah(testApp, actor, itemSiplah(ids[1]), itemSiplah(ids[2])); err != nil {
		t.Fatalf("ajukan: %v", err)
	}

	// Resubmitting replaces while queued, and neither edit nor delete works once it left.
	if err := ajukanSiplah(testApp, actor, itemSiplah(ids[1])); err != nil {
		t.Errorf("resubmit: %v", err)
	}
	if _, err := testDB.Exec(`UPDATE siplah_pengajuan SET status = 'MENGIRIM' WHERE id_product = $1`, ids[1]); err != nil {
		t.Fatal(err)
	}
	assertKind(t, ajukanSiplah(testApp, actor, itemSiplah(ids[1])), model.KindConflict)

	for id, want := range map[int64]bool{ids[1]: false, ids[2]: true, 999999: false} {
		err := testApp.siplah.Hapus(ctx(), &model.HapusSiplahPengajuanRequest{IDProduct: id})
		if (err == nil) != want {
			t.Errorf("hapus %d: err = %v", id, err)
		}
	}

	list, paging, err := testApp.siplah.Search(ctx(), &model.ListSiplahPengajuanRequest{Status: "MENGIRIM"})
	if err != nil || paging.TotalItem != 1 || list[0].IDProduct != ids[1] || list[0].IDListing != nil {
		t.Errorf("search = %+v, err %v", list, err)
	}
}

func TestSiplahKirimAntrean(t *testing.T) {
	testApp := newApp(t)
	actor, ids := produkSiplahSiap(t, testApp, 3)

	if err := ajukanSiplah(testApp, actor, itemSiplah(ids[0]), itemSiplah(ids[1]), itemSiplah(ids[2])); err != nil {
		t.Fatalf("ajukan: %v", err)
	}

	g := &siplahGatewayPalsu{galatBuat: map[string]error{"K2": repository.ErrSiplahProdukDitolak}}
	uc := sinkronSiplah(g)

	// Off by default means nothing leaves, whatever is queued.
	uc.KirimProduk = false
	if _, err := uc.Sinkron(context.Background()); err != nil || len(g.dibuat) != 0 {
		t.Fatalf("switched off: sent %d, err %v", len(g.dibuat), err)
	}

	// A refused product does not stop the others.
	uc.KirimProduk = true
	if _, err := uc.Sinkron(context.Background()); err != nil {
		t.Fatalf("sinkron: %v", err)
	}
	if len(g.dibuat) != 3 {
		t.Fatalf("sent %d products, want 3", len(g.dibuat))
	}
	if p := g.dibuat[0]; p.Nama != "Produk K1" || p.Harga != "99000" || p.Satuan != "PAK" || p.SKU != "K1" ||
		p.Deskripsi != "Deskripsi" || p.BeratGram != 250 || p.TinggiCM != 0 || !p.IsDomestik || p.IsUMKM || p.Garansi != "" || p.Merek != "ASUS" {
		t.Errorf("sent %+v", p)
	}
	for i, want := range []string{"TERKIRIM", "GAGAL", "TERKIRIM"} {
		if got := statusSiplah(t, ids[i]); got != want {
			t.Errorf("product %d: %s, want %s", i+1, got, want)
		}
		if linked := listingSiplah(t, ids[i]) != ""; linked != (want == "TERKIRIM") {
			t.Errorf("product %d: linked = %v", i+1, linked)
		}
	}

	// Nothing is sent twice.
	if _, err := uc.Sinkron(context.Background()); err != nil || len(g.dibuat) != 3 {
		t.Errorf("second run: sent %d in total, err %v", len(g.dibuat), err)
	}
}

func TestSiplahKirimBerhentiSaatPortalBermasalah(t *testing.T) {
	testApp := newApp(t)
	actor, ids := produkSiplahSiap(t, testApp, 3)

	if err := ajukanSiplah(testApp, actor, itemSiplah(ids[0]), itemSiplah(ids[1])); err != nil {
		t.Fatalf("ajukan: %v", err)
	}

	// Turned away at the door: certainly not created, so it goes back in the queue.
	g := &siplahGatewayPalsu{galatBuat: map[string]error{"K1": repository.ErrSiplahBelumTerkirim}}
	uc := sinkronSiplah(g)
	if _, err := uc.Sinkron(context.Background()); err == nil || len(g.dibuat) != 1 {
		t.Fatalf("sent %d, err %v; want a stop after 1", len(g.dibuat), err)
	}
	if got := statusSiplah(t, ids[0]); got != "ANTRE" {
		t.Errorf("status = %s, want ANTRE", got)
	}

	// The connection dies with the answer unknown, for both products.
	putus := errors.New("connection reset")
	g.galatBuat = map[string]error{"K1": putus, "K2": putus}
	for range 2 {
		if _, err := uc.Sinkron(context.Background()); err == nil {
			t.Fatal("expected an error")
		}
	}
	if statusSiplah(t, ids[0]) != "MENGIRIM" || statusSiplah(t, ids[1]) != "MENGIRIM" {
		t.Fatal("an unknown outcome must stay in MENGIRIM")
	}

	// K1 did reach the portal; K2 did not. An older listing of K2's name is not proof.
	g.galatBuat = nil
	terkirim := len(g.dibuat)
	if _, err := testDB.Exec(`UPDATE siplah_pengajuan SET dikirim_at = now() - INTERVAL '1 hour'`); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Exec(`INSERT INTO siplah_product
		(id, nama, jenis, harga, qty_tersedia, ketersediaan, status, kena_pajak, disinkronkan_at, created_at)
		VALUES (50, 'Produk K2', 'Non Buku', 1, 1, 'ready stock', 'available', false, now(), now() - INTERVAL '2 days')`); err != nil {
		t.Fatal(err)
	}
	k1 := produkSiplah(77, "99000")
	k1.Nama = "PRODUK K1"
	g.halaman = [][]entity.SiplahProduct{{k1}}

	if _, err := uc.Sinkron(context.Background()); err != nil {
		t.Fatalf("sinkron: %v", err)
	}
	if len(g.dibuat) != terkirim {
		t.Error("a product of unknown outcome was sent again")
	}
	if statusSiplah(t, ids[0]) != "TERKIRIM" || listingSiplah(t, ids[0]) != strconv.Itoa(77) {
		t.Errorf("K1: %s, listing %q", statusSiplah(t, ids[0]), listingSiplah(t, ids[0]))
	}
	if statusSiplah(t, ids[1]) != "GAGAL" || listingSiplah(t, ids[1]) != "" {
		t.Errorf("K2: %s, listing %q", statusSiplah(t, ids[1]), listingSiplah(t, ids[1]))
	}
}

// A field cleared after queueing must stop the product, not go out as a zero.
func TestSiplahSpesifikasiTidakLengkap(t *testing.T) {
	testApp := newApp(t)
	actor, ids := produkSiplahSiap(t, testApp, 1)

	ubah := func(body string) *model.ProductResponse {
		t.Helper()

		request := &model.UpdateProductRequest{}
		if err := json.Unmarshal([]byte(body), request); err != nil {
			t.Fatal(err)
		}
		request.ID, request.ActorID = ids[0], actor

		p, err := testApp.product.Update(ctx(), request)
		if err != nil {
			t.Fatalf("patch %s: %v", body, err)
		}

		return p
	}

	p := ubah(`{"berat_gram": null, "deskripsi": "  ", "garansi": "1 tahun", "merek": null}`)
	if p.BeratGram != nil || p.Deskripsi != nil || p.Garansi == nil || *p.Garansi != "1 tahun" {
		t.Errorf("after clearing: %+v", p.ProductSpesifikasi)
	}
	if p.Merek != nil {
		t.Errorf("merek not cleared: %q", *p.Merek)
	}
	if p.PanjangCM == nil || *p.PanjangCM != 250 || p.IsUMKM == nil || *p.IsUMKM {
		t.Errorf("untouched fields moved: %+v", p.ProductSpesifikasi)
	}

	err := ajukanSiplah(testApp, actor, itemSiplah(ids[0]))
	assertKind(t, err, model.KindInvalid)
	if !strings.Contains(err.Error(), "deskripsi, berat_gram") {
		t.Errorf("message does not name both fields: %v", err)
	}

	ubah(`{"berat_gram": 0, "deskripsi": "Ada"}`)
	if err := ajukanSiplah(testApp, actor, itemSiplah(ids[0])); err != nil {
		t.Fatalf("ajukan: %v", err)
	}

	ubah(`{"is_umkm": null}`)

	g := &siplahGatewayPalsu{}
	if _, err := sinkronSiplah(g).Sinkron(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(g.dibuat) != 0 || statusSiplah(t, ids[0]) != "GAGAL" {
		t.Errorf("sent %d, status %s; want none and GAGAL", len(g.dibuat), statusSiplah(t, ids[0]))
	}
}

// Pictures go up first, thumbnail leading, and a refused one stops only its product.
func TestSiplahKirimDenganGambar(t *testing.T) {
	testApp := newApp(t)
	actor, ids := produkSiplahSiap(t, testApp, 2)

	pertama, err := unggahGambar(testApp, actor, ids[0], isiPNG)
	if err != nil {
		t.Fatal(err)
	}
	kedua, err := unggahGambar(testApp, actor, ids[0], isiJPEG)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testApp.gambar.SetThumbnail(ctx(), &model.SetProductThumbnailRequest{
		IDProduct: ids[0], IDGambar: kedua.ID, ActorID: actor,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := unggahGambar(testApp, actor, ids[1], isiPNG); err != nil {
		t.Fatal(err)
	}

	if err := ajukanSiplah(testApp, actor, itemSiplah(ids[0])); err != nil {
		t.Fatal(err)
	}

	g := &siplahGatewayPalsu{}
	if _, err := sinkronSiplahDi(g, testApp.dokumenDir).Sinkron(context.Background()); err != nil {
		t.Fatalf("sinkron: %v", err)
	}

	want := []string{
		fmt.Sprintf("gambar-%d.jpg image/jpeg %d", kedua.ID, len(isiJPEG)),
		fmt.Sprintf("gambar-%d.png image/png %d", pertama.ID, len(isiPNG)),
	}
	if !slices.Equal(g.diunggah, want) {
		t.Errorf("uploads = %q, want %q", g.diunggah, want)
	}
	if len(g.dibuat) != 1 || !slices.Equal(g.dibuat[0].Gambar, []string{"merchant/1/product/1.jpg", "merchant/1/product/2.jpg"}) {
		t.Fatalf("created = %+v", g.dibuat)
	}

	// The second product's picture is refused, then the portal drops the connection.
	if err := ajukanSiplah(testApp, actor, itemSiplah(ids[1])); err != nil {
		t.Fatal(err)
	}
	g.galatUnggah = repository.ErrSiplahProdukDitolak
	if _, err := sinkronSiplahDi(g, testApp.dokumenDir).Sinkron(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(g.dibuat) != 1 || statusSiplah(t, ids[1]) != "GAGAL" {
		t.Fatalf("refused upload: created %d, status %s", len(g.dibuat), statusSiplah(t, ids[1]))
	}

	if err := ajukanSiplah(testApp, actor, itemSiplah(ids[1])); err != nil {
		t.Fatal(err)
	}
	g.galatUnggah = errors.New("connection reset")
	if _, err := sinkronSiplahDi(g, testApp.dokumenDir).Sinkron(context.Background()); err == nil {
		t.Fatal("expected the run to stop")
	}
	if len(g.dibuat) != 1 || statusSiplah(t, ids[1]) != "ANTRE" {
		t.Errorf("lost upload: created %d, status %s", len(g.dibuat), statusSiplah(t, ids[1]))
	}
}

// A retired product's listing is switched off once; an active product's is left alone.
func TestSiplahNonaktifkanListingProdukNonaktif(t *testing.T) {
	testApp := newApp(t)
	_, ids := produkSiplahSiap(t, testApp, 4)

	if _, err := testDB.Exec(`INSERT INTO product_kanal (kanal, id_listing, id_product) VALUES
		('SIPLAH_TOKOLADANG', '501', $1), ('SIPLAH_TOKOLADANG', '502', $2),
		('SIPLAH_TOKOLADANG', '503', $3), ('SIPLAH_TOKOLADANG', '504', $4),
		('SIPLAH_LAIN', '505', $1)`, ids[0], ids[1], ids[2], ids[3]); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Exec(`UPDATE product SET is_aktif = false WHERE id = ANY($1)`,
		[]int64{ids[0], ids[2], ids[3]}); err != nil {
		t.Fatal(err)
	}
	sudahMati := produkSiplah(503, "1000")
	sudahMati.Status = entity.SiplahStatusTidakTersedia
	// 504 is not on the portal any more, and 505 belongs to another channel.
	g := &siplahGatewayPalsu{
		halaman:     [][]entity.SiplahProduct{{produkSiplah(501, "1000"), produkSiplah(502, "1000"), sudahMati, produkSiplah(505, "1000")}},
		galatStatus: map[int64]error{},
	}
	uc := sinkronSiplah(g)
	uc.KirimProduk = false
	uc.NonaktifkanProduk = true

	if _, err := uc.Sinkron(context.Background()); err != nil {
		t.Fatalf("sinkron: %v", err)
	}
	if !slices.Equal(g.dinonaktifkan, []string{"501 unavailable"}) {
		t.Fatalf("status changes = %q", g.dinonaktifkan)
	}

	// The portal now reports it unavailable too, so the next run has nothing to do.
	g.halaman[0][0].Status = entity.SiplahStatusTidakTersedia
	g.dinonaktifkan = nil
	if _, err := uc.Sinkron(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(g.dinonaktifkan) != 0 {
		t.Errorf("switched again: %q", g.dinonaktifkan)
	}

	// A refusal is logged and skipped; a broken connection stops the run.
	g.halaman[0][0].Status = entity.SiplahStatusTersedia
	g.halaman[0][1].ID = 504
	g.galatStatus[501] = repository.ErrSiplahProdukDitolak
	g.galatStatus[504] = errors.New("connection reset")
	if _, err := uc.Sinkron(context.Background()); err == nil {
		t.Fatal("expected the run to stop")
	}
	if !slices.Equal(g.dinonaktifkan, []string{"501 unavailable", "504 unavailable"}) {
		t.Errorf("status changes = %q", g.dinonaktifkan)
	}

	uc.NonaktifkanProduk = false
	g.dinonaktifkan, g.galatStatus = nil, nil
	if _, err := uc.Sinkron(context.Background()); err != nil || len(g.dinonaktifkan) != 0 {
		t.Errorf("switch off: err %v, changes %q", err, g.dinonaktifkan)
	}
}

// A shelf is chosen from the last sync, and the one chosen is what the portal receives.
func TestSiplahEtalase(t *testing.T) {
	testApp := newApp(t)
	actor, ids := produkSiplahSiap(t, testApp, 2)

	pilih := func(id int64, etalase int64) model.SiplahPengajuanItem {
		item := itemSiplah(id)
		item.IDEtalase = &etalase

		return item
	}

	if err := ajukanSiplah(testApp, actor, pilih(ids[0], 334493)); err == nil {
		t.Fatal("shelf accepted before any sync")
	}

	g := &siplahGatewayPalsu{etalase: []entity.SiplahEtalase{{ID: 334493, Nama: "buku kelas 6"}, {ID: 369238, Nama: "Rumah tangga"}}}
	uc := sinkronSiplah(g)
	uc.KirimProduk = false
	if _, err := uc.Sinkron(context.Background()); err != nil {
		t.Fatal(err)
	}

	list, err := testApp.siplah.Etalase(ctx())
	if err != nil || len(list) != 2 || list[0].Nama != "buku kelas 6" {
		t.Fatalf("etalase = %+v, err %v", list, err)
	}

	if err := ajukanSiplah(testApp, actor, pilih(ids[0], 334493), itemSiplah(ids[1])); err != nil {
		t.Fatal(err)
	}
	antre, _, err := testApp.siplah.Search(ctx(), &model.ListSiplahPengajuanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range antre {
		if a.IDProduct == ids[0] && (a.NamaEtalase == nil || *a.NamaEtalase != "buku kelas 6") {
			t.Errorf("queued shelf = %v", a.NamaEtalase)
		}
		if a.IDProduct == ids[1] && a.IDEtalase != nil {
			t.Errorf("no shelf chosen, got %d", *a.IDEtalase)
		}
	}

	// The shelf disappears from the portal: it can no longer be chosen, but the product
	// already queued keeps it and goes out with it.
	g.etalase = g.etalase[1:]
	uc.KirimProduk = true
	if _, err := uc.Sinkron(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(g.dibuat) != 2 {
		t.Fatalf("created %d", len(g.dibuat))
	}
	for _, p := range g.dibuat {
		if p.Pengajuan.IDProduct == ids[0] && (p.Pengajuan.IDEtalase == nil || *p.Pengajuan.IDEtalase != 334493) {
			t.Errorf("sent shelf = %v", p.Pengajuan.IDEtalase)
		}
		if p.Pengajuan.IDProduct == ids[1] && p.Pengajuan.IDEtalase != nil {
			t.Errorf("unchosen shelf sent: %d", *p.Pengajuan.IDEtalase)
		}
	}

	list, _ = testApp.siplah.Etalase(ctx())
	if len(list) != 1 || list[0].ID != 369238 {
		t.Errorf("after removal = %+v", list)
	}
}
