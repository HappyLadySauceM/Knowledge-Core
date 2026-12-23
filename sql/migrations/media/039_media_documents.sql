UPDATE media_assets SET kind = 'document'
WHERE (kind = 'other' AND (
    lower(name) LIKE '%.doc' OR lower(name) LIKE '%.xls' OR lower(name) LIKE '%.ppt'
    OR lower(name) LIKE '%.wps' OR lower(name) LIKE '%.et' OR lower(name) LIKE '%.dps'
    OR lower(name) LIKE '%.rtf'
    OR (mime LIKE 'text/plain%' AND (lower(name) LIKE '%.csv' OR lower(name) LIKE '%.tsv'))
)) OR (kind = 'archive' AND mime = 'application/zip' AND (
    lower(name) LIKE '%.pptx' OR lower(name) LIKE '%.odt'
    OR lower(name) LIKE '%.ods' OR lower(name) LIKE '%.odp'
));
