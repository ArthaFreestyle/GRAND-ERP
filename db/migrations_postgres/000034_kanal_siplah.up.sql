-- SIPLah Tokoladang hanya salah satu kanal penjualan: ada SIPLah lain, dan nanti
-- mungkin marketplace. Penghubung product dengan listing karena itu jadi per kanal.
--
-- id_listing TEXT karena bentuk id milik tiap kanal, bukan milik kita. Dua kanal juga
-- bisa memakai angka yang sama, jadi kunci utamanya harus memuat kanal.
ALTER TABLE product_siplah RENAME TO product_kanal;
ALTER TABLE product_kanal RENAME COLUMN id_siplah TO id_listing;
ALTER TABLE product_kanal ALTER COLUMN id_listing TYPE TEXT USING id_listing::TEXT;
ALTER TABLE product_kanal ADD COLUMN kanal TEXT;
UPDATE product_kanal SET kanal = 'SIPLAH_TOKOLADANG';
ALTER TABLE product_kanal ALTER COLUMN kanal SET NOT NULL;
ALTER TABLE product_kanal DROP CONSTRAINT product_siplah_pkey;
ALTER TABLE product_kanal ADD CONSTRAINT product_kanal_pkey PRIMARY KEY (kanal, id_listing);
ALTER TABLE product_kanal RENAME CONSTRAINT product_siplah_id_product_fkey TO product_kanal_id_product_fkey;
DROP INDEX product_siplah_id_product_idx;
CREATE INDEX product_kanal_id_product_idx ON product_kanal (id_product, kanal);

-- Kategori milik SIPLah Tokoladang, id dari mereka. Isinya dari seeder 008.
CREATE TABLE siplah_kategori (
    id   BIGINT NOT NULL,
    nama TEXT   NOT NULL,

    CONSTRAINT siplah_kategori_pkey PRIMARY KEY (id)
);

-- Antrean produk yang akan dibuat di SIPLah Tokoladang, berisi kolom wajib template
-- tambah_produk_v9 yang tidak dimiliki product. Khusus kanal ini: kanal lain meminta
-- kolom lain, jadi punya tabelnya sendiri. Nama, SKU, harga, dan satuan tidak disalin
-- ke sini, tetapi dibaca dari product saat dikirim.
--
-- Tidak terisi otomatis saat product bertambah. Kategori dan pajak tidak bisa ditebak,
-- dan SIPLah meminta penyedia menyatakan kebenarannya dengan ancaman sanksi.
CREATE TABLE siplah_pengajuan (
    id_product    BIGINT      NOT NULL,
    id_kategori   BIGINT      NOT NULL,
    -- 0 = dikenakan PPN, selain itu alasan bebas PPN pada sheet "Kategori Pajak".
    -- Daftar mereka melompati 24.
    id_pajak      SMALLINT    NOT NULL,
    deskripsi     TEXT        NOT NULL,
    -- Angka etalase yang diketik, bukan stok. Stok tetap hanya dari kartu_stok.
    qty_tersedia  BIGINT      NOT NULL,
    ketersediaan  TEXT        NOT NULL,
    min_pesan     BIGINT      NOT NULL,
    berat_gram    BIGINT      NOT NULL,
    panjang_cm    BIGINT      NOT NULL,
    lebar_cm      BIGINT      NOT NULL,
    tinggi_cm     BIGINT      NOT NULL,
    is_bekas      BOOLEAN     NOT NULL,
    is_ongkir     BOOLEAN     NOT NULL,
    is_umkm       BOOLEAN     NOT NULL,
    is_domestik   BOOLEAN     NOT NULL,
    garansi       TEXT,
    -- MENGIRIM ditulis SEBELUM request berangkat. Baris yang tertinggal di sana berarti
    -- jawabannya tidak pernah sampai: produknya mungkin sudah terbuat, jadi tidak boleh
    -- dikirim ulang begitu saja.
    status        TEXT        NOT NULL DEFAULT 'ANTRE',
    pesan_gagal   TEXT,
    dikirim_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by    BIGINT      NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by    BIGINT,

    CONSTRAINT siplah_pengajuan_pkey PRIMARY KEY (id_product),
    CONSTRAINT siplah_pengajuan_id_product_fkey FOREIGN KEY (id_product) REFERENCES product (id),
    CONSTRAINT siplah_pengajuan_id_kategori_fkey FOREIGN KEY (id_kategori) REFERENCES siplah_kategori (id),
    CONSTRAINT siplah_pengajuan_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id),
    CONSTRAINT siplah_pengajuan_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users (id),
    CONSTRAINT siplah_pengajuan_status_check CHECK (status IN ('ANTRE', 'MENGIRIM', 'TERKIRIM', 'GAGAL')),
    CONSTRAINT siplah_pengajuan_ketersediaan_check CHECK (ketersediaan IN ('ready stock', 'preorder')),
    CONSTRAINT siplah_pengajuan_id_pajak_check CHECK (id_pajak BETWEEN 0 AND 26 AND id_pajak <> 24),
    CONSTRAINT siplah_pengajuan_deskripsi_check CHECK (btrim(deskripsi) <> ''),
    CONSTRAINT siplah_pengajuan_angka_check CHECK (
        qty_tersedia >= 0 AND min_pesan >= 1 AND berat_gram >= 0
        AND panjang_cm >= 0 AND lebar_cm >= 0 AND tinggi_cm >= 0
    )
);

CREATE INDEX siplah_pengajuan_antre_idx ON siplah_pengajuan (created_at, id_product) WHERE status = 'ANTRE';

CREATE TRIGGER siplah_pengajuan_set_updated_at
    BEFORE UPDATE ON siplah_pengajuan
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
