package usecase_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"Arthafreestyle/ERP/internal/config"
	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/repository"
	"Arthafreestyle/ERP/internal/usecase"

	"github.com/sirupsen/logrus"
)

// cookieLaravelUji is shaped like a Laravel encrypted cookie, which is all the session
// check looks at.
func cookieLaravelUji(isi string) string {
	return base64.StdEncoding.EncodeToString([]byte(`{"iv":"aXY=","value":"` + isi + `","mac":"bWFj"}`))
}

var cookiePembeliUji = model.CookieSiplahPembeliReq{
	XSRFToken: cookieLaravelUji("xsrf"), APISiplahSession: cookieLaravelUji("sesi"),
}

// keranjangPalsu answers per listing: an error when jawab names one, success otherwise.
type keranjangPalsu struct {
	jawab   map[int64]error
	dikirim []int64
}

func (k *keranjangPalsu) TambahKeranjang(_ context.Context, _ *repository.SesiPembeliSiplah, idListing, _ int64) (string, error) {
	k.dikirim = append(k.dikirim, idListing)
	if err := k.jawab[idListing]; err != nil {
		return "", err
	}

	return "1 produk berhasil ditambahkan ke keranjang.", nil
}

// keranjangUji runs the background part in place, so a test reads the finished task
// straight after Isi returns.
func keranjangUji(gateway repository.SiplahPembeliGateway) *usecase.SiplahKeranjangUseCase {
	log := logrus.New()
	log.SetLevel(logrus.PanicLevel)

	u := usecase.NewSiplahKeranjangUseCase(
		testDB, log, config.NewValidator(), gateway, repository.NewSiplahPengajuanRepository(),
		repository.NewTugasRepository(testRedis), time.Millisecond, time.Second,
	)
	u.Latar = func(f func()) { f() }

	return u
}

func barangListing(ids ...int64) []model.BarangKeranjangSiplahReq {
	barang := make([]model.BarangKeranjangSiplahReq, len(ids))
	for i := range ids {
		barang[i] = model.BarangKeranjangSiplahReq{IDListing: &ids[i], Qty: 1}
	}

	return barang
}

func hasilKeranjang(t *testing.T, tugas *model.TugasResponse) model.SiplahKeranjangHasil {
	t.Helper()

	var hasil model.SiplahKeranjangHasil
	if err := json.Unmarshal(tugas.Hasil, &hasil); err != nil {
		t.Fatalf("hasil: %v", err)
	}

	return hasil
}

func statusBarang(hasil model.SiplahKeranjangHasil) []string {
	s := make([]string, len(hasil.Barang))
	for i, b := range hasil.Barang {
		s[i] = b.Status
	}

	return s
}

func TestSiplahKeranjangSatuPersatuSampaiSelesai(t *testing.T) {
	testApp := newApp(t)
	actor, ids := produkSiplahSiap(t, testApp, 1)

	if _, err := testDB.Exec(`INSERT INTO product_kanal (kanal, id_listing, id_product) VALUES ('SIPLAH_TOKOLADANG', '111', $1)`, ids[0]); err != nil {
		t.Fatalf("product_kanal: %v", err)
	}

	gateway := &keranjangPalsu{jawab: map[int64]error{
		333: fmt.Errorf("%w: stok tidak cukup", repository.ErrSiplahKeranjangDitolak),
	}}

	barang := append([]model.BarangKeranjangSiplahReq{{IDProduct: &ids[0], Qty: 2}}, barangListing(333, 444)...)

	awal, err := keranjangUji(gateway).Isi(ctx(), &model.IsiKeranjangSiplahRequest{
		ActorID: actor, Cookie: cookiePembeliUji, Barang: barang,
	})
	if err != nil {
		t.Fatalf("Isi: %v", err)
	}
	if awal.Status != model.TugasAntre || awal.Progress != 0 {
		t.Errorf("respons awal = %s %d%%, want ANTRE 0%%", awal.Status, awal.Progress)
	}

	// One at a time, in the order given, with id_product resolved to its listing.
	if !slices.Equal(gateway.dikirim, []int64{111, 333, 444}) {
		t.Errorf("dikirim = %v", gateway.dikirim)
	}

	tugas, err := testApp.tugas.Get(ctx(), &model.GetTugasRequest{ID: awal.ID, ActorID: actor})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if tugas.Status != model.TugasSelesai || tugas.Progress != 100 || tugas.Error != nil {
		t.Errorf("tugas = %s %d%% error=%v, want SELESAI 100%%", tugas.Status, tugas.Progress, tugas.Error)
	}

	// A refused item does not stop the rest; it is reported and the task still finishes.
	hasil := hasilKeranjang(t, tugas)
	want := []string{model.KeranjangBerhasil, model.KeranjangDitolak, model.KeranjangBerhasil}
	if !slices.Equal(statusBarang(hasil), want) {
		t.Errorf("status = %v, want %v", statusBarang(hasil), want)
	}
	if hasil.Berhasil != 2 || hasil.Ditolak != 1 || hasil.BelumDikirim != 0 {
		t.Errorf("hitungan = %+v", hasil)
	}
	if hasil.Barang[0].IDListing != 111 || hasil.Barang[0].Qty != 2 {
		t.Errorf("barang pertama = %+v", hasil.Barang[0])
	}
}

