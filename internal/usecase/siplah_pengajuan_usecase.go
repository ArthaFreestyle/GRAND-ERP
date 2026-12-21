package usecase

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"Arthafreestyle/ERP/internal/entity"
	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/model/converter"
	"Arthafreestyle/ERP/internal/repository"

	"github.com/go-playground/validator/v10"
	"github.com/sirupsen/logrus"
)

// satuanSiplah is the unit list of SIPLah's own template.
var satuanSiplah = []string{
	"PCS", "BUAH", "BOTOL", "BATANG", "KOTAK", "UNIT", "SET", "BOX", "PAK", "DUS", "SAK", "GRAM", "KG",
	"CM", "METER", "KUBIK", "LITER", "EKSEMPLAR", "LEMBAR", "RIM", "PAKET", "LUSIN", "KODI", "GROSS",
	"ROLL", "RENTENG", "HARI", "PAIL", "KALENG", "BUNGKUS",
}

// SiplahPengajuanUseCase manages the queue of products to be created on SIPLah
// Tokoladang. It never talks to the portal; the worker's SiplahUseCase does.
type SiplahPengajuanUseCase struct {
	DB                        *sql.DB
	Log                       *logrus.Logger
	Validate                  *validator.Validate
	SiplahPengajuanRepository *repository.SiplahPengajuanRepository
}

func NewSiplahPengajuanUseCase(
	db *sql.DB, log *logrus.Logger, validate *validator.Validate,
	siplahPengajuanRepository *repository.SiplahPengajuanRepository,
) *SiplahPengajuanUseCase {
	return &SiplahPengajuanUseCase{
		DB: db, Log: log, Validate: validate, SiplahPengajuanRepository: siplahPengajuanRepository,
	}
}

// siapkanSiplah turns a product into what the portal accepts, or says why it cannot.
// Run when queueing, for the early message, and again when sending, because the product
// may have changed in between.
func siapkanSiplah(c *entity.SiplahCalonProduk, a *entity.SiplahPengajuan) (*repository.SiplahProdukBaru, string) {
	if !c.IsAktif {
		return nil, "produk sudah nonaktif"
	}
	if c.Harga == nil {
		return nil, "belum ada harga jual yang berlaku untuk satuan dasarnya"
	}

	harga, err := parseNumeric(*c.Harga)
	if err != nil || !isWholeNumber(harga) || harga.Sign() <= 0 {
		return nil, "harga jual harus rupiah bulat di atas nol"
	}

	satuan := strings.ToUpper(strings.TrimSpace(c.Satuan))
	if satuan == "PACK" {
		satuan = "PAK"
	}
	if !slices.Contains(satuanSiplah, satuan) {
		return nil, fmt.Sprintf("satuan %s tidak dikenal SIPLah", c.Satuan)
	}

	if kurang := spesifikasiKurang(&c.ProductSpesifikasi); len(kurang) > 0 {
		return nil, "lengkapi dulu di data produk: " + strings.Join(kurang, ", ")
	}

	garansi, merek := "", ""
	if c.Garansi != nil {
		garansi = *c.Garansi
	}
	if c.Merek != nil {
		merek = *c.Merek
	}

	return &repository.SiplahProdukBaru{
		SKU:        c.KodeBarang,
		Nama:       strings.Join(strings.Fields(c.Nama), " "),
		Harga:      formatNumeric(harga, 0),
		Satuan:     satuan,
		Deskripsi:  *c.Deskripsi,
		BeratGram:  *c.BeratGram,
		PanjangCM:  *c.PanjangCM,
		LebarCM:    *c.LebarCM,
		TinggiCM:   *c.TinggiCM,
		IsDomestik: *c.IsDomestik,
		IsUMKM:     *c.IsUMKM,
		Garansi:    garansi,
		Merek:      merek,
		Pengajuan:  *a,
	}, ""
}

// spesifikasiKurang names every field the portal requires that is still empty, all at once
// so the operator does not find them one refusal at a time. Garansi is optional there.
func spesifikasiKurang(s *entity.ProductSpesifikasi) []string {
	var kurang []string

	for _, k := range []struct {
		nama   string
		kosong bool
	}{
		{"deskripsi", s.Deskripsi == nil},
		{"berat_gram", s.BeratGram == nil},
		{"panjang_cm", s.PanjangCM == nil},
		{"lebar_cm", s.LebarCM == nil},
		{"tinggi_cm", s.TinggiCM == nil},
		{"is_domestik", s.IsDomestik == nil},
		{"is_umkm", s.IsUMKM == nil},
	} {
		if k.kosong {
			kurang = append(kurang, k.nama)
		}
	}

	return kurang
}

