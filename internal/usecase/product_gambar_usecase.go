package usecase

import (
	"context"
	"database/sql"
	"fmt"
	"io"

	"Arthafreestyle/ERP/internal/entity"
	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/model/converter"
	"Arthafreestyle/ERP/internal/repository"

	"github.com/go-playground/validator/v10"
	"github.com/sirupsen/logrus"
)

// maxGambarPerProduct caps how many pictures one product may carry, the bound
// maxLampiranPerDokumen puts on documents.
const maxGambarPerProduct = 10

// mimeGambarProduk is narrower than mimeDiizinkan: a PDF is a fine invoice and not a
// picture of anything.
var mimeGambarProduk = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
}

// ProductGambarUseCase holds the rules for product pictures and the thumbnail.
//
// The invariant: a product with at least one picture always has a thumbnail. The first
// upload becomes it, and deleting it hands the role to the oldest one left. Anything
// listing products, here or on a marketplace, therefore only asks whether it is null.
type ProductGambarUseCase struct {
	DB                      *sql.DB
	Log                     *logrus.Logger
	Validate                *validator.Validate
	ProductGambarRepository *repository.ProductGambarRepository
	Storage                 repository.DokumenStorage
	MaxUkuranByte           int64
}

func NewProductGambarUseCase(
	db *sql.DB,
	log *logrus.Logger,
	validate *validator.Validate,
	productGambarRepository *repository.ProductGambarRepository,
	storage repository.DokumenStorage,
	maxUkuranByte int64,
) *ProductGambarUseCase {
	return &ProductGambarUseCase{
		DB:                      db,
		Log:                     log,
		Validate:                validate,
		ProductGambarRepository: productGambarRepository,
		Storage:                 storage,
		MaxUkuranByte:           maxUkuranByte,
	}
}

// Upload stores one picture. File first, row second, file removed if the row fails — the
// order DokumenUseCase.Upload explains.
func (c *ProductGambarUseCase) Upload(ctx context.Context, request *model.UploadProductGambarRequest) (*model.ProductGambarResponse, error) {
	if err := c.Validate.Struct(request); err != nil {
		return nil, err
	}

	berkas, err := simpanBerkas(
		ctx, c.Storage, c.Log, request.Berkas, request.UkuranDilaporkan, c.MaxUkuranByte,
		mimeGambarProduk, "jenis gambar tidak didukung; hanya JPEG dan PNG",
	)
	if err != nil {
		return nil, err
	}

	gambar := &entity.ProductGambar{
		IDProduct:  request.IDProduct,
		NamaAsli:   request.NamaAsli,
		PathSimpan: berkas.Nama,
		Mime:       berkas.Mime,
		UkuranByte: berkas.Ukuran,
		CreatedBy:  request.ActorID,
	}

	if err := c.catat(ctx, gambar); err != nil {
		hapusBerkasTanpaBaris(ctx, c.Storage, c.Log, berkas.Nama)

		return nil, err
	}

	return converter.ProductGambarToResponse(gambar), nil
}

// catat writes the row, and the thumbnail when this is the product's first picture.
func (c *ProductGambarUseCase) catat(ctx context.Context, gambar *entity.ProductGambar) error {
	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := c.ProductGambarRepository.LockProduct(ctx, tx, gambar.IDProduct); err != nil {
		return notFoundOnNoRows(err, "product not found")
	}

	ada, err := c.ProductGambarRepository.FindByProduct(ctx, tx, gambar.IDProduct)
	if err != nil {
		return err
	}
	if len(ada) >= maxGambarPerProduct {
		return model.Conflict(fmt.Sprintf("produk sudah memiliki %d gambar", maxGambarPerProduct))
	}

	if err := c.ProductGambarRepository.Create(ctx, tx, gambar); err != nil {
		return invalidOnForeignKey(err, "pengunggah tidak ditemukan")
	}

	if len(ada) == 0 {
		if err := c.ProductGambarRepository.SetThumbnail(ctx, tx, gambar.IDProduct, &gambar.ID, gambar.CreatedBy); err != nil {
			return err
		}
		gambar.IsThumbnail = true
	}

	return tx.Commit()
}

