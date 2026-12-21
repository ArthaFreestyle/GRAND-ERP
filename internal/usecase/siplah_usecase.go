package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"Arthafreestyle/ERP/internal/entity"
	"Arthafreestyle/ERP/internal/repository"

	"github.com/sirupsen/logrus"
)

// siplahMaksHalaman stops the walk if the portal ever ignores the page number and
// answers the same page forever. At 15 products a page it is far above any real list.
const siplahMaksHalaman = 1000

// siplahMaksKirim caps the products created in one run, the limit SIPLah puts on its own
// bulk form. What is left waits for the next run.
const siplahMaksKirim = 120

// SiplahUseCase owns the worker job that syncs data with the SIPLah seller portal.
// Like RekonsiliasiUseCase it has no HTTP surface; the scheduler is its only caller.
//
// It mirrors the portal's product list into siplah_product, then, when KirimProduk is on,
// creates the products queued in siplah_pengajuan. It never writes product or kartu_stok.
//
// Products go one request at a time with JedaKirim in between. The portal has no bulk
// endpoint we know of: its Excel form appears to be read in the browser, which then posts
// rows like this one.
type SiplahUseCase struct {
	DB                      *sql.DB
	Log                     *logrus.Logger
	Gateway                 repository.SiplahGateway
	SiplahProductRepository *repository.SiplahProductRepository

	SiplahPengajuanRepository *repository.SiplahPengajuanRepository
	Email                     string
	Password                  string
	KirimProduk               bool
	JedaKirim                 time.Duration

	// The pictures sent with a product are read from the same store the web server
	// writes them to.
	ProductGambarRepository *repository.ProductGambarRepository
	Storage                 repository.DokumenStorage

	// NonaktifkanProduk lets the job switch off the listings of retired products. Set by
	// BootstrapWorker; off unless configured.
	NonaktifkanProduk bool
}

func NewSiplahUseCase(
	db *sql.DB, log *logrus.Logger, gateway repository.SiplahGateway,
	siplahProductRepository *repository.SiplahProductRepository,
	siplahPengajuanRepository *repository.SiplahPengajuanRepository, email, password string,
	kirimProduk bool, jedaKirim time.Duration,
	productGambarRepository *repository.ProductGambarRepository, storage repository.DokumenStorage,
) *SiplahUseCase {
	return &SiplahUseCase{
		DB:                      db,
		Log:                     log,
		Gateway:                 gateway,
		SiplahProductRepository: siplahProductRepository,

		SiplahPengajuanRepository: siplahPengajuanRepository,
		Email:                     email,
		Password:                  password,
		KirimProduk:               kirimProduk,
		JedaKirim:                 jedaKirim,

		ProductGambarRepository: productGambarRepository,
		Storage:                 storage,
	}
}

// Sinkron is the job body and matches worker.Job's Jalankan signature. The count is
// the number of products mirrored.
func (c *SiplahUseCase) Sinkron(ctx context.Context) (int, error) {
	if err := c.pastikanLogin(ctx); err != nil {
		return 0, err
	}

	if err := c.sinkronEtalase(ctx); err != nil {
		return 0, err
	}

	n, err := c.sinkronProduk(ctx)
	if err != nil {
		return 0, err
	}

	// Straight after the walk: that is what makes "not on the list" mean "not created".
	if err := c.selesaikanTertunda(ctx); err != nil {
		return n, err
	}

	if c.NonaktifkanProduk {
		if err := c.nonaktifkanListing(ctx); err != nil {
			return n, err
		}
	}

	if !c.KirimProduk {
		return n, nil
	}

	return n, c.kirimAntrean(ctx)
}

