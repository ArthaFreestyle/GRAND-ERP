package repository

// Internal test: the client insists on https, so the test has to hand it the
// httptest server's own transport to trust that server's certificate.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const (
	siplahTokenCookie = "abc+def%3D"
	siplahTokenHeader = "abc+def="
)

// siplahPalsu mimics the portal's contract: CSRF cookie first, token echoed decoded
// in the header, session cookie after login.
func siplahPalsu(t *testing.T) *SiplahClient {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/public/csrf-cookie", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Add("Set-Cookie", "XSRF-TOKEN="+siplahTokenCookie+"; Path=/; Secure")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/seller/login", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-XSRF-TOKEN"); got != siplahTokenHeader {
			t.Errorf("X-XSRF-TOKEN = %q, want %q", got, siplahTokenHeader)
			w.WriteHeader(419)

			return
		}

		var body struct{ Email, Password string }
		_ = json.NewDecoder(r.Body).Decode(&body)

		switch body.Password {
		case "benar":
			w.Header().Add("Set-Cookie", "api_siplah_session=sesi; Path=/; Secure; HttpOnly")
			_, _ = w.Write([]byte(`{"id":7,"merchant_id":9,"name":"Toko"}`))
		case "html":
			_, _ = w.Write([]byte(`<!doctype html>`))
		case "rusak":
			w.WriteHeader(http.StatusBadGateway)
		default:
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"message":"kredensial salah"}`))
		}
	})
	mux.HandleFunc("GET /api/seller/check", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("api_siplah_session"); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
		}
	})

	mux.HandleFunc("GET /api/seller/products", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("api_siplah_session"); err != nil {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}
		if r.URL.Query().Get("page") != "1" {
			_, _ = w.Write([]byte(`[]`))

			return
		}
		_, _ = w.Write([]byte(`[{"id":19107262,"name":"BEL LISTRIK","kind":"Non Buku","price":3500000,
			"qty_available":499,"availability_status":"ready stock","status":"available",
			"price_zone_1":3500000.10,"price_zone_2":null,"catalogue_id":null,"taxed":true,
			"image":"merchant\/1\/product\/a.jpg","admin_note":null,"props":{"a":0}}]`))
	})

	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)

	client, err := NewSiplahClient(server.URL+"/", 5*time.Second)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	client.http.Transport = server.Client().Transport

	return client
}

func TestSiplahLoginMembukaSesi(t *testing.T) {
	client := siplahPalsu(t)
	ctx := context.Background()

	if aktif, err := client.SesiAktif(ctx); err != nil || aktif {
		t.Fatalf("before login: aktif=%v err=%v", aktif, err)
	}

	akun, err := client.Login(ctx, "a@b.c", "benar")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if akun.ID != 7 || akun.MerchantID != 9 {
		t.Errorf("akun = %+v", akun)
	}

	if aktif, err := client.SesiAktif(ctx); err != nil || !aktif {
		t.Fatalf("after login: aktif=%v err=%v", aktif, err)
	}
}

func TestSiplahLoginGagal(t *testing.T) {
	for password, ditolak := range map[string]bool{"salah": true, "rusak": false, "html": false} {
		t.Run(password, func(t *testing.T) {
			client := siplahPalsu(t)

			_, err := client.Login(context.Background(), "a@b.c", password)
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := errors.Is(err, ErrSiplahKredensialDitolak); got != ditolak {
				t.Errorf("rejected = %v, want %v (%v)", got, ditolak, err)
			}

			if aktif, err := client.SesiAktif(context.Background()); err != nil || aktif {
				t.Errorf("after a failed login: aktif=%v err=%v", aktif, err)
			}
		})
	}
}

func TestSiplahDaftarProduk(t *testing.T) {
	client := siplahPalsu(t)
	ctx := context.Background()

	if _, err := client.DaftarProduk(ctx, 1); err == nil {
		t.Error("expected an error without a session")
	}
	if _, err := client.Login(ctx, "a@b.c", "benar"); err != nil {
		t.Fatalf("login: %v", err)
	}

	produk, err := client.DaftarProduk(ctx, 1)
	if err != nil || len(produk) != 1 {
		t.Fatalf("page 1: %d products, err %v", len(produk), err)
	}

	p := produk[0]
	if p.ID != 19107262 || p.Harga != "3500000" || p.QtyTersedia != 499 || !p.KenaPajak {
		t.Errorf("product = %+v", p)
	}
	if p.HargaZona1 == nil || *p.HargaZona1 != "3500000.10" || p.HargaZona2 != nil || p.IDKatalog != nil {
		t.Errorf("nullable fields = %+v", p)
	}

	if produk, err := client.DaftarProduk(ctx, 2); err != nil || len(produk) != 0 {
		t.Errorf("page 2: %d products, err %v", len(produk), err)
	}
}

func TestSiplahMenolakBaseURLTanpaHTTPS(t *testing.T) {
	for _, base := range []string{"http://contoh.test", "", "https://"} {
		if _, err := NewSiplahClient(base, time.Second); err == nil {
			t.Errorf("%q accepted", base)
		}
	}
}
