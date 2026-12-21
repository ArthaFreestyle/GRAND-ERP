package repository

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// siplahCookieSesi is the Laravel session cookie; without it the portal knows no buyer.
const siplahCookieSesi = "api_siplah_session"

// ErrSiplahSesiPembeliDitolak means the portal did not accept the buyer's cookies: they
// expired, were logged out, or were never a buyer session. Nothing after it can succeed,
// so the caller stops and asks for fresh cookies.
var ErrSiplahSesiPembeliDitolak = errors.New("siplah: sesi pembeli ditolak")

// ErrSiplahKeranjangDitolak means the portal read this item and refused it (out of stock,
// below the minimum order, an unknown listing). The next item may still go in.
var ErrSiplahKeranjangDitolak = errors.New("siplah: barang ditolak keranjang")

// SiplahPembeliGateway is the SIPLah buyer storefront, acting with a session the buyer
// handed over. An interface for the reason SiplahGateway is one.
type SiplahPembeliGateway interface {
	// TambahKeranjang puts one listing into the buyer's cart and returns the portal's
	// message. ErrSiplahKeranjangDitolak: this item was refused, carry on.
	// ErrSiplahSesiPembeliDitolak or ErrSiplahBelumTerkirim: nothing went in and nothing
	// further will, stop. Any other error means nobody knows whether it went in.
	TambahKeranjang(ctx context.Context, sesi *SesiPembeliSiplah, idListing, qty int64) (string, error)
}

// SesiPembeliSiplah is a buyer's cookies, held in memory for one task and never written
// anywhere: they are that buyer's login. The portal rotates XSRF-TOKEN and the session
// on every answer, so each response's Set-Cookie replaces what is held.
//
// A map rather than a cookiejar: the buyer's cookies arrive without a Domain, while the
// portal answers with Domain=.tokoladang.co.id, and a jar would keep both copies and
// send the stale one first.
//
// Not safe for concurrent use; one task owns one session.
type SesiPembeliSiplah struct {
	nilai  map[string]string
	urutan []string
}

// siplahCookieBaca is a non-HttpOnly cookie the buyer storefront sets beside the session.
const siplahCookieBaca = "buyer_read"

// CookiePembeliSiplah is the buyer's cookies one by one, each exactly as the browser's
// Application → Cookies panel shows its Value (URL-encoded, "...%3D").
type CookiePembeliSiplah struct {
	XSRFToken        string
	APISiplahSession string
	// BuyerRead is optional: the cart has not been seen to need it, but it is sent
	// when given, since the portal's own frontend always sends it.
	BuyerRead string
}

// CookiePembeliTidakSah names the field a bad cookie came in, so the caller can say which.
type CookiePembeliTidakSah struct {
	Field  string
	Alasan string
}

func (e *CookiePembeliTidakSah) Error() string { return e.Field + ": " + e.Alasan }

// NewSesiPembeliSiplah checks every cookie before anything is sent: each must look like
// a Laravel encrypted cookie, so a value pasted into the wrong field, cut short, or
// copied with its name or a ";" attached is refused here, naming the field, instead of
// surfacing later as "sesi ditolak" from the portal.
func NewSesiPembeliSiplah(c CookiePembeliSiplah) (*SesiPembeliSiplah, error) {
	sesi := &SesiPembeliSiplah{nilai: map[string]string{}}

	for _, k := range []struct {
		field, nama, nilai string
		wajib              bool
	}{
		{"xsrf_token", siplahCookieXSRF, c.XSRFToken, true},
		{"api_siplah_session", siplahCookieSesi, c.APISiplahSession, true},
		{"buyer_read", siplahCookieBaca, c.BuyerRead, false},
	} {
		nilai, err := rapikanCookie(k.nama, k.nilai)
		if err != nil {
			return nil, &CookiePembeliTidakSah{Field: k.field, Alasan: err.Error()}
		}
		if nilai == "" {
			if k.wajib {
				return nil, &CookiePembeliTidakSah{Field: k.field, Alasan: "wajib diisi"}
			}

			continue
		}
		sesi.set(k.nama, nilai)
	}

	return sesi, nil
}

