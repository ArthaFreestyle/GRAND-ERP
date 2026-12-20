-- Fakta tentang barangnya sendiri, sama di kanal penjualan mana pun. Semula disimpan di
-- siplah_pengajuan, sehingga kanal kedua akan meminta semuanya diketik ulang.
--
-- Semuanya boleh kosong: produk lama belum punya datanya, dan barang yang tidak dijual
-- daring tidak membutuhkannya. NULL berarti "belum diisi", beda dari 0 atau false.
-- Kanal yang mewajibkannya memeriksa kelengkapannya sendiri saat produk diajukan.
ALTER TABLE product
    ADD COLUMN deskripsi   TEXT,
    -- Berat dan dimensi untuk satu satuan dasar, sama dengan harga yang dikirim ke kanal.
    ADD COLUMN berat_gram  BIGINT,
    ADD COLUMN panjang_cm  BIGINT,
    ADD COLUMN lebar_cm    BIGINT,
    ADD COLUMN tinggi_cm   BIGINT,
    ADD COLUMN is_domestik BOOLEAN,
    ADD COLUMN is_umkm     BOOLEAN,
    ADD COLUMN garansi     TEXT,
    ADD CONSTRAINT product_deskripsi_check CHECK (btrim(deskripsi) <> ''),
    ADD CONSTRAINT product_ukuran_check CHECK (
        berat_gram >= 0 AND panjang_cm >= 0 AND lebar_cm >= 0 AND tinggi_cm >= 0
    );

UPDATE product p SET
    deskripsi   = a.deskripsi,
    berat_gram  = a.berat_gram,
    panjang_cm  = a.panjang_cm,
    lebar_cm    = a.lebar_cm,
    tinggi_cm   = a.tinggi_cm,
    is_domestik = a.is_domestik,
    is_umkm     = a.is_umkm,
    garansi     = a.garansi
FROM siplah_pengajuan a
WHERE a.id_product = p.id;

ALTER TABLE siplah_pengajuan DROP CONSTRAINT siplah_pengajuan_angka_check;
ALTER TABLE siplah_pengajuan
    DROP COLUMN deskripsi,
    DROP COLUMN berat_gram,
    DROP COLUMN panjang_cm,
    DROP COLUMN lebar_cm,
    DROP COLUMN tinggi_cm,
    DROP COLUMN is_domestik,
    DROP COLUMN is_umkm,
    DROP COLUMN garansi,
    ADD CONSTRAINT siplah_pengajuan_angka_check CHECK (qty_tersedia >= 0 AND min_pesan >= 1);
