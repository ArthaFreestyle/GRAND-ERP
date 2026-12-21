package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/repository"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

// keranjangMaksTidakPasti is how many unanswered items in a row stop a task. One is a
// blip; several in a row is the portal or the network gone, and carrying on would only
// pile up items nobody can tell went in.
const keranjangMaksTidakPasti = 3

// SiplahKeranjangUseCase fills a buyer's cart on the SIPLah Tokoladang storefront with a
// session the buyer handed over, one item at a time, in the background.
//
// It runs inside the web process rather than the worker, on purpose: the buyer's cookies
// are their login, and a goroutine is the one place they can live for the length of the
// task without being written to Redis or anywhere else. The cost is that a restart of
// `web` abandons a running task; it is never resumed, since resuming would need the
// cookies kept at rest.
type SiplahKeranjangUseCase struct {
	DB                        *sql.DB
	Log                       *logrus.Logger
	Validate                  *validator.Validate
	Gateway                   repository.SiplahPembeliGateway
	SiplahPengajuanRepository *repository.SiplahPengajuanRepository
	TugasRepository           *repository.TugasRepository

	// Jeda is the pause between two items, so the storefront is not flooded.
	Jeda time.Duration
	// BatasPerBarang bounds one item's request; it sizes the task's overall deadline.
	BatasPerBarang time.Duration

	// Latar starts the background run. A seam for tests, which run it in place; never
	// anything a client can reach.
	Latar func(func())
}

func NewSiplahKeranjangUseCase(
	db *sql.DB, log *logrus.Logger, validate *validator.Validate,
	gateway repository.SiplahPembeliGateway, siplahPengajuanRepository *repository.SiplahPengajuanRepository,
	tugasRepository *repository.TugasRepository, jeda, batasPerBarang time.Duration,
) *SiplahKeranjangUseCase {
	return &SiplahKeranjangUseCase{
		DB: db, Log: log, Validate: validate, Gateway: gateway,
		SiplahPengajuanRepository: siplahPengajuanRepository, TugasRepository: tugasRepository,
		Jeda: jeda, BatasPerBarang: batasPerBarang,
		Latar: func(f func()) { go f() },
	}
}

// kunciKeranjang is one running fill per ERP user. Two at once would interleave into
// the same cart and make neither task's report true.
func kunciKeranjang(idUser int64) string { return fmt.Sprintf("siplah_keranjang:%d", idUser) }

// Isi checks the request, creates the task, starts it, and returns at once.
func (u *SiplahKeranjangUseCase) Isi(ctx context.Context, request *model.IsiKeranjangSiplahRequest) (*model.TugasResponse, error) {
	if err := u.Validate.Struct(request); err != nil {
		return nil, err
	}

	sesi, err := repository.NewSesiPembeliSiplah(repository.CookiePembeliSiplah{
		XSRFToken:        request.Cookie.XSRFToken,
		APISiplahSession: request.Cookie.APISiplahSession,
		BuyerRead:        request.Cookie.BuyerRead,
	})
	if err != nil {
		return nil, model.Invalid("cookie." + err.Error())
	}

	barang, err := u.siapkanBarang(ctx, request.Barang)
	if err != nil {
		return nil, err
	}

	id := uuid.NewString()
	batas := time.Duration(len(barang))*(u.BatasPerBarang+u.Jeda) + time.Minute

	pemegang, ok, err := u.TugasRepository.Kunci(ctx, kunciKeranjang(request.ActorID), id, batas+time.Minute)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, model.Conflict("masih ada pengisian keranjang SIPLah yang berjalan: tugas " + pemegang)
	}

	sekarang := time.Now()
	tugas := &model.TugasResponse{
		ID: id, Jenis: model.JenisTugasSiplahKeranjang, Status: model.TugasAntre,
		Pesan: fmt.Sprintf("Menunggu giliran, %d barang", len(barang)), DibuatAt: sekarang,
	}
	hasil := &model.SiplahKeranjangHasil{BelumDikirim: len(barang), Barang: barang}

	if err := simpanTugas(ctx, u.TugasRepository, request.ActorID, tugas, hasil); err != nil {
		_ = u.TugasRepository.LepasKunci(ctx, kunciKeranjang(request.ActorID), id)

		return nil, err
	}

	// Copied, so the goroutine never shares the response the caller is about to encode.
	salinan := *tugas
	u.Latar(func() { u.jalankan(request.ActorID, &salinan, hasil, sesi, batas) })

	return tugas, nil
}

