package converter

import (
	"Arthafreestyle/ERP/internal/entity"
	"Arthafreestyle/ERP/internal/model"
)

func ProductGambarToResponse(gambar *entity.ProductGambar) *model.ProductGambarResponse {
	return &model.ProductGambarResponse{
		ID:          gambar.ID,
		IDProduct:   gambar.IDProduct,
		NamaAsli:    gambar.NamaAsli,
		Mime:        gambar.Mime,
		UkuranByte:  gambar.UkuranByte,
		IsThumbnail: gambar.IsThumbnail,
		CreatedAt:   gambar.CreatedAt,
		CreatedBy:   gambar.CreatedBy,
	}
}

// ProductGambarToResponses always returns a non-nil slice, so a product without
// pictures serialises as [] rather than null.
func ProductGambarToResponses(list []entity.ProductGambar) []model.ProductGambarResponse {
	responses := make([]model.ProductGambarResponse, len(list))
	for i := range list {
		responses[i] = *ProductGambarToResponse(&list[i])
	}

	return responses
}
