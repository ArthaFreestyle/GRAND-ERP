-- Penghubung product dengan listing SIPLah (siplah_product).
--
-- Primary key-nya id_siplah saja: satu listing menunjuk tepat satu produk, sedangkan
-- satu produk boleh punya beberapa listing, karena di SIPLah barang yang sama memang
-- dipajang berkali-kali. Itu sebabnya ini bukan kolom id_siplah di product.
--
-- id_siplah sengaja tanpa foreign key ke siplah_product. Tabel itu salinan yang diisi
-- worker, jadi masih kosong saat seeder jalan, dan listing yang baru dibuat dari sini
-- harus bisa dicatat sebelum sinkronisasi berikutnya sempat menyalinnya. Di tabel ini,
-- bukan di siplah_product, supaya upsert sinkronisasi tidak mungkin menimpanya.
CREATE TABLE product_siplah (
    id_siplah  BIGINT      NOT NULL,
    id_product BIGINT      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT product_siplah_pkey PRIMARY KEY (id_siplah),
    CONSTRAINT product_siplah_id_product_fkey FOREIGN KEY (id_product) REFERENCES product (id)
);

-- Arah sebaliknya: "produk ini sudah ada di SIPLah atau belum".
CREATE INDEX product_siplah_id_product_idx ON product_siplah (id_product);
