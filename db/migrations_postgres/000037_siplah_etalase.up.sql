-- Etalase penjual di SIPLah Tokoladang (merchant_storage_id), disalin job
-- sinkronisasi-siplah dari GET /api/seller/merchant-storages. Seperti siplah_product,
-- tabel ini salinan, bukan master: id dan nama milik SIPLah, dan baris yang hilang dari
-- sana tidak dihapus — disinkronkan_at yang tertinggal dari MAX-nya menandainya.
CREATE TABLE siplah_etalase (
    id              BIGINT      NOT NULL,
    nama            TEXT        NOT NULL,
    disinkronkan_at TIMESTAMPTZ NOT NULL,

    CONSTRAINT siplah_etalase_pkey PRIMARY KEY (id)
);

-- Etalase tempat produk dipajang. Milik penawaran di kanal ini, bukan barangnya, jadi
-- tinggal di antrean. Boleh kosong: SIPLah menerima produk tanpa etalase.
ALTER TABLE siplah_pengajuan
    ADD COLUMN id_etalase BIGINT,
    ADD CONSTRAINT siplah_pengajuan_id_etalase_fkey
        FOREIGN KEY (id_etalase) REFERENCES siplah_etalase (id);
