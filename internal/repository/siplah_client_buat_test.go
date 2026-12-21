package repository

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"Arthafreestyle/ERP/internal/entity"
)

// badanBuatSiplah is the body the portal's own page sent for its template's example row.
const badanBuatSiplah = `{"kind":"Non Buku","name":"Contoh Barang Baru Stok Tersedia","sku":"SKU_123",
	"product_category_id":24,"ppn_tag_id":"1","weight":3000,"dimension":{"l":10,"w":5,"h":0},
	"description":"Contoh Deskripsi Barang serta spesifikasinya","is_umkm":"1","is_domestic":"1",
	"is_secondhand":"0","with_shipping_cost":"1","availability_status":"ready stock","qty_available":35,
	"min_order":1,"price":99000,"price_zone_1":99000,"price_zone_2":99000,"price_zone_3":99000,
	"price_zone_4":99000,"price_zone_5a":99000,"price_zone_5b":99000,"warranty":"","unit":"PCS","taxed":"0",
	"id":null,"merchant_storage_id":334493,"wholesales":[],"guaranty":"","catalogue_id":"","isbn":"",
	"classification_catalogue":"","is_kemdikbud":"0"}`

var etalaseUji int64 = 334493

func TestSiplahBuatProduk(t *testing.T) {
	var diterima []byte
	status, jawaban := http.StatusOK, `{"id":19152340,"name":"Contoh","kind":"Non Buku","price":99000,"taxed":false}`

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/seller/products" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		diterima, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(jawaban))
	}))
	defer server.Close()

	client, err := NewSiplahClient(server.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = server.Client().Transport

	produk := &SiplahProdukBaru{
		SKU: "SKU_123", Nama: "Contoh Barang Baru Stok Tersedia", Harga: "99000", Satuan: "PCS",
		Deskripsi: "Contoh Deskripsi Barang serta spesifikasinya", BeratGram: 3000, PanjangCM: 10, LebarCM: 5,
		IsUMKM: true, IsDomestik: true,
		Pengajuan: entity.SiplahPengajuan{
			IDKategori: 24, IDEtalase: &etalaseUji, IDPajak: 1, QtyTersedia: 35, Ketersediaan: "ready stock", MinPesan: 1, IsOngkir: true,
		},
	}

	listing, err := client.BuatProduk(context.Background(), produk)
	if err != nil || listing.ID != 19152340 || listing.Harga != "99000" {
		t.Fatalf("listing = %+v, err %v", listing, err)
	}

	var got, want map[string]any
	if err := json.Unmarshal(diterima, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(badanBuatSiplah), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v\nwant   %v", got, want)
	}

	produk.Gambar = []string{"merchant/1/product/a.jpg", "merchant/1/product/b.jpg"}
	if _, err := client.BuatProduk(context.Background(), produk); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(diterima, &got)
	if got["image"] != "merchant/1/product/a.jpg" || !reflect.DeepEqual(got["images"], []any{"merchant/1/product/a.jpg", "merchant/1/product/b.jpg"}) {
		t.Errorf("pictures: image=%v images=%v", got["image"], got["images"])
	}
	produk.Gambar = nil

	produk.Merek = "ASUS"
	if _, err := client.BuatProduk(context.Background(), produk); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(diterima, &got)
	if got["brand"] != "ASUS" {
		t.Errorf("brand = %v", got["brand"])
	}
	produk.Merek = ""

	produk.Pengajuan.IDEtalase = nil
	if _, err := client.BuatProduk(context.Background(), produk); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(diterima, &got)
	if v, ada := got["merchant_storage_id"]; !ada || v != nil {
		t.Errorf("no shelf: merchant_storage_id = %v (present %v), want null", v, ada)
	}

	produk.Pengajuan.IDPajak = 0
	if _, err := client.BuatProduk(context.Background(), produk); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(diterima, &got)
	if got["taxed"] != "1" || got["ppn_tag_id"] != "0" {
		t.Errorf("tax 0: taxed=%v ppn_tag_id=%v", got["taxed"], got["ppn_tag_id"])
	}

	// nil: the outcome is unknown, and must not be mistaken for either certainty.
	for _, k := range []struct {
		status  int
		jawaban string
		want    error
	}{
		{422, `{"message":"berat wajib"}`, ErrSiplahProdukDitolak},
		{401, `{}`, ErrSiplahBelumTerkirim},
		{419, `{}`, ErrSiplahBelumTerkirim},
		{429, `{}`, ErrSiplahBelumTerkirim},
		{502, `<html>`, nil},
		{200, `<!doctype html>`, nil},
		{200, `{}`, nil},
	} {
		status, jawaban = k.status, k.jawaban

		_, err := client.BuatProduk(context.Background(), produk)
		if err == nil {
			t.Errorf("%d %s: no error", k.status, k.jawaban)
		}
		for _, jenis := range []error{ErrSiplahProdukDitolak, ErrSiplahBelumTerkirim} {
			if errors.Is(err, jenis) != (k.want == jenis) {
				t.Errorf("%d %s: err = %v", k.status, k.jawaban, err)
			}
		}
	}
}

