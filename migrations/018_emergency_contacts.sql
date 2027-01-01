-- Restrict corrections to the original seed tuples. Keep custom contacts and activation flags.
UPDATE emergency_contacts SET name='Polri 110', phone='110'
WHERE name GLOB 'Polres ????? ???????????' AND phone='0541-661110'
  AND category='Polisi' AND region='Semua Wilayah'
  AND notes IS NULL AND pic_name IS NULL AND address IS NULL;

UPDATE emergency_contacts SET name='Damkarmatan Tenggarong', phone='0541-661009', region='Semua Wilayah'
WHERE name='Damkar Tenggarong' AND phone='0541-661113'
  AND category='Pemadam Kebakaran' AND region='Tenggarong';

UPDATE emergency_contacts SET name='RSUD Aji Muhammad Parikesit (telepon umum)',
    phone='0541-661015', region='Tenggarong Seberang'
WHERE name='RSUD Aji Muhammad Parikesit' AND phone='0541-661234'
  AND category='Rumah Sakit' AND region='Tenggarong';

-- Preserve the old entries for staff review. They must be checked before reactivation.
UPDATE emergency_contacts SET is_active=0
WHERE (name GLOB 'BPBD ????? ???????????' AND phone='0541-661115' AND category='BPBD' AND region='Semua Wilayah'
  AND notes IS NULL AND pic_name IS NULL AND address IS NULL)
   OR (name='PDAM Tenggarong' AND phone='0541-661118' AND category='Air' AND region='Tenggarong');