// rapikanCookie trims the value, drops a leading "NAME=" an operator copied along, and
// checks it is a Laravel encrypted cookie: base64 of a JSON object holding iv, value and
// mac. It returns the value URL-encoded the way the browser sends it, whether it was
// pasted encoded ("...%3D") or already decoded ("...=").
func rapikanCookie(nama, nilai string) (string, error) {
	nilai = strings.TrimSpace(nilai)
	nilai = strings.TrimPrefix(nilai, nama+"=")
	if nilai == "" {
		return "", nil
	}

	if strings.ContainsAny(nilai, "; \t\r\n\",") {
		return "", fmt.Errorf("hanya isi Value satu cookie, tanpa nama cookie lain, spasi, atau ';'")
	}

	mentah, err := url.PathUnescape(nilai)
	if err != nil {
		return "", fmt.Errorf("bukan nilai cookie yang utuh")
	}

	isi, err := base64.StdEncoding.DecodeString(mentah)
	if err != nil {
		return "", fmt.Errorf("bukan cookie SIPLah (tidak terbaca sebagai base64); mungkin terpotong saat disalin")
	}

	var laravel struct {
		IV    string `json:"iv"`
		Value string `json:"value"`
		MAC   string `json:"mac"`
	}
	if err := json.Unmarshal(isi, &laravel); err != nil || laravel.IV == "" || laravel.Value == "" || laravel.MAC == "" {
		return "", fmt.Errorf("bukan cookie SIPLah (isinya bukan cookie terenkripsi Laravel)")
	}

	// PHP's setcookie urlencodes, which for base64's alphabet is exactly these three.
	return strings.NewReplacer("+", "%2B", "/", "%2F", "=", "%3D").Replace(mentah), nil
}

func (s *SesiPembeliSiplah) set(nama, nilai string) {
	if _, ada := s.nilai[nama]; !ada {
		s.urutan = append(s.urutan, nama)
	}
	s.nilai[nama] = nilai
}

func (s *SesiPembeliSiplah) hapus(nama string) {
	delete(s.nilai, nama)
	for i, n := range s.urutan {
		if n == nama {
			s.urutan = append(s.urutan[:i], s.urutan[i+1:]...)

			break
		}
	}
}

func (s *SesiPembeliSiplah) header() string {
	bagian := make([]string, 0, len(s.urutan))
	for _, n := range s.urutan {
		bagian = append(bagian, n+"="+s.nilai[n])
	}

	return strings.Join(bagian, "; ")
}

// tokenXSRF is the cookie URL-decoded, as tokenXSRF on SiplahClient explains.
func (s *SesiPembeliSiplah) tokenXSRF() string {
	token, err := url.PathUnescape(s.nilai[siplahCookieXSRF])
	if err != nil {
		return ""
	}

	return token
}

// perbarui applies a response's Set-Cookie headers.
func (s *SesiPembeliSiplah) perbarui(cookies []*http.Cookie) {
	for _, c := range cookies {
		if c.MaxAge < 0 || (!c.Expires.IsZero() && c.Expires.Before(time.Now())) {
			s.hapus(c.Name)

			continue
		}
		s.set(c.Name, c.Value)
	}
}

// SiplahPembeliClient talks to the buyer storefront the way its own web frontend does.
// It holds no session of its own: every call carries the buyer's.
type SiplahPembeliClient struct {
	http *http.Client
	base *url.URL
}

// NewSiplahPembeliClient builds the client. baseURL is the storefront's origin, without /api.
func NewSiplahPembeliClient(baseURL string, timeout time.Duration) (*SiplahPembeliClient, error) {
	base, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("siplah pembeli: base url: %w", err)
	}

	// A buyer's session cookie travels to this address.
	if base.Scheme != "https" || base.Host == "" {
		return nil, fmt.Errorf("siplah pembeli: base url harus https, dapat %q", baseURL)
	}

	return &SiplahPembeliClient{
		http: &http.Client{
			Timeout: timeout,
			// An expired session is answered with a redirect to the login page, which
			// followed would look like a 200 carrying HTML.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		base: base,
	}, nil
}