func TestSiplahUnggahGambar(t *testing.T) {
	isi := []byte("\xff\xd8\xff\xe0 bukan jpeg sungguhan")
	status, jawaban := http.StatusOK, `{"resource":"merchant\/105755\/product\/Lp.jpg"}`

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/seller/upload" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}

		f, h, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("form file: %v", err)
		}
		got, _ := io.ReadAll(f)
		if h.Filename != "gambar-7.jpg" || h.Header.Get("Content-Type") != "image/jpeg" || string(got) != string(isi) {
			t.Errorf("part = %q %q %q", h.Filename, h.Header.Get("Content-Type"), got)
		}

		w.WriteHeader(status)
		_, _ = w.Write([]byte(jawaban))
	}))
	defer server.Close()

	client, err := NewSiplahClient(server.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = server.Client().Transport

	path, err := client.UnggahGambar(context.Background(), "gambar-7.jpg", "image/jpeg", isi)
	if err != nil || path != "merchant/105755/product/Lp.jpg" {
		t.Fatalf("path = %q, err %v", path, err)
	}

	for _, k := range []struct {
		status  int
		jawaban string
		want    error
	}{
		{413, `{}`, ErrSiplahProdukDitolak},
		{422, `{"message":"file harus gambar"}`, ErrSiplahProdukDitolak},
		{419, `{}`, ErrSiplahBelumTerkirim},
		{500, `{}`, nil},
		{200, `{"resource":""}`, nil},
	} {
		status, jawaban = k.status, k.jawaban

		_, err := client.UnggahGambar(context.Background(), "gambar-7.jpg", "image/jpeg", isi)
		if err == nil {
			t.Errorf("%d %s: no error", k.status, k.jawaban)
		}
		for _, jenis := range []error{ErrSiplahProdukDitolak, ErrSiplahBelumTerkirim} {
			if errors.Is(err, jenis) != (k.want == jenis) {
				t.Errorf("%d %s: err = %v", k.status, k.jawaban, err)
			}
		}
	}
}

func TestSiplahUbahStatusProduk(t *testing.T) {
	status := http.StatusOK

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPut || r.URL.Path != "/api/seller/products/19155644/status" ||
			string(body) != `{"status":"unavailable"}` || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request = %s %s %s", r.Method, r.URL.Path, body)
		}

		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"id":19155644,"status":"unavailable"}`))
	}))
	defer server.Close()

	client, err := NewSiplahClient(server.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = server.Client().Transport

	if err := client.UbahStatusProduk(context.Background(), 19155644, "unavailable"); err != nil {
		t.Fatal(err)
	}

	for _, k := range []struct {
		status int
		want   error
	}{{422, ErrSiplahProdukDitolak}, {419, ErrSiplahBelumTerkirim}, {502, nil}} {
		status = k.status

		err := client.UbahStatusProduk(context.Background(), 19155644, "unavailable")
		if err == nil {
			t.Errorf("%d: no error", k.status)
		}
		for _, jenis := range []error{ErrSiplahProdukDitolak, ErrSiplahBelumTerkirim} {
			if errors.Is(err, jenis) != (k.want == jenis) {
				t.Errorf("%d: err = %v", k.status, err)
			}
		}
	}
}

func TestSiplahDaftarEtalase(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/seller/merchant-storages" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"id":369238,"merchant_id":105755,"name":"Rumah tangga","created_at":"2026-11-21T05:42:22.000000Z"},
			{"id":334493,"merchant_id":105755,"name":"buku kelas 6"}]`))
	}))
	defer server.Close()

	client, err := NewSiplahClient(server.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = server.Client().Transport

	got, err := client.DaftarEtalase(context.Background())
	want := []entity.SiplahEtalase{{ID: 369238, Nama: "Rumah tangga"}, {ID: 334493, Nama: "buku kelas 6"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("etalase = %+v, err %v", got, err)
	}
}