func TestSiplahKeranjangBerhentiSaatSesiDitolak(t *testing.T) {
	testApp := newApp(t)
	actor := buatUserPolos(t, testApp, "kasir")

	gateway := &keranjangPalsu{jawab: map[int64]error{
		2: fmt.Errorf("%w: 401", repository.ErrSiplahSesiPembeliDitolak),
	}}

	awal, err := keranjangUji(gateway).Isi(ctx(), &model.IsiKeranjangSiplahRequest{
		ActorID: actor, Cookie: cookiePembeliUji, Barang: barangListing(1, 2, 3),
	})
	if err != nil {
		t.Fatalf("Isi: %v", err)
	}

	// Nothing after a refused session can succeed, so nothing after it is sent.
	if !slices.Equal(gateway.dikirim, []int64{1, 2}) {
		t.Errorf("dikirim = %v", gateway.dikirim)
	}

	tugas, err := testApp.tugas.Get(ctx(), &model.GetTugasRequest{ID: awal.ID, ActorID: actor})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if tugas.Status != model.TugasGagal || tugas.Error == nil {
		t.Fatalf("tugas = %s error=%v, want GAGAL with a reason", tugas.Status, tugas.Error)
	}

	hasil := hasilKeranjang(t, tugas)
	want := []string{model.KeranjangBerhasil, model.KeranjangBelumDikirim, model.KeranjangBelumDikirim}
	if !slices.Equal(statusBarang(hasil), want) {
		t.Errorf("status = %v, want %v", statusBarang(hasil), want)
	}
	if hasil.BelumDikirim != 2 {
		t.Errorf("belum_dikirim = %d, want 2", hasil.BelumDikirim)
	}
}

func TestSiplahKeranjangBerhentiSetelahBeberapaTanpaJawaban(t *testing.T) {
	testApp := newApp(t)
	actor := buatUserPolos(t, testApp, "kasir")

	putus := fmt.Errorf("siplah pembeli: tambah keranjang: timeout")
	gateway := &keranjangPalsu{jawab: map[int64]error{1: putus, 2: putus, 3: putus}}

	awal, err := keranjangUji(gateway).Isi(ctx(), &model.IsiKeranjangSiplahRequest{
		ActorID: actor, Cookie: cookiePembeliUji, Barang: barangListing(1, 2, 3, 4),
	})
	if err != nil {
		t.Fatalf("Isi: %v", err)
	}

	tugas, _ := testApp.tugas.Get(ctx(), &model.GetTugasRequest{ID: awal.ID, ActorID: actor})
	hasil := hasilKeranjang(t, tugas)

	want := []string{model.KeranjangTidakPasti, model.KeranjangTidakPasti, model.KeranjangTidakPasti, model.KeranjangBelumDikirim}
	if tugas.Status != model.TugasGagal || !slices.Equal(statusBarang(hasil), want) {
		t.Errorf("tugas = %s, status = %v, want GAGAL %v", tugas.Status, statusBarang(hasil), want)
	}
}