// nonaktifkanListing makes the storefront follow a product retired here. One way only: a
// listing switched off on the portal while its product is still active may have been
// switched off by hand, and only a person knows whether it should come back.
//
// The mirror's own status is the record of what is left to do, so nothing needs a queue:
// a request whose answer is lost is simply sent again after the next walk.
func (c *SiplahUseCase) nonaktifkanListing(ctx context.Context) error {
	ids, err := c.SiplahProductRepository.FindTertautNonaktif(ctx, c.DB, siplahMaksKirim)
	if err != nil {
		return err
	}

	for i, id := range ids {
		if i > 0 {
			if err := c.jeda(ctx); err != nil {
				return err
			}
		}

		err := c.Gateway.UbahStatusProduk(ctx, id, entity.SiplahStatusTidakTersedia)
		if errors.Is(err, repository.ErrSiplahProdukDitolak) {
			// Refused for this listing alone; it is tried again next run and logged each time.
			c.Log.WithError(err).WithField("id_listing", id).Warn("siplah: listing tidak bisa dinonaktifkan")

			continue
		}
		if err != nil {
			return err
		}

		if err := c.SiplahProductRepository.SetStatus(context.WithoutCancel(ctx), c.DB, id, entity.SiplahStatusTidakTersedia); err != nil {
			return err
		}

		c.Log.WithField("id_listing", id).Info("siplah: listing dinonaktifkan mengikuti produk")
	}

	return nil
}

// selesaikanTertunda settles the products whose answer never arrived. One that is not on
// the portal goes to GAGAL rather than back in the queue: the match is by name, so a
// person looks before anything is sent twice.
func (c *SiplahUseCase) selesaikanTertunda(ctx context.Context) error {
	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	ada, tidakAda, err := c.SiplahPengajuanRepository.TautkanTertunda(ctx, tx,
		"jawaban SIPLah tidak pernah diterima dan produknya tidak ditemukan di sana; periksa etalase, lalu ajukan lagi")
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	if ada+tidakAda > 0 {
		c.Log.WithFields(logrus.Fields{"ditemukan": ada, "tidak_ditemukan": tidakAda}).
			Warn("siplah: pengiriman yang tertunda diselesaikan")
	}

	return nil
}

// kirimAntrean creates the queued products until the queue is empty or the cap is hit. A
// product the portal refuses does not stop the rest; a problem with the portal does.
func (c *SiplahUseCase) kirimAntrean(ctx context.Context) error {
	terkirim, gagal := 0, 0
	defer func() {
		if terkirim+gagal > 0 {
			c.Log.WithFields(logrus.Fields{"terkirim": terkirim, "gagal": gagal}).Info("siplah: antrean produk diproses")
		}
	}()

	for i := range siplahMaksKirim {
		if i > 0 {
			if err := c.jeda(ctx); err != nil {
				return err
			}
		}

		pengajuan, err := c.SiplahPengajuanRepository.AmbilAntrean(ctx, c.DB)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("siplah: ambil antrean: %w", err)
		}

		alasan, err := c.kirimSatu(ctx, pengajuan)
		if err != nil {
			return err
		}

		if alasan == "" {
			terkirim++

			continue
		}

		gagal++
		c.Log.WithFields(logrus.Fields{"id_product": pengajuan.IDProduct, "alasan": alasan}).
			Warn("siplah: produk tidak bisa dibuat")
	}

	return nil
}

