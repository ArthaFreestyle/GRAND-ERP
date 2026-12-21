package repository

// Internal test, for the reason siplah_client_test.go gives: the client insists on https.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// cookieLaravel builds a value shaped like Laravel's encrypted cookie, URL-encoded the
// way the browser shows it. isi varies it so two cookies differ.
func cookieLaravel(isi string) string {
	b64 := base64.StdEncoding.EncodeToString([]byte(`{"iv":"aXY+","value":"` + isi + `","mac":"bWFj","tag":""}`))

	return strings.NewReplacer("+", "%2B", "/", "%2F", "=", "%3D").Replace(b64)
}

func cookiePembeli() CookiePembeliSiplah {
	return CookiePembeliSiplah{XSRFToken: cookieLaravel("xsrf1"), APISiplahSession: cookieLaravel("sesi1"), BuyerRead: cookieLaravel("baca")}
}

func TestSesiPembeliSiplahMemeriksaTiapCookie(t *testing.T) {
	c := cookiePembeli()

	sesi, err := NewSesiPembeliSiplah(c)
	if err != nil {
		t.Fatalf("NewSesiPembeliSiplah: %v", err)
	}
	want := "XSRF-TOKEN=" + c.XSRFToken + "; api_siplah_session=" + c.APISiplahSession + "; buyer_read=" + c.BuyerRead
	if got := sesi.header(); got != want {
		t.Errorf("header = %q, want %q", got, want)
	}
	if got, _ := url.PathUnescape(c.XSRFToken); sesi.tokenXSRF() != got {
		t.Errorf("tokenXSRF = %q, want %q", sesi.tokenXSRF(), got)
	}

	// Pasted decoded, or with its name and spaces along: the same cookie goes out.
	mentah, _ := url.PathUnescape(c.APISiplahSession)
	for nama, nilai := range map[string]string{
		"sudah didekode": mentah,
		"dengan nama":    " api_siplah_session=" + c.APISiplahSession + " ",
	} {
		t.Run("dirapikan/"+nama, func(t *testing.T) {
			sesi, err := NewSesiPembeliSiplah(CookiePembeliSiplah{XSRFToken: c.XSRFToken, APISiplahSession: nilai})
			if err != nil {
				t.Fatalf("NewSesiPembeliSiplah: %v", err)
			}
			if got := sesi.nilai["api_siplah_session"]; got != c.APISiplahSession {
				t.Errorf("api_siplah_session = %q, want %q", got, c.APISiplahSession)
			}
			if _, ada := sesi.nilai["buyer_read"]; ada {
				t.Error("buyer_read kosong tidak boleh dikirim")
			}
		})
	}

	for nama, tc := range map[string]struct {
		c     CookiePembeliSiplah
		field string
	}{
		"xsrf kosong":      {CookiePembeliSiplah{APISiplahSession: c.APISiplahSession}, "xsrf_token"},
		"sesi kosong":      {CookiePembeliSiplah{XSRFToken: c.XSRFToken}, "api_siplah_session"},
		"seluruh header":   {CookiePembeliSiplah{XSRFToken: c.XSRFToken, APISiplahSession: "a=1; api_siplah_session=" + c.APISiplahSession}, "api_siplah_session"},
		"terpotong":        {CookiePembeliSiplah{XSRFToken: c.XSRFToken[:len(c.XSRFToken)-9], APISiplahSession: c.APISiplahSession}, "xsrf_token"},
		"bukan laravel":    {CookiePembeliSiplah{XSRFToken: c.XSRFToken, APISiplahSession: "GA1.1.1186298977"}, "api_siplah_session"},
		"buyer_read rusak": {CookiePembeliSiplah{XSRFToken: c.XSRFToken, APISiplahSession: c.APISiplahSession, BuyerRead: "x"}, "buyer_read"},
	} {
		t.Run("ditolak/"+nama, func(t *testing.T) {
			_, err := NewSesiPembeliSiplah(tc.c)

			var salah *CookiePembeliTidakSah
			if !errors.As(err, &salah) || salah.Field != tc.field {
				t.Errorf("err = %v, want a refusal naming %s", err, tc.field)
			}
		})
	}
}

func pembeliPalsu(t *testing.T, handler http.HandlerFunc) *SiplahPembeliClient {
	t.Helper()

	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)

	client, err := NewSiplahPembeliClient(server.URL, 5*time.Second)
	if err != nil {
		t.Fatalf("NewSiplahPembeliClient: %v", err)
	}
	client.http.Transport = server.Client().Transport

	return client
}

