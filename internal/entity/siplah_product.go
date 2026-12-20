package entity

// SiplahProduct is one listing on the SIPLah seller portal, mirrored as is. It is not
// an entity.Product: it has no kode_barang or satuan, and QtyTersedia is what the
// storefront displays, never stock.
//
// Prices are text, like every other NUMERIC here, so no float64 touches them.
type SiplahProduct struct {
	ID           int64
	Nama         string
	Jenis        string
	Harga        string
	HargaZona1   *string
	HargaZona2   *string
	HargaZona3   *string
	HargaZona4   *string
	HargaZona5A  *string
	HargaZona5B  *string
	QtyTersedia  int64
	Ketersediaan string
	Status       string
	KenaPajak    bool
	IDKatalog    *string
	PathGambar   *string
	CatatanAdmin *string
}
