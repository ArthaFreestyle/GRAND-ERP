package converter

import (
	"Arthafreestyle/ERP/internal/entity"
	"Arthafreestyle/ERP/internal/model"
)

// Our API speaks the template's vocabulary, the portal its own.
var ketersediaanSiplah = map[string]string{"TERSEDIA": "ready stock", "PREORDER": "preorder"}

// ItemToSiplahPengajuan expects a validated item: every pointer is set.
func ItemToSiplahPengajuan(i *model.SiplahPengajuanItem, actorID int64) *entity.SiplahPengajuan {
	return &entity.SiplahPengajuan{
		IDProduct:    i.IDProduct,
		IDKategori:   i.IDKategori,
		IDEtalase:    i.IDEtalase,
		IDPajak:      *i.IDPajak,
		QtyTersedia:  *i.QtyTersedia,
		Ketersediaan: ketersediaanSiplah[i.Ketersediaan],
		MinPesan:     i.MinPesan,
		IsBekas:      *i.IsBekas,
		IsOngkir:     *i.IsOngkir,
		CreatedBy:    actorID,
	}
}

func SiplahPengajuanToResponse(a *entity.SiplahPengajuan) model.SiplahPengajuanResponse {
	ketersediaan := "TERSEDIA"
	if a.Ketersediaan == ketersediaanSiplah["PREORDER"] {
		ketersediaan = "PREORDER"
	}

	return model.SiplahPengajuanResponse{
		IDProduct:    a.IDProduct,
		KodeBarang:   a.KodeBarang,
		NamaProduct:  a.NamaProduct,
		IDKategori:   a.IDKategori,
		NamaKategori: a.NamaKategori,
		IDEtalase:    a.IDEtalase,
		NamaEtalase:  a.NamaEtalase,
		IDPajak:      a.IDPajak,
		QtyTersedia:  a.QtyTersedia,
		Ketersediaan: ketersediaan,
		MinPesan:     a.MinPesan,
		IsBekas:      a.IsBekas,
		IsOngkir:     a.IsOngkir,
		Status:       a.Status,
		PesanGagal:   a.PesanGagal,
		IDListing:    a.IDListing,
		DikirimAt:    a.DikirimAt,
		CreatedAt:    a.CreatedAt,
		UpdatedAt:    a.UpdatedAt,
	}
}
