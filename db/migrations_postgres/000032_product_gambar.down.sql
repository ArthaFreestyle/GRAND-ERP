-- Berkas gambarnya TIDAK ikut terhapus dari dokumen.storage_path: sesudah tabel ini
-- hilang, tidak ada lagi yang tahu berkas mana milik produk.
ALTER TABLE product DROP CONSTRAINT product_thumbnail_fkey;
ALTER TABLE product DROP COLUMN thumbnail;
DROP TABLE product_gambar;
