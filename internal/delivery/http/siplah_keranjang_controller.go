package http

import (
	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/usecase"

	"github.com/gofiber/fiber/v3"
	"github.com/sirupsen/logrus"
)

// SiplahKeranjangController starts cart fills on the SIPLah Tokoladang storefront.
type SiplahKeranjangController struct {
	Log     *logrus.Logger
	UseCase *usecase.SiplahKeranjangUseCase
}

func NewSiplahKeranjangController(log *logrus.Logger, useCase *usecase.SiplahKeranjangUseCase) *SiplahKeranjangController {
	return &SiplahKeranjangController{Log: log, UseCase: useCase}
}

// Isi answers 202, not 201: nothing exists yet but a task, and the client follows it at
// GET /tugas/{id}.
func (c *SiplahKeranjangController) Isi(ctx fiber.Ctx) error {
	request := new(model.IsiKeranjangSiplahRequest)
	if err := ctx.Bind().Body(request); err != nil {
		return model.Invalid("malformed request body")
	}

	actor, err := actorID(ctx)
	if err != nil {
		return err
	}

	request.ActorID = actor

	response, err := c.UseCase.Isi(ctx.Context(), request)
	if err != nil {
		return err
	}

	return ctx.Status(fiber.StatusAccepted).JSON(model.WebResponse[*model.TugasResponse]{Data: response})
}