// siapkanBarang resolves every item to a listing before anything is sent, so a basket
// with one bad line is refused whole rather than half-filled.
func (u *SiplahKeranjangUseCase) siapkanBarang(ctx context.Context, req []model.BarangKeranjangSiplahReq) ([]model.SiplahKeranjangBarang, error) {
	var idProduk []int64
	for i, b := range req {
		if (b.IDProduct == nil) == (b.IDListing == nil) {
			return nil, model.Invalid(fmt.Sprintf("barang ke-%d: isi tepat satu dari id_product atau id_listing", i+1))
		}
		if b.IDProduct != nil {
			idProduk = append(idProduk, *b.IDProduct)
		}
	}

	listing := map[int64][]string{}
	if len(idProduk) > 0 {
		var err error
		if listing, err = u.SiplahPengajuanRepository.ListingPerProduk(ctx, u.DB, idProduk); err != nil {
			return nil, err
		}
	}

	barang := make([]model.SiplahKeranjangBarang, len(req))
	baris := make(map[int64]int, len(req))

	for i, b := range req {
		var idListing int64

		if b.IDListing != nil {
			idListing = *b.IDListing
		} else {
			daftar := listing[*b.IDProduct]
			switch len(daftar) {
			case 0:
				return nil, model.Invalid(fmt.Sprintf("barang ke-%d: produk %d belum tertaut ke listing SIPLah Tokoladang", i+1, *b.IDProduct))
			case 1:
			default:
				return nil, model.Invalid(fmt.Sprintf("barang ke-%d: produk %d punya beberapa listing SIPLah (%s); kirim id_listing yang dimaksud",
					i+1, *b.IDProduct, strings.Join(daftar, ", ")))
			}

			var err error
			if idListing, err = strconv.ParseInt(daftar[0], 10, 64); err != nil {
				return nil, model.Invalid(fmt.Sprintf("barang ke-%d: listing %q bukan id SIPLah", i+1, daftar[0]))
			}
		}

		// Every add accumulates in the cart, so one listing twice is two quantities
		// summed, almost certainly not what was meant.
		if j, ada := baris[idListing]; ada {
			return nil, model.Invalid(fmt.Sprintf("barang ke-%d dan ke-%d menunjuk listing SIPLah yang sama (%d); gabungkan qty-nya", j+1, i+1, idListing))
		}
		baris[idListing] = i

		barang[i] = model.SiplahKeranjangBarang{
			IDProduct: b.IDProduct, IDListing: idListing, Qty: b.Qty, Status: model.KeranjangBelumDikirim,
		}
	}

	return barang, nil
}

// jalankan sends the items in order. Each write of the task uses its own short context,
// so a task past its deadline can still record that it stopped.
func (u *SiplahKeranjangUseCase) jalankan(idUser int64, tugas *model.TugasResponse, hasil *model.SiplahKeranjangHasil,
	sesi *repository.SesiPembeliSiplah, batas time.Duration,
) {
	ctx, cancel := context.WithTimeout(context.Background(), batas)
	defer cancel()

	log := u.Log.WithFields(logrus.Fields{"tugas": tugas.ID, "id_user": idUser})

	simpan := func() {
		c, cl := context.WithTimeout(context.Background(), 5*time.Second)
		defer cl()
		if err := simpanTugas(c, u.TugasRepository, idUser, tugas, hasil); err != nil {
			log.WithError(err).Error("siplah keranjang: simpan tugas gagal")
		}
	}

	defer func() {
		c, cl := context.WithTimeout(context.Background(), 5*time.Second)
		defer cl()
		if err := u.TugasRepository.LepasKunci(c, kunciKeranjang(idUser), tugas.ID); err != nil {
			log.WithError(err).Error("siplah keranjang: lepas kunci gagal")
		}
	}()

	defer func() {
		if r := recover(); r != nil {
			log.WithField("panic", r).Error("siplah keranjang: berhenti karena panic")
			gagalkan(tugas, "kesalahan internal; barang yang belum dikirim tidak dikirim")
			simpan()
		}
	}()

	tugas.Status = model.TugasBerjalan
	simpan()

	n := len(hasil.Barang)
	tidakPastiBeruntun := 0

	for i := range hasil.Barang {
		b := &hasil.Barang[i]

		if i > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(u.Jeda):
			}
		}
		if ctx.Err() != nil {
			gagalkan(tugas, "batas waktu tugas habis sebelum semua barang terkirim")
			simpan()

			return
		}

		tugas.Pesan = fmt.Sprintf("Memproses barang %d/%d", i+1, n)

		pesan, err := u.Gateway.TambahKeranjang(ctx, sesi, b.IDListing, b.Qty)

		switch {
		case err == nil:
			b.Status, b.Pesan = model.KeranjangBerhasil, pesan
			hasil.Berhasil++
			tidakPastiBeruntun = 0
		case errors.Is(err, repository.ErrSiplahKeranjangDitolak):
			b.Status, b.Pesan = model.KeranjangDitolak, err.Error()
			hasil.Ditolak++
			tidakPastiBeruntun = 0
		case errors.Is(err, repository.ErrSiplahSesiPembeliDitolak):
			gagalkan(tugas, "sesi pembeli SIPLah ditolak (cookie kedaluwarsa atau sudah logout); "+
				"ambil cookie baru dari browser lalu kirim ulang barang yang BELUM_DIKIRIM")
			simpan()

			return
		case errors.Is(err, repository.ErrSiplahBelumTerkirim):
			gagalkan(tugas, "SIPLah menolak permintaan sebelum keranjang disentuh ("+err.Error()+
				"); kirim ulang barang yang BELUM_DIKIRIM nanti")
			simpan()

			return
		default:
			b.Status, b.Pesan = model.KeranjangTidakPasti, err.Error()
			hasil.TidakPasti++
			tidakPastiBeruntun++
		}

		if b.Status != model.KeranjangBelumDikirim {
			hasil.BelumDikirim--
		}
		tugas.Progress = (i + 1) * 100 / n

		if tidakPastiBeruntun >= keranjangMaksTidakPasti {
			gagalkan(tugas, fmt.Sprintf("%d barang berturut-turut tanpa jawaban dari SIPLah; "+
				"periksa keranjang untuk yang TIDAK_PASTI sebelum mengirim ulang", tidakPastiBeruntun))
			simpan()

			return
		}

		simpan()
	}

	tugas.Status = model.TugasSelesai
	tugas.Pesan = fmt.Sprintf("Selesai: %d berhasil, %d ditolak, %d tidak pasti", hasil.Berhasil, hasil.Ditolak, hasil.TidakPasti)
	simpan()
}

func gagalkan(tugas *model.TugasResponse, alasan string) {
	tugas.Status = model.TugasGagal
	tugas.Pesan = "Berhenti"
	tugas.Error = &alasan
}
