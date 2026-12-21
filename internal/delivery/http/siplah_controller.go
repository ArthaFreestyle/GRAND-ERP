package http

import (
	"strconv"

	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/usecase"

	"github.com/gofiber/fiber/v3"
	"github.com/sirupsen/logrus"
)

// SiplahController binds the SIPLah Tokoladang product queue to HTTP.
type SiplahController struct {
	Log     *logrus.Logger
	UseCase *usecase.SiplahPengajuanUseCase
}

func NewSiplahController(log *logrus.Logger, useCase *usecase.SiplahPengajuanUseCase) *SiplahController {
	return &SiplahController{Log: log, UseCase: useCase}
}

func (c *SiplahController) Kategori(ctx fiber.Ctx) error {
	request := new(model.ListSiplahKategoriRequest)
	if err := ctx.Bind().Query(request); err != nil {
		return model.Invalid("malformed query parameters")
	}

	responses, paging, err := c.UseCase.SearchKategori(ctx.Context(), request)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.SiplahKategoriResponse]{Data: responses, Paging: paging})
}

func (c *SiplahController) Etalase(ctx fiber.Ctx) error {
	responses, err := c.UseCase.Etalase(ctx.Context())
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.SiplahEtalaseResponse]{Data: responses})
}

func (c *SiplahController) List(ctx fiber.Ctx) error {
	request := new(model.ListSiplahPengajuanRequest)
	if err := ctx.Bind().Query(request); err != nil {
		return model.Invalid("malformed query parameters")
	}

	responses, paging, err := c.UseCase.Search(ctx.Context(), request)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.SiplahPengajuanResponse]{Data: responses, Paging: paging})
}

func (c *SiplahController) Ajukan(ctx fiber.Ctx) error {
	request := new(model.AjukanSiplahRequest)
	if err := ctx.Bind().Body(request); err != nil {
		return model.Invalid("malformed request body")
	}

	actor, err := actorID(ctx)
	if err != nil {
		return err
	}

	request.ActorID = actor

	responses, err := c.UseCase.Ajukan(ctx.Context(), request)
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[[]model.SiplahPengajuanResponse]{Data: responses})
}

func (c *SiplahController) Hapus(ctx fiber.Ctx) error {
	id, err := strconv.ParseInt(ctx.Params("id_product"), 10, 64)
	if err != nil {
		return model.Invalid("id must be an integer")
	}

	if err := c.UseCase.Hapus(ctx.Context(), &model.HapusSiplahPengajuanRequest{IDProduct: id}); err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[bool]{Data: true})
}
