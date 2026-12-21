package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"Arthafreestyle/ERP/internal/entity"
)

// siplahMaksRespons caps how much of one response is read, so a misbehaving upstream
// cannot grow the worker's memory without bound.
const siplahMaksRespons = 10 << 20

// siplahCookieXSRF is the cookie Laravel expects echoed back in X-XSRF-TOKEN.
const siplahCookieXSRF = "XSRF-TOKEN"

// SiplahClient talks to the SIPLah seller portal the way its own web frontend does.
// There is no public API and no token: the session is a pair of cookies.
//
// The cookie jar is in memory only. Losing it on restart costs one extra login, which
// is cheaper than a live seller session sitting at rest in Redis.
//
// Not safe for concurrent Login calls. The scheduler runs a job serially.
type SiplahClient struct {
	http *http.Client
	base *url.URL
}

// NewSiplahClient builds the client. baseURL is the portal's origin without /api.
func NewSiplahClient(baseURL string, timeout time.Duration) (*SiplahClient, error) {
	base, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("siplah: base url: %w", err)
	}

	// The seller's password travels to this address, and the session cookies are
	// marked Secure, so plain http would both leak the first and never send the second.
	if base.Scheme != "https" || base.Host == "" {
		return nil, fmt.Errorf("siplah: base url harus https, dapat %q", baseURL)
	}

	return &SiplahClient{http: &http.Client{Timeout: timeout}, base: base}, nil
}

func (c *SiplahClient) SesiAktif(ctx context.Context) (bool, error) {
	if c.http.Jar == nil {
		return false, nil
	}

	status, body, err := c.kirim(ctx, http.MethodGet, "/seller/check", nil)
	if err != nil {
		return false, err
	}

	switch {
	case status == http.StatusUnauthorized:
		return false, nil
	case status != http.StatusOK:
		return false, galatSiplah("cek sesi", status, body)
	}

	return true, nil
}

func (c *SiplahClient) Login(ctx context.Context, email, password string) (*SiplahAkun, error) {
	// A fresh jar, so a half-dead session never mixes with the new one.
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("siplah: cookie jar: %w", err)
	}
	c.http.Jar = jar

	// The CSRF cookie has to exist before the first POST, or Laravel answers 419.
	status, body, err := c.kirim(ctx, http.MethodGet, "/public/csrf-cookie", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusNoContent && status != http.StatusOK {
		return nil, galatSiplah("ambil csrf", status, body)
	}
	if c.tokenXSRF() == "" {
		return nil, fmt.Errorf("siplah: ambil csrf: cookie %s tidak diberikan", siplahCookieXSRF)
	}

	status, body, err = c.kirim(ctx, http.MethodPost, "/seller/login", map[string]any{
		"email":    email,
		"password": password,
		"remember": false,
	})
	if err != nil {
		return nil, err
	}

	switch status {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusUnprocessableEntity:
		return nil, fmt.Errorf("%w: %w", ErrSiplahKredensialDitolak, galatSiplah("login", status, body))
	default:
		return nil, galatSiplah("login", status, body)
	}

	var akun SiplahAkun
	if err := json.Unmarshal(body, &akun); err != nil {
		return nil, fmt.Errorf("siplah: login: respons bukan JSON: %w", err)
	}

	// A 200 without an account is not a login. The portal serves its HTML shell for
	// unknown paths, so status alone proves nothing.
	if akun.ID == 0 {
		return nil, fmt.Errorf("siplah: login: respons tidak memuat akun")
	}

	return &akun, nil
}

// produkSiplah is one element of GET /seller/products. Amounts are json.Number so they
// reach NUMERIC as the digits the portal sent, never through a float64.
type produkSiplah struct {
	ID                 int64        `json:"id"`
	Name               string       `json:"name"`
	Kind               string       `json:"kind"`
	Price              json.Number  `json:"price"`
	PriceZone1         *json.Number `json:"price_zone_1"`
	PriceZone2         *json.Number `json:"price_zone_2"`
	PriceZone3         *json.Number `json:"price_zone_3"`
	PriceZone4         *json.Number `json:"price_zone_4"`
	PriceZone5A        *json.Number `json:"price_zone_5a"`
	PriceZone5B        *json.Number `json:"price_zone_5b"`
	QtyAvailable       int64        `json:"qty_available"`
	AvailabilityStatus string       `json:"availability_status"`
	Status             string       `json:"status"`
	Taxed              bool         `json:"taxed"`
	CatalogueID        *string      `json:"catalogue_id"`
	Image              *string      `json:"image"`
	AdminNote          *string      `json:"admin_note"`
}

