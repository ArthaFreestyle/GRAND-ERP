package http

import (
	"Arthafreestyle/ERP/internal/model"
	"Arthafreestyle/ERP/internal/usecase"

	"github.com/gofiber/fiber/v3"
	"github.com/sirupsen/logrus"
)

// TugasController reports background tasks to the user who started them.
type TugasController struct {
	Log     *logrus.Logger
	UseCase *usecase.TugasUseCase
}

func NewTugasController(log *logrus.Logger, useCase *usecase.TugasUseCase) *TugasController {
	return &TugasController{Log: log, UseCase: useCase}
}

func (c *TugasController) Get(ctx fiber.Ctx) error {
	actor, err := actorID(ctx)
	if err != nil {
		return err
	}

	response, err := c.UseCase.Get(ctx.Context(), &model.GetTugasRequest{ID: ctx.Params("id"), ActorID: actor})
	if err != nil {
		return err
	}

	return ctx.JSON(model.WebResponse[*model.TugasResponse]{Data: response})
}
