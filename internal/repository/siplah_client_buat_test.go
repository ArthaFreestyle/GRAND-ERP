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
	"price_zone_4":99000,"price_zone_5a":99000,"price_zone_5b":99000,"warranty":"","unit":"PCS","taxed":"0"}`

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
			IDKategori: 24, IDPajak: 1, QtyTersedia: 35, Ketersediaan: "ready stock", MinPesan: 1, IsOngkir: true,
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