func (c *SiplahPembeliClient) TambahKeranjang(ctx context.Context, sesi *SesiPembeliSiplah, idListing, qty int64) (string, error) {
	badan, err := json.Marshal(map[string]int64{"product_id": idListing, "quantity": qty})
	if err != nil {
		return "", fmt.Errorf("siplah pembeli: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base.String()+"/api/buyer/carts/add", bytes.NewReader(badan))
	if err != nil {
		return "", fmt.Errorf("siplah pembeli: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.base.String())
	req.Header.Set("Referer", c.base.String()+"/")
	req.Header.Set("X-XSRF-TOKEN", sesi.tokenXSRF())
	req.Header.Set("Cookie", sesi.header())

	resp, err := c.http.Do(req)
	if err != nil {
		// A certificate refused during the handshake means no byte of the request left,
		// so nothing can be in the cart: the "safe to resend" outcome, not "nobody knows".
		// A TLS-intercepting proxy whose root this machine does not trust lands here too.
		var verifikasi *tls.CertificateVerificationError
		if errors.As(err, &verifikasi) {
			return "", fmt.Errorf("%w: siplah pembeli: tambah keranjang: sertifikat TLS ditolak: %w", ErrSiplahBelumTerkirim, err)
		}

		return "", fmt.Errorf("siplah pembeli: tambah keranjang: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	// Rotated even on a refusal, so the next item does not carry a token already spent.
	sesi.perbarui(resp.Cookies())

	body, err := io.ReadAll(io.LimitReader(resp.Body, siplahMaksRespons))
	if err != nil {
		return "", fmt.Errorf("siplah pembeli: tambah keranjang: baca respons: %w", err)
	}

	return jawabanKeranjang(resp.StatusCode, body)
}

// jawabanKeranjang sorts the answer into the outcomes TambahKeranjang documents.
func jawabanKeranjang(status int, body []byte) (string, error) {
	const langkah = "tambah keranjang"

	switch {
	case status == http.StatusOK || status == http.StatusCreated:
	case status == http.StatusUnauthorized || status == 419 || (status >= 300 && status < 400):
		return "", fmt.Errorf("%w: %w", ErrSiplahSesiPembeliDitolak, galatSiplah(langkah, status, body))
	case status == http.StatusBadRequest || status == http.StatusNotFound ||
		status == http.StatusConflict || status == http.StatusUnprocessableEntity:
		return "", fmt.Errorf("%w: %w", ErrSiplahKeranjangDitolak, galatSiplah(langkah, status, body))
	case status >= 400 && status < 500 && status != http.StatusRequestTimeout:
		// 403 from Cloudflare, 429: turned away before the cart was touched.
		return "", fmt.Errorf("%w: %w", ErrSiplahBelumTerkirim, galatSiplah(langkah, status, body))
	default:
		return "", galatSiplah(langkah, status, body)
	}

	// The portal puts its own verdict in "code", a string in the answers seen so far.
	var jawaban struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	}
	if err := json.Unmarshal(body, &jawaban); err != nil || len(jawaban.Code) == 0 {
		// A 200 without that shape is the HTML shell, not an answer from the cart.
		return "", fmt.Errorf("siplah pembeli: %s: status %d tanpa jawaban keranjang", langkah, status)
	}

	if code := strings.Trim(string(jawaban.Code), `"`); code != "200" && code != "201" {
		return "", fmt.Errorf("%w: siplah pembeli: %s: kode %s: %s", ErrSiplahKeranjangDitolak, langkah, code, jawaban.Message)
	}

	return jawaban.Message, nil
}

var _ SiplahPembeliGateway = (*SiplahPembeliClient)(nil)
