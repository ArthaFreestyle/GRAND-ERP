package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	deskripsi, nol, berat, ya, tidak := " Deskripsi ", int64(0), int64(250), true, false

	return model.ProductSpesifikasi{
		Deskripsi: &deskripsi, BeratGram: &berat, PanjangCM: &berat, LebarCM: &berat, TinggiCM: &nol,
		IsDomestik: &ya, IsUMKM: &tidak,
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
		p.Deskripsi != "Deskripsi" || p.BeratGram != 250 || p.TinggiCM != 0 || !p.IsDomestik || p.IsUMKM || p.Garansi != "" {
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

	p := ubah(`{"berat_gram": null, "deskripsi": "  ", "garansi": "1 tahun"}`)
	if p.BeratGram != nil || p.Deskripsi != nil || p.Garansi == nil || *p.Garansi != "1 tahun" {
		t.Errorf("after clearing: %+v", p.ProductSpesifikasi)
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
