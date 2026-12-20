-- Hanya produk yang ada di antrean yang punya tempat pulang; isian produk lain hilang.
ALTER TABLE siplah_pengajuan DROP CONSTRAINT siplah_pengajuan_angka_check;
ALTER TABLE siplah_pengajuan
    ADD COLUMN deskripsi   TEXT,
    ADD COLUMN berat_gram  BIGINT,
    ADD COLUMN panjang_cm  BIGINT,
    ADD COLUMN lebar_cm    BIGINT,
    ADD COLUMN tinggi_cm   BIGINT,
    ADD COLUMN is_domestik BOOLEAN,
    ADD COLUMN is_umkm     BOOLEAN,
    ADD COLUMN garansi     TEXT;

-- Bentuk lama mewajibkan semuanya. Antrean yang datanya sudah dikosongkan di product
-- jadi GAGAL, supaya nilai pengisi di bawah ini tidak pernah terkirim.
UPDATE siplah_pengajuan a SET
    deskripsi   = COALESCE(p.deskripsi, p.nama),
    berat_gram  = COALESCE(p.berat_gram, 0),
    panjang_cm  = COALESCE(p.panjang_cm, 0),
    lebar_cm    = COALESCE(p.lebar_cm, 0),
    tinggi_cm   = COALESCE(p.tinggi_cm, 0),
    is_domestik = COALESCE(p.is_domestik, false),
    is_umkm     = COALESCE(p.is_umkm, false),
    garansi     = p.garansi,
    status      = CASE WHEN a.status = 'ANTRE' AND num_nulls(
                      p.deskripsi, p.berat_gram, p.panjang_cm, p.lebar_cm, p.tinggi_cm,
                      p.is_domestik, p.is_umkm) > 0
                  THEN 'GAGAL' ELSE a.status END
FROM product p
WHERE p.id = a.id_product;

ALTER TABLE siplah_pengajuan
    ALTER COLUMN deskripsi   SET NOT NULL,
    ALTER COLUMN berat_gram  SET NOT NULL,
    ALTER COLUMN panjang_cm  SET NOT NULL,
    ALTER COLUMN lebar_cm    SET NOT NULL,
    ALTER COLUMN tinggi_cm   SET NOT NULL,
    ALTER COLUMN is_domestik SET NOT NULL,
    ALTER COLUMN is_umkm     SET NOT NULL,
    ADD CONSTRAINT siplah_pengajuan_deskripsi_check CHECK (btrim(deskripsi) <> ''),
    ADD CONSTRAINT siplah_pengajuan_angka_check CHECK (
        qty_tersedia >= 0 AND min_pesan >= 1 AND berat_gram >= 0
        AND panjang_cm >= 0 AND lebar_cm >= 0 AND tinggi_cm >= 0
    );

ALTER TABLE product
    DROP COLUMN deskripsi,
    DROP COLUMN berat_gram,
    DROP COLUMN panjang_cm,
    DROP COLUMN lebar_cm,
    DROP COLUMN tinggi_cm,
    DROP COLUMN is_domestik,
    DROP COLUMN is_umkm,
    DROP COLUMN garansi;
