-- Salinan daftar produk seller di SIPLah, diisi job sinkronisasi-siplah di worker.
--
-- Terpisah dari product dengan sengaja. Produk SIPLah tidak membawa kode_barang
-- maupun satuan, dan qty_tersedia adalah angka yang dipajang di etalase, bukan stok:
-- satu-satunya sumber stok tetap kartu_stok. Tabel ini tidak menunjuk dan tidak
-- ditunjuk tabel mana pun; pemetaannya ke product adalah tahap berikutnya.
CREATE TABLE siplah_product (
    -- Id milik SIPLah, bukan sequence kita. Itulah yang membuat upsert mungkin.
    id                  BIGINT         NOT NULL,
    nama                TEXT           NOT NULL,
    jenis               TEXT           NOT NULL,
    harga               NUMERIC(20, 2) NOT NULL,
    harga_zona_1        NUMERIC(20, 2),
    harga_zona_2        NUMERIC(20, 2),
    harga_zona_3        NUMERIC(20, 2),
    harga_zona_4        NUMERIC(20, 2),
    harga_zona_5a       NUMERIC(20, 2),
    harga_zona_5b       NUMERIC(20, 2),
    qty_tersedia        BIGINT         NOT NULL,
    -- Kosakata SIPLah apa adanya, tanpa CHECK: nilainya milik mereka, dan satu status
    -- baru di sana tidak boleh menggagalkan seluruh sinkronisasi.
    ketersediaan        TEXT           NOT NULL,
    status              TEXT           NOT NULL,
    kena_pajak          BOOLEAN        NOT NULL,
    id_katalog          TEXT,
    path_gambar         TEXT,
    catatan_admin       TEXT,
    -- Sama untuk semua baris dalam satu sinkronisasi. Baris yang nilainya tertinggal
    -- dari MAX(disinkronkan_at) tidak lagi muncul di SIPLah pada sapuan terakhir.
    disinkronkan_at     TIMESTAMPTZ    NOT NULL,
    created_at          TIMESTAMPTZ    NOT NULL DEFAULT now(),

    CONSTRAINT siplah_product_pkey PRIMARY KEY (id)
);