// kirimSatu sends one claimed product and records what became of it. A non-empty alasan is
// this product's own failure; an error means the run has to stop.
func (c *SiplahUseCase) kirimSatu(ctx context.Context, pengajuan *entity.SiplahPengajuan) (string, error) {
	// What happened on the portal must be written down even if the worker is shutting down.
	simpan := context.WithoutCancel(ctx)

	tutup := func(status string, pesan *string) error {
		return c.SiplahPengajuanRepository.SetStatus(simpan, c.DB, pengajuan.IDProduct, status, pesan)
	}

	calon, err := c.SiplahPengajuanRepository.FindCalonBatch(
		ctx, c.DB, []int64{pengajuan.IDProduct}, tanggalHargaJual(time.Now()))
	if err != nil {
		return "", errors.Join(err, tutup(entity.SiplahPengajuanAntre, nil))
	}

	produk := calon[pengajuan.IDProduct]
	if produk.Tertaut {
		return "", tutup(entity.SiplahPengajuanTerkirim, nil)
	}

	baru, alasan := siapkanSiplah(&produk, pengajuan)
	if alasan != "" {
		return alasan, tutup(entity.SiplahPengajuanGagal, &alasan)
	}

	baru.Gambar, err = c.unggahGambar(ctx, pengajuan.IDProduct)
	switch {
	case errors.Is(err, repository.ErrSiplahProdukDitolak), errors.Is(err, errGambarTakTerbaca):
		alasan = err.Error()

		return alasan, tutup(entity.SiplahPengajuanGagal, &alasan)
	case err != nil:
		// No product exists yet, whatever went wrong, so it goes back in the queue.
		return "", errors.Join(err, tutup(entity.SiplahPengajuanAntre, nil))
	}

	if len(baru.Gambar) > 0 {
		if err := c.jeda(ctx); err != nil {
			return "", errors.Join(err, tutup(entity.SiplahPengajuanAntre, nil))
		}
	}

	listing, err := c.Gateway.BuatProduk(ctx, baru)

	switch {
	case errors.Is(err, repository.ErrSiplahProdukDitolak):
		alasan = err.Error()

		return alasan, tutup(entity.SiplahPengajuanGagal, &alasan)
	case errors.Is(err, repository.ErrSiplahBelumTerkirim):
		return "", errors.Join(err, tutup(entity.SiplahPengajuanAntre, nil))
	case err != nil:
		// Nobody knows whether it was created, so the row stays in MENGIRIM for
		// selesaikanTertunda.
		return "", err
	}

	return "", c.catatTerkirim(simpan, pengajuan.IDProduct, listing)
}

// errGambarTakTerbaca marks a stored picture that cannot be read. Like a file the portal
// refuses, trying again next hour would fail the same way.
var errGambarTakTerbaca = errors.New("gambar produk tidak terbaca dari penyimpanan")

// unggahGambar uploads every picture of a product, the thumbnail first because the
// portal shows the first as the listing's own. Nothing is kept between attempts: a
// product sent again uploads again, which leaves the earlier files unused on the
// portal but never attaches a picture the product no longer has.
func (c *SiplahUseCase) unggahGambar(ctx context.Context, idProduct int64) ([]string, error) {
	gambar, err := c.ProductGambarRepository.FindByProduct(ctx, c.DB, idProduct)
	if err != nil {
		return nil, err
	}

	slices.SortStableFunc(gambar, func(a, b entity.ProductGambar) int {
		switch {
		case a.IsThumbnail == b.IsThumbnail:
			return 0
		case a.IsThumbnail:
			return -1
		default:
			return 1
		}
	})

	hasil := make([]string, 0, len(gambar))

	for i := range gambar {
		g := &gambar[i]

		if i > 0 {
			if err := c.jeda(ctx); err != nil {
				return nil, err
			}
		}

		isi, err := c.bacaGambar(ctx, g.PathSimpan)
		if err != nil {
			return nil, fmt.Errorf("%w: gambar %d: %w", errGambarTakTerbaca, g.ID, err)
		}

		path, err := c.Gateway.UnggahGambar(ctx, namaGambarSiplah(g), g.Mime, isi)
		if err != nil {
			return nil, err
		}

		hasil = append(hasil, path)
	}

	return hasil, nil
}

func (c *SiplahUseCase) bacaGambar(ctx context.Context, path string) ([]byte, error) {
	f, err := c.Storage.Buka(ctx, path)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = f.Close()
	}()

	return io.ReadAll(f)
}

// namaGambarSiplah names the upload from our own id, never from nama_asli: that is
// whatever the uploader's device called the file, and it would go into a header.
func namaGambarSiplah(g *entity.ProductGambar) string {
	ext := ".jpg"
	if g.Mime == "image/png" {
		ext = ".png"
	}

	return fmt.Sprintf("gambar-%d%s", g.ID, ext)
}