func (b produkSiplah) keEntity() entity.SiplahProduct {
	return entity.SiplahProduct{
		ID:           b.ID,
		Nama:         b.Name,
		Jenis:        b.Kind,
		Harga:        b.Price.String(),
		HargaZona1:   teksAngka(b.PriceZone1),
		HargaZona2:   teksAngka(b.PriceZone2),
		HargaZona3:   teksAngka(b.PriceZone3),
		HargaZona4:   teksAngka(b.PriceZone4),
		HargaZona5A:  teksAngka(b.PriceZone5A),
		HargaZona5B:  teksAngka(b.PriceZone5B),
		QtyTersedia:  b.QtyAvailable,
		Ketersediaan: b.AvailabilityStatus,
		Status:       b.Status,
		KenaPajak:    b.Taxed,
		IDKatalog:    b.CatalogueID,
		PathGambar:   b.Image,
		CatatanAdmin: b.AdminNote,
	}
}

func (c *SiplahClient) DaftarProduk(ctx context.Context, halaman int) ([]entity.SiplahProduct, error) {
	path := fmt.Sprintf("/seller/products?q=&status=&page=%d", halaman)

	status, body, err := c.kirim(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}

	langkah := fmt.Sprintf("daftar produk halaman %d", halaman)
	if status != http.StatusOK {
		return nil, galatSiplah(langkah, status, body)
	}

	var baris []produkSiplah
	if err := json.Unmarshal(body, &baris); err != nil {
		return nil, fmt.Errorf("siplah: %s: %w", langkah, err)
	}

	produk := make([]entity.SiplahProduct, len(baris))
	for i, b := range baris {
		produk[i] = b.keEntity()
	}

	return produk, nil
}

// produkBaruSiplah is the body the portal's own "add product" page sends. Flags are the
// strings "1" and "0" there, so they are here too.
type produkBaruSiplah struct {
	Kind               string        `json:"kind"`
	Name               string        `json:"name"`
	SKU                string        `json:"sku"`
	ProductCategoryID  int64         `json:"product_category_id"`
	PPNTagID           string        `json:"ppn_tag_id"`
	Weight             int64         `json:"weight"`
	Dimension          dimensiSiplah `json:"dimension"`
	Description        string        `json:"description"`
	IsUMKM             string        `json:"is_umkm"`
	IsDomestic         string        `json:"is_domestic"`
	IsSecondhand       string        `json:"is_secondhand"`
	WithShippingCost   string        `json:"with_shipping_cost"`
	AvailabilityStatus string        `json:"availability_status"`
	QtyAvailable       int64         `json:"qty_available"`
	MinOrder           int64         `json:"min_order"`
	Price              json.Number   `json:"price"`
	PriceZone1         json.Number   `json:"price_zone_1"`
	PriceZone2         json.Number   `json:"price_zone_2"`
	PriceZone3         json.Number   `json:"price_zone_3"`
	PriceZone4         json.Number   `json:"price_zone_4"`
	PriceZone5A        json.Number   `json:"price_zone_5a"`
	PriceZone5B        json.Number   `json:"price_zone_5b"`
	Warranty           string        `json:"warranty"`
	Unit               string        `json:"unit"`
	Taxed              string        `json:"taxed"`
	// Sent by the portal's own page with these empty values; kept so our request does
	// not differ from one the backend has certainly seen.
	ID                      *int64   `json:"id"`
	MerchantStorageID       *int64   `json:"merchant_storage_id"`
	Wholesales              []string `json:"wholesales"`
	Guaranty                string   `json:"guaranty"`
	CatalogueID             string   `json:"catalogue_id"`
	ISBN                    string   `json:"isbn"`
	ClassificationCatalogue string   `json:"classification_catalogue"`
	IsKemdikbud             string   `json:"is_kemdikbud"`
	// Left out when the product has none, as our first requests did; the portal
	// stores a missing brand as null.
	Brand string `json:"brand,omitempty"`

	// The portal's page sends the main picture twice: alone, and first in the list.
	// Both are left out when there is none, as the page does.
	Image  *string  `json:"image,omitempty"`
	Images []string `json:"images,omitempty"`
}

