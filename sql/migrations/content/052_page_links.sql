WITH lists(kind, links) AS (
 SELECT 'navigation', coalesce(nullif(navigation,'null'),
   '[{"label":"首页","url":"/"},{"label":"分类","url":"/categories"},{"label":"标签","url":"/tags"},{"label":"归档","url":"/archives"},{"label":"关于","url":"/about"}]')
 FROM content_site
 UNION ALL SELECT 'footer',footer_links FROM content_site
 UNION ALL SELECT 'bottom',coalesce(nullif(bottom_links,'null'),'[{"label":"关于","url":"/about"}]') FROM content_site
), target AS (
 SELECT id FROM content_pages WHERE id=(SELECT about_page_id FROM content_site)
), updated AS (
 SELECT kind,jsonb_agg(CASE WHEN item->>'url'='/about'
   THEN (item-'url') || jsonb_build_object('page_id',target.id)
   ELSE item END ORDER BY pos)::text AS links
 FROM lists CROSS JOIN LATERAL jsonb_array_elements(links::jsonb) WITH ORDINALITY AS e(item,pos)
 LEFT JOIN target ON true
 WHERE item->>'url' IS DISTINCT FROM '/about' OR target.id IS NOT NULL
 GROUP BY kind
)
UPDATE content_site SET
 navigation=coalesce((SELECT links FROM updated WHERE kind='navigation'),'[]'),
 footer_links=coalesce((SELECT links FROM updated WHERE kind='footer'),'[]'),
 bottom_links=coalesce((SELECT links FROM updated WHERE kind='bottom'),'[]'),
 version=version+1;

ALTER TABLE content_site DROP COLUMN about_page_id;
ALTER TABLE content_site DROP COLUMN about_title;
ALTER TABLE content_site DROP COLUMN about_body;
