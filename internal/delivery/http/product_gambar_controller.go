package http

import (
	"strconv"

	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/usecase"

	"github.com/gofiber/fiber/v3"
	"github.com/sirupsen/logrus"
)

// ProductGambarController binds product pictures to HTTP — parse, call, write.
type ProductGambarController struct {
	Log     *logrus.Logger
	UseCase *usecase.ProductGambarUseCase
}

func NewProductGambarController(log *logrus.Logger, useCase *usecase.ProductGambarUseCase) *ProductGambarController {
	return &ProductGambarController{Log: log, UseCase: useCase}
}

func (c *ProductGambarController) Upload(ctx fiber.Ctx) error {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return model.Invalid("id must be an integer")
	}

	header, err := ctx.FormFile(fieldBerkas)
	if err != nil {
		return model.Invalid("berkas is required as multipart field '" + fieldBerkas + "'")
	}

	berkas, err := header.Open()
	if err != nil {
		return model.Invalid("berkas tidak bisa dibaca")
	}
	defer func() {
		_ = berkas.Close()
	}()

	actor, err := actorID(ctx)
	if err != nil {
		return err
	}

	response, err := c.UseCase.Upload(ctx.Context(), &model.UploadProductGambarRequest{
		IDProduct:        id,
		NamaAsli:         header.Filename,
		Berkas:           berkas,
		UkuranDilaporkan: header.Size,
		ActorID:          actor,
	})
	if err != nil {
		return err
	}

	return ctx.Status(fiber.StatusCreated).JSON(model.WebResponse[*model.ProductGambarResponse]{Data: response})
}

// Isi streams one picture. The headers are DokumenController.Isi's except for caching: a
// product picture is not a supplier's invoice, and its bytes never change under one id,
// so the caller's own browser may keep it.
func (c *ProductGambarController) Isi(ctx fiber.Ctx) error {
	request, err := gambarRequest(ctx)
	if err != nil {
		return err
	}

	gambar, berkas, err := c.UseCase.Isi(ctx.Context(), request)
	if err != nil {
		return err
	}

	ctx.Set(fiber.HeaderContentType, gambar.Mime)
	ctx.Set(fiber.HeaderContentDisposition, dispositionLampiran(gambar.NamaAsli))
	ctx.Set("X-Content-Type-Options", "nosniff")
	ctx.Set(fiber.HeaderCacheControl, "private, max-age=86400")

	return ctx.SendStream(berkas, int(gambar.UkuranByte))
}

func (c *ProductGambarController) SetThumbnail(ctx fiber.Ctx) error {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return model.Invalid("id must be an integer")
	}

	request := new(model.SetProductThumbnailRequest)
	if err := ctx.Bind().Body(request); err != nil {
		return model.Invalid("malformed request body")
	}

	actor, err := actorID(ctx)
	if err != nil {
		return err
	}

	request.IDProduct = id
	request.ActorID = actor

	response, err := c.UseCase.SetThumbnail(ctx.Context(), request)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.ProductGambarResponse]{Data: response})
}

func (c *ProductGambarController) Delete(ctx fiber.Ctx) error {
	request, err := gambarRequest(ctx)
	if err != nil {
		return err
	}

	response, err := c.UseCase.Hapus(ctx.Context(), request)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.ProductGambarResponse]{Data: response})
}

// gambarRequest reads both ids off the path and the actor off the session.
func gambarRequest(ctx fiber.Ctx) (*model.ProductGambarRequest, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return nil, model.Invalid("id must be an integer")
	}

	idGambar, err := strconv.ParseInt(ctx.Params("id_gambar"), 10, 64)
	if err != nil {
		return nil, model.Invalid("id_gambar must be an integer")
	}

	actor, err := actorID(ctx)
	if err != nil {
		return nil, err
	}

	return &model.ProductGambarRequest{IDProduct: id, IDGambar: idGambar, ActorID: actor}, nil
}