type dimensiSiplah struct {
	L int64 `json:"l"`
	W int64 `json:"w"`
	H int64 `json:"h"`
}

func (c *SiplahClient) BuatProduk(ctx context.Context, p *SiplahProdukBaru) (*entity.SiplahProduct, error) {
	a := p.Pengajuan
	harga := json.Number(p.Harga)

	status, body, err := c.kirim(ctx, http.MethodPost, "/seller/products", produkBaruSiplah{
		Kind:               "Non Buku",
		Name:               p.Nama,
		SKU:                p.SKU,
		ProductCategoryID:  a.IDKategori,
		PPNTagID:           strconv.Itoa(a.IDPajak),
		Weight:             p.BeratGram,
		Dimension:          dimensiSiplah{L: p.PanjangCM, W: p.LebarCM, H: p.TinggiCM},
		Description:        p.Deskripsi,
		IsUMKM:             benderaSiplah(p.IsUMKM),
		IsDomestic:         benderaSiplah(p.IsDomestik),
		IsSecondhand:       benderaSiplah(a.IsBekas),
		WithShippingCost:   benderaSiplah(a.IsOngkir),
		AvailabilityStatus: a.Ketersediaan,
		QtyAvailable:       a.QtyTersedia,
		MinOrder:           a.MinPesan,
		// The template has one price column, and the portal's page copies it to every zone.
		Price:       harga,
		PriceZone1:  harga,
		PriceZone2:  harga,
		PriceZone3:  harga,
		PriceZone4:  harga,
		PriceZone5A: harga,
		PriceZone5B: harga,
		Warranty:    p.Garansi,
		Unit:        p.Satuan,
		// Tag 0 is "Dikenakan PPN"; every other tag names an exemption.
		Taxed: benderaSiplah(a.IDPajak == 0),

		MerchantStorageID: a.IDEtalase,
		Wholesales:        []string{},
		IsKemdikbud:       "0",
		Brand:             p.Merek,

		Image:  utamaSiplah(p.Gambar),
		Images: p.Gambar,
	})
	if err != nil {
		return nil, err
	}
	if err := jenisGalatSiplah("buat produk", status, body); err != nil {
		return nil, err
	}

	var baru produkSiplah
	if err := json.Unmarshal(body, &baru); err != nil {
		return nil, fmt.Errorf("siplah: buat produk: respons bukan JSON: %w", err)
	}
	if baru.ID == 0 {
		return nil, fmt.Errorf("siplah: buat produk: respons tidak memuat id")
	}

	listing := baru.keEntity()

	return &listing, nil
}

func utamaSiplah(gambar []string) *string {
	if len(gambar) == 0 {
		return nil
	}

	return &gambar[0]
}

// jenisGalatSiplah sorts a write's answer into the three outcomes the caller treats
// differently, and returns nil for a success.
func jenisGalatSiplah(langkah string, status int, body []byte) error {
	switch {
	case status == http.StatusOK || status == http.StatusCreated:
		return nil
	case status == http.StatusBadRequest || status == http.StatusConflict ||
		status == http.StatusRequestEntityTooLarge || status == http.StatusUnsupportedMediaType ||
		status == http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %w", ErrSiplahProdukDitolak, galatSiplah(langkah, status, body))
	case status >= 400 && status < 500 && status != http.StatusRequestTimeout:
		return fmt.Errorf("%w: %w", ErrSiplahBelumTerkirim, galatSiplah(langkah, status, body))
	default:
		return galatSiplah(langkah, status, body)
	}
}

