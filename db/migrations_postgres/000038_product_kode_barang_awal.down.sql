-- Jejak kode awal hilang: seeder akan membuat ulang produk yang kodenya sudah diganti.
DROP TRIGGER product_catat_kode_awal ON product;
DROP FUNCTION product_catat_kode_awal();
ALTER TABLE product DROP COLUMN kode_barang_awal;