// jeda is the pause between two requests to the portal.
func (c *SiplahUseCase) jeda(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(c.JedaKirim):
		return nil
	}
}

// catatTerkirim links the product to its new listing. The mirror row goes in with it so
// the listing is visible before the next walk.
func (c *SiplahUseCase) catatTerkirim(ctx context.Context, idProduct int64, listing *entity.SiplahProduct) error {
	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := c.SiplahProductRepository.Upsert(ctx, tx, listing); err != nil {
		return err
	}
	if err := c.SiplahPengajuanRepository.Tautkan(ctx, tx, strconv.FormatInt(listing.ID, 10), idProduct); err != nil {
		return err
	}
	if err := c.SiplahPengajuanRepository.SetStatus(ctx, tx, idProduct, entity.SiplahPengajuanTerkirim, nil); err != nil {
		return err
	}

	return tx.Commit()
}

// sinkronProduk mirrors the whole list, not just its newest page: a price or quantity
// changed on an old listing does not move it to the front, so stopping early would
// leave it stale forever.
//
// Everything is fetched before the transaction opens, so a walk that fails halfway
// writes nothing and no transaction is held across dozens of HTTP calls.
func (c *SiplahUseCase) sinkronProduk(ctx context.Context) (int, error) {
	produk, err := c.ambilSemuaProduk(ctx)
	if err != nil {
		return 0, err
	}

	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	for i := range produk {
		if err := c.SiplahProductRepository.Upsert(ctx, tx, &produk[i]); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return len(produk), nil
}

// sinkronEtalase mirrors the seller's shelves. A shelf gone from the portal keeps its row,
// since a queued product may still name it; its stale stamp hides it from new choices.
func (c *SiplahUseCase) sinkronEtalase(ctx context.Context) error {
	etalase, err := c.Gateway.DaftarEtalase(ctx)
	if err != nil {
		return err
	}

	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	for i := range etalase {
		if err := c.SiplahProductRepository.UpsertEtalase(ctx, tx, &etalase[i]); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// ambilSemuaProduk walks the pages until an empty one. A listing added mid-walk pushes
// an already-seen one onto the next page, hence the dedupe; one removed mid-walk can
// hide a neighbour until the next run.
func (c *SiplahUseCase) ambilSemuaProduk(ctx context.Context) ([]entity.SiplahProduct, error) {
	var semua []entity.SiplahProduct
	terlihat := make(map[int64]struct{})

	for halaman := 1; halaman <= siplahMaksHalaman; halaman++ {
		produk, err := c.Gateway.DaftarProduk(ctx, halaman)
		if err != nil {
			return nil, err
		}
		if len(produk) == 0 {
			return semua, nil
		}

		for _, p := range produk {
			if _, ada := terlihat[p.ID]; ada {
				continue
			}
			terlihat[p.ID] = struct{}{}
			semua = append(semua, p)
		}
	}

	return nil, fmt.Errorf("siplah: daftar produk tidak berakhir setelah %d halaman", siplahMaksHalaman)
}

// pastikanLogin reuses the live session and logs in only when there is none, so a
// short interval does not become a stream of logins on the seller's account.
func (c *SiplahUseCase) pastikanLogin(ctx context.Context) error {
	aktif, err := c.Gateway.SesiAktif(ctx)
	if err != nil {
		return err
	}
	if aktif {
		c.Log.Debug("siplah: sesi masih berlaku")

		return nil
	}

	akun, err := c.Gateway.Login(ctx, c.Email, c.Password)
	if err != nil {
		return err
	}

	c.Log.WithFields(logrus.Fields{
		"id_akun":     akun.ID,
		"merchant_id": akun.MerchantID,
	}).Info("siplah: login berhasil")

	return nil
}