// UnggahGambar posts one picture the way the portal's page does: multipart, one field
// named "file". nama must be a plain file name; it goes into a header.
func (c *SiplahClient) UnggahGambar(ctx context.Context, nama, mime string, isi []byte) (string, error) {
	var badan bytes.Buffer
	w := multipart.NewWriter(&badan)

	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, nama))
	h.Set("Content-Type", mime)

	part, err := w.CreatePart(h)
	if err != nil {
		return "", fmt.Errorf("siplah: unggah gambar: %w", err)
	}
	if _, err := part.Write(isi); err != nil {
		return "", fmt.Errorf("siplah: unggah gambar: %w", err)
	}
	if err := w.Close(); err != nil {
		return "", fmt.Errorf("siplah: unggah gambar: %w", err)
	}

	status, body, err := c.kirimBadan(ctx, http.MethodPost, "/seller/upload", w.FormDataContentType(), &badan)
	if err != nil {
		return "", err
	}
	if err := jenisGalatSiplah("unggah gambar", status, body); err != nil {
		return "", err
	}

	var hasil struct {
		Resource string `json:"resource"`
	}
	if err := json.Unmarshal(body, &hasil); err != nil || hasil.Resource == "" {
		return "", fmt.Errorf("siplah: unggah gambar: respons tidak memuat resource")
	}

	return hasil.Resource, nil
}

// DaftarEtalase reads the seller's storefront shelves, all in one answer.
func (c *SiplahClient) DaftarEtalase(ctx context.Context) ([]entity.SiplahEtalase, error) {
	status, body, err := c.kirim(ctx, http.MethodGet, "/seller/merchant-storages", nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, galatSiplah("daftar etalase", status, body)
	}

	var isi []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &isi); err != nil {
		return nil, fmt.Errorf("siplah: daftar etalase: respons bukan daftar: %w", err)
	}

	hasil := make([]entity.SiplahEtalase, 0, len(isi))
	for _, e := range isi {
		hasil = append(hasil, entity.SiplahEtalase{ID: e.ID, Nama: e.Name})
	}

	return hasil, nil
}

// UbahStatusProduk is the switch on the portal's product list.
func (c *SiplahClient) UbahStatusProduk(ctx context.Context, idListing int64, status string) error {
	path := fmt.Sprintf("/seller/products/%d/status", idListing)

	code, body, err := c.kirim(ctx, http.MethodPut, path, map[string]string{"status": status})
	if err != nil {
		return err
	}

	return jenisGalatSiplah("ubah status produk", code, body)
}

func benderaSiplah(b bool) string {
	if b {
		return "1"
	}

	return "0"
}

func teksAngka(n *json.Number) *string {
	if n == nil {
		return nil
	}
	s := n.String()

	return &s
}

// kirim sends one request and returns the status with the body already read.
func (c *SiplahClient) kirim(ctx context.Context, method, path string, payload any) (int, []byte, error) {
	if payload == nil {
		return c.kirimBadan(ctx, method, path, "", nil)
	}

	b, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, fmt.Errorf("siplah: %s: %w", path, err)
	}

	return c.kirimBadan(ctx, method, path, "application/json", bytes.NewReader(b))
}

// kirimBadan sends a body of any type; an empty contentType means no body.
func (c *SiplahClient) kirimBadan(ctx context.Context, method, path, contentType string, isi io.Reader) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base.String()+"/api"+path, isi)
	if err != nil {
		return 0, nil, fmt.Errorf("siplah: %s: %w", path, err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", c.base.String())
	req.Header.Set("Referer", c.base.String()+"/")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token := c.tokenXSRF(); token != "" {
		req.Header.Set("X-XSRF-TOKEN", token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("siplah: %s: %w", path, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, siplahMaksRespons))
	if err != nil {
		return 0, nil, fmt.Errorf("siplah: %s: baca respons: %w", path, err)
	}

	return resp.StatusCode, body, nil
}

// tokenXSRF is the current CSRF token, URL-decoded: the cookie holds "...%3D" while
// the header must hold "...=". PathUnescape rather than QueryUnescape, because the
// value is base64 and the latter would turn its "+" into a space.
func (c *SiplahClient) tokenXSRF() string {
	if c.http.Jar == nil {
		return ""
	}

	for _, cookie := range c.http.Jar.Cookies(c.base) {
		if cookie.Name != siplahCookieXSRF {
			continue
		}
		if token, err := url.PathUnescape(cookie.Value); err == nil {
			return token
		}
	}

	return ""
}

// galatSiplah reports an unexpected status. Only Laravel's own "message" is carried
// along, never the raw body, which could be a whole HTML page or account data.
func galatSiplah(langkah string, status int, body []byte) error {
	var pesan struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &pesan)

	return fmt.Errorf("siplah: %s: status %d: %s", langkah, status, pesan.Message)
}

var _ SiplahGateway = (*SiplahClient)(nil)
