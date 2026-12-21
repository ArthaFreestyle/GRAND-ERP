-- Merek barang, fakta tentang barangnya sendiri seperti berat dan dimensi, jadi sama di
-- kanal penjualan mana pun. Boleh kosong: NULL berarti belum diisi, dan barang tanpa
-- merek memang ada.
ALTER TABLE product
    ADD COLUMN merek TEXT,
    ADD CONSTRAINT product_merek_check CHECK (btrim(merek) <> '');
