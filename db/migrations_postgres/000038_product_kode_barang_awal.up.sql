-- kode_barang boleh diganti lewat PATCH /product/{id}: 453 produk dari seeder 006 lahir
-- dengan kode SIPLAH-<id listing> dan perlu memakai barcode aslinya.
--
-- kode_barang_awal menyimpan kode saat produk lahir, diisi sekali pada penggantian
-- pertama; NULL berarti kodenya belum pernah diganti. Pembacanya adalah seeder 005, 006,
-- dan 007, yang jalan setiap `docker compose up`: tanpa jejak ini kode lama terlihat
-- belum ada dan produknya dibuat ulang sebagai barang dobel.
--
-- Sengaja tidak unik. Kode yang sudah ditinggalkan boleh dipakai produk lain, dan produk
-- itu pun kelak boleh berganti kode.
ALTER TABLE product ADD COLUMN kode_barang_awal VARCHAR;

-- Trigger, bukan SET di ProductRepository.Update: penggantian lewat jalur mana pun, termasuk psql,
-- harus meninggalkan jejak yang sama.
CREATE FUNCTION product_catat_kode_awal() RETURNS TRIGGER AS $$
BEGIN
    NEW.kode_barang_awal := COALESCE(OLD.kode_barang_awal, OLD.kode_barang);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER product_catat_kode_awal
    BEFORE UPDATE ON product
    FOR EACH ROW
    WHEN (NEW.kode_barang IS DISTINCT FROM OLD.kode_barang)
    EXECUTE FUNCTION product_catat_kode_awal();