func TestTambahKeranjangMemutarCookie(t *testing.T) {
	permintaan := 0

	sesiAwal, err := NewSesiPembeliSiplah(cookiePembeli())
	if err != nil {
		t.Fatal(err)
	}
	// A copy of the starting values, since the client rotates sesiAwal in place.
	awal, _ := NewSesiPembeliSiplah(cookiePembeli())

	client := pembeliPalsu(t, func(w http.ResponseWriter, r *http.Request) {
		permintaan++

		if r.Method != http.MethodPost || r.URL.Path != "/api/buyer/carts/add" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}

		var body struct {
			ProductID int64 `json:"product_id"`
			Quantity  int64 `json:"quantity"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.ProductID != 19158503 || body.Quantity != 2 {
			t.Errorf("body = %+v", body)
		}

		// The second request must carry what the first answer set, and only that.
		wantToken, wantSesi := awal.tokenXSRF(), awal.nilai["api_siplah_session"]
		if permintaan == 2 {
			wantToken, wantSesi = "baru=", "sesi2"
		}
		if got := r.Header.Get("X-XSRF-TOKEN"); got != wantToken {
			t.Errorf("permintaan %d: X-XSRF-TOKEN = %q, want %q", permintaan, got, wantToken)
		}
		if got := r.Header.Values("Cookie"); len(got) != 1 || strings.Count(got[0], "api_siplah_session=") != 1 ||
			!strings.Contains(got[0], "api_siplah_session="+wantSesi) {
			t.Errorf("permintaan %d: Cookie = %q", permintaan, got)
		}

		http.SetCookie(w, &http.Cookie{Name: "XSRF-TOKEN", Value: "baru%3D", Domain: ".tokoladang.co.id", MaxAge: 7200})
		http.SetCookie(w, &http.Cookie{Name: "api_siplah_session", Value: "sesi2", Domain: ".tokoladang.co.id", MaxAge: 7200})
		_, _ = w.Write([]byte(`{"code":"200","message":"1 produk berhasil ditambahkan ke keranjang."}`))
	})

	sesi := sesiAwal

	for range 2 {
		pesan, err := client.TambahKeranjang(context.Background(), sesi, 19158503, 2)
		if err != nil {
			t.Fatalf("TambahKeranjang: %v", err)
		}
		if pesan != "1 produk berhasil ditambahkan ke keranjang." {
			t.Errorf("pesan = %q", pesan)
		}
	}
}

func TestTambahKeranjangMemilahJawaban(t *testing.T) {
	cases := []struct {
		nama   string
		status int
		body   string
		redir  bool
		want   error
		pasti  bool // false: an error matching none of the sentinels
	}{
		{nama: "sesi habis", status: http.StatusUnauthorized, body: `{"message":"Unauthenticated."}`, want: ErrSiplahSesiPembeliDitolak, pasti: true},
		{nama: "csrf basi", status: 419, want: ErrSiplahSesiPembeliDitolak, pasti: true},
		{nama: "dialihkan ke login", status: http.StatusFound, redir: true, want: ErrSiplahSesiPembeliDitolak, pasti: true},
		{nama: "stok habis", status: http.StatusUnprocessableEntity, body: `{"message":"Stok tidak cukup"}`, want: ErrSiplahKeranjangDitolak, pasti: true},
		{nama: "kode bukan 200", status: http.StatusOK, body: `{"code":"422","message":"Minimal pesan 5"}`, want: ErrSiplahKeranjangDitolak, pasti: true},
		{nama: "dibatasi", status: http.StatusTooManyRequests, want: ErrSiplahBelumTerkirim, pasti: true},
		{nama: "html", status: http.StatusOK, body: `<!doctype html>`},
		{nama: "server rusak", status: http.StatusBadGateway},
	}

	for _, tc := range cases {
		t.Run(tc.nama, func(t *testing.T) {
			client := pembeliPalsu(t, func(w http.ResponseWriter, _ *http.Request) {
				if tc.redir {
					w.Header().Set("Location", "/login")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})

			sesi, _ := NewSesiPembeliSiplah(cookiePembeli())

			_, err := client.TambahKeranjang(context.Background(), sesi, 1, 1)
			if err == nil {
				t.Fatal("want error")
			}

			if tc.pasti && !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			if !tc.pasti {
				for _, e := range []error{ErrSiplahSesiPembeliDitolak, ErrSiplahKeranjangDitolak, ErrSiplahBelumTerkirim} {
					if errors.Is(err, e) {
						t.Errorf("err = %v, must not be %v: nobody knows whether it went in", err, e)
					}
				}
			}
		})
	}
}

func TestSiplahPembeliClientMenolakHTTP(t *testing.T) {
	if _, err := NewSiplahPembeliClient("http://siplah.tokoladang.co.id", time.Second); err == nil {
		t.Error("want error for plain http")
	}
}

// A certificate this machine does not trust (here: the test server's own, its transport
// not handed over; in real life a TLS-intercepting proxy) fails before anything is sent.
func TestTambahKeranjangSertifikatDitolakBelumTerkirim(t *testing.T) {
	dipanggil := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { dipanggil = true }))
	t.Cleanup(server.Close)

	client, err := NewSiplahPembeliClient(server.URL, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	sesi, _ := NewSesiPembeliSiplah(cookiePembeli())

	_, err = client.TambahKeranjang(context.Background(), sesi, 1, 1)
	if !errors.Is(err, ErrSiplahBelumTerkirim) {
		t.Errorf("err = %v, want ErrSiplahBelumTerkirim", err)
	}
	if dipanggil {
		t.Error("handler reached despite the refused certificate")
	}
}