// Ajukan queues many products in one transaction: all of them or none, so a rejected row
// never leaves the caller guessing which of the others went in.
func (c *SiplahPengajuanUseCase) Ajukan(ctx context.Context, request *model.AjukanSiplahRequest) ([]model.SiplahPengajuanResponse, error) {
	if err := c.Validate.Struct(request); err != nil {
		return nil, err
	}

	idProduct := make([]int64, len(request.Items))
	idKategori := make([]int64, len(request.Items))
	terlihat := make(map[int64]struct{}, len(request.Items))

	for i := range request.Items {
		item := &request.Items[i]
		if _, ganda := terlihat[item.IDProduct]; ganda {
			return nil, model.Invalid(fmt.Sprintf("produk %d disebut lebih dari sekali", item.IDProduct))
		}
		terlihat[item.IDProduct] = struct{}{}
		idProduct[i] = item.IDProduct
		idKategori[i] = item.IDKategori
	}

	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	calon, err := c.SiplahPengajuanRepository.FindCalonBatch(ctx, tx, idProduct, tanggalHargaJual(time.Now()))
	if err != nil {
		return nil, err
	}

	kategori, err := c.SiplahPengajuanRepository.FindKategoriBatch(ctx, tx, idKategori)
	if err != nil {
		return nil, err
	}

	etalase, err := c.SiplahPengajuanRepository.FindEtalase(ctx, tx)
	if err != nil {
		return nil, err
	}
	adaEtalase := make(map[int64]struct{}, len(etalase))
	for _, e := range etalase {
		adaEtalase[e.ID] = struct{}{}
	}

	for i := range request.Items {
		item := &request.Items[i]

		p, ada := calon[item.IDProduct]
		if !ada {
			return nil, model.Invalid(fmt.Sprintf("produk %d tidak ada", item.IDProduct))
		}

		nama, ada := kategori[item.IDKategori]
		if !ada {
			return nil, model.Invalid(fmt.Sprintf("%s: kategori SIPLah %d tidak ada", p.KodeBarang, item.IDKategori))
		}
		// Only the goods form has been seen on the wire, so a service is not guessed at.
		if strings.HasPrefix(nama, "Jasa") {
			return nil, model.Invalid(fmt.Sprintf("%s: kategori jasa belum didukung", p.KodeBarang))
		}

		if item.IDEtalase != nil {
			if _, ada := adaEtalase[*item.IDEtalase]; !ada {
				return nil, model.Invalid(fmt.Sprintf(
					"%s: etalase SIPLah %d tidak ada pada sinkronisasi terakhir", p.KodeBarang, *item.IDEtalase))
			}
		}

		if p.Tertaut {
			return nil, model.Conflict(fmt.Sprintf("%s sudah ada di SIPLah", p.KodeBarang))
		}

		pengajuan := converter.ItemToSiplahPengajuan(item, request.ActorID)
		if _, alasan := siapkanSiplah(&p, pengajuan); alasan != "" {
			return nil, model.Invalid(p.KodeBarang + ": " + alasan)
		}

		tersimpan, err := c.SiplahPengajuanRepository.Simpan(ctx, tx, pengajuan)
		if err != nil {
			return nil, err
		}
		if !tersimpan {
			return nil, model.Conflict(fmt.Sprintf("%s sedang atau sudah dikirim ke SIPLah", p.KodeBarang))
		}
	}

	list, _, err := c.SiplahPengajuanRepository.Search(ctx, tx, "", "", idProduct, len(idProduct), 0)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return keResponsPengajuan(list), nil
}

func (c *SiplahPengajuanUseCase) Search(ctx context.Context, request *model.ListSiplahPengajuanRequest) ([]model.SiplahPengajuanResponse, *model.PageMetadata, error) {
	request.Normalize()
	if err := c.Validate.Struct(request); err != nil {
		return nil, nil, err
	}

	list, total, err := c.SiplahPengajuanRepository.Search(
		ctx, c.DB, request.Search, request.Status, nil, request.Size, request.Offset())
	if err != nil {
		return nil, nil, err
	}

	return keResponsPengajuan(list), pageMetadata(&request.PageRequest, total), nil
}

func (c *SiplahPengajuanUseCase) SearchKategori(ctx context.Context, request *model.ListSiplahKategoriRequest) ([]model.SiplahKategoriResponse, *model.PageMetadata, error) {
	request.Normalize()
	if err := c.Validate.Struct(request); err != nil {
		return nil, nil, err
	}

	list, total, err := c.SiplahPengajuanRepository.SearchKategori(ctx, c.DB, request.Search, request.Size, request.Offset())
	if err != nil {
		return nil, nil, err
	}

	responses := make([]model.SiplahKategoriResponse, len(list))
	for i, k := range list {
		responses[i] = model.SiplahKategoriResponse{ID: k.ID, Nama: k.Nama}
	}

	return responses, pageMetadata(&request.PageRequest, total), nil
}

// Etalase lists the seller's shelves as of the last sync. Empty until the worker has run.
func (c *SiplahPengajuanUseCase) Etalase(ctx context.Context) ([]model.SiplahEtalaseResponse, error) {
	list, err := c.SiplahPengajuanRepository.FindEtalase(ctx, c.DB)
	if err != nil {
		return nil, err
	}

	responses := make([]model.SiplahEtalaseResponse, len(list))
	for i, e := range list {
		responses[i] = model.SiplahEtalaseResponse{ID: e.ID, Nama: e.Nama}
	}

	return responses, nil
}

// Hapus withdraws a queued product. Once it may have reached the portal the row stays.
func (c *SiplahPengajuanUseCase) Hapus(ctx context.Context, request *model.HapusSiplahPengajuanRequest) error {
	if err := c.Validate.Struct(request); err != nil {
		return err
	}

	terhapus, err := c.SiplahPengajuanRepository.Hapus(ctx, c.DB, request.IDProduct)
	if err != nil {
		return err
	}
	if terhapus {
		return nil
	}

	_, total, err := c.SiplahPengajuanRepository.Search(ctx, c.DB, "", "", []int64{request.IDProduct}, 1, 0)
	if err != nil {
		return err
	}
	if total == 0 {
		return model.NotFound("pengajuan not found")
	}

	return model.Conflict("produk sedang atau sudah dikirim ke SIPLah")
}

func keResponsPengajuan(list []entity.SiplahPengajuan) []model.SiplahPengajuanResponse {
	responses := make([]model.SiplahPengajuanResponse, len(list))
	for i := range list {
		responses[i] = converter.SiplahPengajuanToResponse(&list[i])
	}

	return responses
}