func TestSiplahKeranjangMenolakPermintaanSebelumMulai(t *testing.T) {
	testApp := newApp(t)
	actor, ids := produkSiplahSiap(t, testApp, 2)

	// ids[0] has two listings, ids[1] none.
	if _, err := testDB.Exec(`INSERT INTO product_kanal (kanal, id_listing, id_product) VALUES
		('SIPLAH_TOKOLADANG', '221', $1), ('SIPLAH_TOKOLADANG', '222', $1)`, ids[0]); err != nil {
		t.Fatalf("product_kanal: %v", err)
	}

	listing := int64(9)
	cases := map[string]*model.IsiKeranjangSiplahRequest{
		"cookie tanpa sesi":     {Cookie: model.CookieSiplahPembeliReq{XSRFToken: cookieLaravelUji("x"), APISiplahSession: " "}, Barang: barangListing(1)},
		"cookie bukan laravel":  {Cookie: model.CookieSiplahPembeliReq{XSRFToken: cookieLaravelUji("x"), APISiplahSession: "abc"}, Barang: barangListing(1)},
		"dua pengenal":          {Cookie: cookiePembeliUji, Barang: []model.BarangKeranjangSiplahReq{{IDProduct: &ids[0], IDListing: &listing, Qty: 1}}},
		"tanpa pengenal":        {Cookie: cookiePembeliUji, Barang: []model.BarangKeranjangSiplahReq{{Qty: 1}}},
		"listing ganda":         {Cookie: cookiePembeliUji, Barang: barangListing(5, 5)},
		"produk banyak listing": {Cookie: cookiePembeliUji, Barang: []model.BarangKeranjangSiplahReq{{IDProduct: &ids[0], Qty: 1}}},
		"produk belum tertaut":  {Cookie: cookiePembeliUji, Barang: []model.BarangKeranjangSiplahReq{{IDProduct: &ids[1], Qty: 1}}},
	}

	gateway := &keranjangPalsu{}
	for nama, req := range cases {
		t.Run(nama, func(t *testing.T) {
			req.ActorID = actor
			_, err := keranjangUji(gateway).Isi(ctx(), req)
			assertKind(t, err, model.KindInvalid)
		})
	}

	// A basket with one bad line is refused whole: nothing at all was sent.
	if len(gateway.dikirim) != 0 {
		t.Errorf("dikirim = %v, want nothing", gateway.dikirim)
	}
}

func TestSiplahKeranjangSatuTugasPerUser(t *testing.T) {
	testApp := newApp(t)
	actor := buatUserPolos(t, testApp, "kasir")

	u := keranjangUji(&keranjangPalsu{})

	var tertunda func()
	u.Latar = func(f func()) { tertunda = f }

	pertama, err := u.Isi(ctx(), &model.IsiKeranjangSiplahRequest{ActorID: actor, Cookie: cookiePembeliUji, Barang: barangListing(1)})
	if err != nil {
		t.Fatalf("Isi pertama: %v", err)
	}

	_, err = u.Isi(ctx(), &model.IsiKeranjangSiplahRequest{ActorID: actor, Cookie: cookiePembeliUji, Barang: barangListing(2)})
	assertKind(t, err, model.KindConflict)

	// Finishing the first frees the slot.
	tertunda()

	u.Latar = func(f func()) { f() }
	if _, err := u.Isi(ctx(), &model.IsiKeranjangSiplahRequest{ActorID: actor, Cookie: cookiePembeliUji, Barang: barangListing(2)}); err != nil {
		t.Fatalf("Isi setelah yang pertama selesai: %v", err)
	}

	if _, err := testApp.tugas.Get(ctx(), &model.GetTugasRequest{ID: pertama.ID, ActorID: actor}); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestTugasHanyaUntukPembuatnya(t *testing.T) {
	testApp := newApp(t)
	pemilik := buatUserPolos(t, testApp, "kasir")
	lain := buatUserPolos(t, testApp, "kasir2")

	tugas, err := keranjangUji(&keranjangPalsu{}).Isi(ctx(), &model.IsiKeranjangSiplahRequest{
		ActorID: pemilik, Cookie: cookiePembeliUji, Barang: barangListing(1),
	})
	if err != nil {
		t.Fatalf("Isi: %v", err)
	}

	_, err = testApp.tugas.Get(ctx(), &model.GetTugasRequest{ID: tugas.ID, ActorID: lain})
	assertKind(t, err, model.KindNotFound)

	for _, id := range []string{"bukan-uuid", "7f0c1a52-1f6a-4a5e-9a39-000000000000"} {
		_, err = testApp.tugas.Get(ctx(), &model.GetTugasRequest{ID: id, ActorID: pemilik})
		assertKind(t, err, model.KindNotFound)
	}
}
