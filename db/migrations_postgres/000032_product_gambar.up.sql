-- Gambar produk dan thumbnail-nya.
--
-- Tabel sendiri, bukan baris dokumen dengan ref_table = 'product': lampiran dokumen
-- dikunci oleh status induknya (DRAFT) dan produk tidak punya status seperti itu,
-- sedangkan thumbnail butuh foreign key sungguhan, bukan referensi polimorfik.
-- Penyimpanan berkasnya tetap sama (dokumen.storage_path).
CREATE TABLE product_gambar (
    id          BIGSERIAL PRIMARY KEY,
    id_product  BIGINT       NOT NULL REFERENCES product (id),

    -- Nama dari klien, hanya untuk ditampilkan. Tidak pernah menyentuh filesystem.
    nama_asli   VARCHAR(255) NOT NULL,
    -- UUID + ekstensi dari MIME hasil sniffing, tanpa direktori.
    path_simpan VARCHAR(255) NOT NULL,
    mime        VARCHAR(128) NOT NULL,
    ukuran_byte BIGINT       NOT NULL,

    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_by  BIGINT       NOT NULL REFERENCES users (id),

    CONSTRAINT product_gambar_ukuran_byte_check CHECK (ukuran_byte > 0),
    -- Sasaran product_thumbnail_fkey di bawah, sekaligus indeks untuk mengambil semua
    -- gambar satu produk berurutan.
    CONSTRAINT product_gambar_product_id_key UNIQUE (id_product, id)
);

CREATE UNIQUE INDEX product_gambar_path_simpan_uidx ON product_gambar (path_simpan);

-- thumbnail menunjuk salah satu gambar produk ini, bukan menyalin path-nya: salinan
-- bisa tertinggal menunjuk berkas yang sudah dihapus. Foreign key-nya dua kolom supaya
-- produk A tidak bisa memakai gambar produk B. NULL berarti belum punya gambar.
ALTER TABLE product ADD COLUMN thumbnail BIGINT;
ALTER TABLE product ADD CONSTRAINT product_thumbnail_fkey
    FOREIGN KEY (id, thumbnail) REFERENCES product_gambar (id_product, id);
