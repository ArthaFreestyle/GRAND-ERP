DROP TABLE siplah_pengajuan;
DROP TABLE siplah_kategori;

-- Bentuk lama hanya mengenal SIPLah Tokoladang; pasangan kanal lain tidak punya tempat.
DELETE FROM product_kanal WHERE kanal <> 'SIPLAH_TOKOLADANG';
DROP INDEX product_kanal_id_product_idx;
ALTER TABLE product_kanal DROP CONSTRAINT product_kanal_pkey;
ALTER TABLE product_kanal DROP COLUMN kanal;
ALTER TABLE product_kanal ALTER COLUMN id_listing TYPE BIGINT USING id_listing::BIGINT;
ALTER TABLE product_kanal RENAME COLUMN id_listing TO id_siplah;
ALTER TABLE product_kanal RENAME CONSTRAINT product_kanal_id_product_fkey TO product_siplah_id_product_fkey;
ALTER TABLE product_kanal RENAME TO product_siplah;
ALTER TABLE product_siplah ADD CONSTRAINT product_siplah_pkey PRIMARY KEY (id_siplah);
CREATE INDEX product_siplah_id_product_idx ON product_siplah (id_product);