// Isi opens a picture for streaming. The caller closes the reader.
func (c *ProductGambarUseCase) Isi(ctx context.Context, request *model.ProductGambarRequest) (*model.ProductGambarResponse, io.ReadCloser, error) {
	if err := c.Validate.Struct(request); err != nil {
		return nil, nil, err
	}

	gambar, err := c.ProductGambarRepository.FindByID(ctx, c.DB, request.IDProduct, request.IDGambar)
	if err != nil {
		return nil, nil, notFoundOnNoRows(err, "gambar not found")
	}

	berkas, err := c.Storage.Buka(ctx, gambar.PathSimpan)
	if err != nil {
		c.Log.WithError(err).WithField("id_gambar", gambar.ID).Error("product_gambar row has no file behind it")

		return nil, nil, fmt.Errorf("buka gambar produk: %w", err)
	}

	return converter.ProductGambarToResponse(gambar), berkas, nil
}

// SetThumbnail makes an existing picture the product's thumbnail.
func (c *ProductGambarUseCase) SetThumbnail(ctx context.Context, request *model.SetProductThumbnailRequest) (*model.ProductGambarResponse, error) {
	if err := c.Validate.Struct(request); err != nil {
		return nil, err
	}

	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := c.ProductGambarRepository.LockProduct(ctx, tx, request.IDProduct); err != nil {
		return nil, notFoundOnNoRows(err, "product not found")
	}

	gambar, err := c.ProductGambarRepository.FindByID(ctx, tx, request.IDProduct, request.IDGambar)
	if err != nil {
		// Named in the body, not the path, so a miss is a 400.
		return nil, notFoundOnNoRowsAsInvalid(err, "id_gambar bukan gambar produk ini")
	}

	if err := c.ProductGambarRepository.SetThumbnail(ctx, tx, request.IDProduct, &gambar.ID, request.ActorID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	gambar.IsThumbnail = true

	return converter.ProductGambarToResponse(gambar), nil
}

// Hapus removes a picture for good, file and row: nothing references it but the
// thumbnail, which moves to the oldest picture left, or to NULL.
//
// The file goes before the commit, as in DokumenUseCase.Hapus: if the commit then fails
// the row is still there to retry with, whereas a file without a row is found by nobody.
func (c *ProductGambarUseCase) Hapus(ctx context.Context, request *model.ProductGambarRequest) (*model.ProductGambarResponse, error) {
	if err := c.Validate.Struct(request); err != nil {
		return nil, err
	}

	tx, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := c.ProductGambarRepository.LockProduct(ctx, tx, request.IDProduct); err != nil {
		return nil, notFoundOnNoRows(err, "product not found")
	}

	list, err := c.ProductGambarRepository.FindByProduct(ctx, tx, request.IDProduct)
	if err != nil {
		return nil, err
	}

	var dihapus *entity.ProductGambar
	var pengganti *int64

	for i := range list {
		switch {
		case list[i].ID == request.IDGambar:
			dihapus = &list[i]
		case pengganti == nil:
			pengganti = &list[i].ID
		}
	}

	if dihapus == nil {
		return nil, model.NotFound("gambar not found")
	}

	if dihapus.IsThumbnail {
		if err := c.ProductGambarRepository.SetThumbnail(ctx, tx, request.IDProduct, pengganti, request.ActorID); err != nil {
			return nil, err
		}
	}

	if err := c.ProductGambarRepository.Delete(ctx, tx, dihapus.ID); err != nil {
		return nil, err
	}

	if err := c.Storage.Hapus(ctx, dihapus.PathSimpan); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return converter.ProductGambarToResponse(dihapus), nil
}
