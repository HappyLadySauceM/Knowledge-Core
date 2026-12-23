UPDATE media_assets SET kind = 'document'
WHERE (kind = 'other' AND (
    lower(name) LIKE '%.doc' OR lower(name) LIKE '%.dot' OR lower(name) LIKE '%.xls'
    OR lower(name) LIKE '%.xlt' OR lower(name) LIKE '%.ppt' OR lower(name) LIKE '%.pps'
    OR lower(name) LIKE '%.pot' OR lower(name) LIKE '%.wps' OR lower(name) LIKE '%.et'
    OR lower(name) LIKE '%.dps' OR lower(name) LIKE '%.rtf' OR lower(name) LIKE '%.pdf'
    OR lower(name) LIKE '%.txt' OR lower(name) LIKE '%.md' OR lower(name) LIKE '%.markdown'
    OR lower(name) LIKE '%.mdx' OR lower(name) LIKE '%.csv' OR lower(name) LIKE '%.tsv'
    OR lower(name) LIKE '%.tex' OR lower(name) LIKE '%.log' OR lower(name) LIKE '%.rst'
    OR lower(name) LIKE '%.org'
)) OR ((kind = 'other' OR (kind = 'archive' AND mime = 'application/zip')) AND (
    lower(name) LIKE '%.docx' OR lower(name) LIKE '%.docm' OR lower(name) LIKE '%.dotx'
    OR lower(name) LIKE '%.dotm' OR lower(name) LIKE '%.xlsx' OR lower(name) LIKE '%.xlsm'
    OR lower(name) LIKE '%.xlsb' OR lower(name) LIKE '%.xltx' OR lower(name) LIKE '%.xltm'
    OR lower(name) LIKE '%.pptx' OR lower(name) LIKE '%.pptm' OR lower(name) LIKE '%.ppsx'
    OR lower(name) LIKE '%.ppsm' OR lower(name) LIKE '%.potx' OR lower(name) LIKE '%.potm'
    OR lower(name) LIKE '%.odt' OR lower(name) LIKE '%.ods' OR lower(name) LIKE '%.odp'
    OR lower(name) LIKE '%.odg' OR lower(name) LIKE '%.ott' OR lower(name) LIKE '%.ots'
    OR lower(name) LIKE '%.otp' OR lower(name) LIKE '%.epub' OR lower(name) LIKE '%.pages'
    OR lower(name) LIKE '%.numbers' OR lower(name) LIKE '%.key'
));

UPDATE media_assets SET kind = 'archive'
WHERE kind = 'other' AND (
    lower(name) LIKE '%.zip' OR lower(name) LIKE '%.zipx' OR lower(name) LIKE '%.rar'
    OR lower(name) LIKE '%.7z' OR lower(name) LIKE '%.tar' OR lower(name) LIKE '%.gz'
    OR lower(name) LIKE '%.gzip' OR lower(name) LIKE '%.tgz' OR lower(name) LIKE '%.bz'
    OR lower(name) LIKE '%.bz2' OR lower(name) LIKE '%.tbz' OR lower(name) LIKE '%.tbz2'
    OR lower(name) LIKE '%.xz' OR lower(name) LIKE '%.txz' OR lower(name) LIKE '%.zst'
    OR lower(name) LIKE '%.tzst' OR lower(name) LIKE '%.lz' OR lower(name) LIKE '%.lzma'
    OR lower(name) LIKE '%.lz4' OR lower(name) LIKE '%.cab' OR lower(name) LIKE '%.arj'
    OR lower(name) LIKE '%.tarball'
);
