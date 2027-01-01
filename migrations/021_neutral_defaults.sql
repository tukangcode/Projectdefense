-- Only refresh the legacy default CMS text, never operator edits.
UPDATE site_pages
SET body_html='<p>Pantau laporan kejadian, fasilitas publik, dan kontak darurat di wilayah Anda.</p>'
WHERE slug='about' AND updated_by IS NULL
  AND body_html GLOB '<p>Platform pemantauan kondisi darurat untuk Kabupaten *.</p>';

-- Use the service location on legacy directory entries.
UPDATE emergency_contacts SET name='Damkarmatan Tenggarong'
WHERE name GLOB 'Damkarmatan ?????' AND phone='0541-661009'
  AND category='Pemadam Kebakaran' AND region='Semua Wilayah'
  AND notes IS NULL AND pic_name IS NULL AND address IS NULL;

UPDATE emergency_contacts SET name='BPBD Daerah'
WHERE name GLOB 'BPBD ????? ???????????' AND phone='0541-661115' AND category='BPBD'
  AND region='Semua Wilayah' AND is_active=0
  AND notes IS NULL AND pic_name IS NULL AND address IS NULL;
