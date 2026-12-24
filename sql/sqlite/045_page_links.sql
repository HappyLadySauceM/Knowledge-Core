WITH lists(kind, links) AS (
 SELECT 'navigation', coalesce(nullif(navigation,'null'),
   '[{"label":"首页","url":"/"},{"label":"分类","url":"/categories"},{"label":"标签","url":"/tags"},{"label":"归档","url":"/archives"},{"label":"关于","url":"/about"}]')
 FROM content_site
 UNION ALL SELECT 'footer',footer_links FROM content_site
 UNION ALL SELECT 'bottom',coalesce(nullif(bottom_links,'null'),'[{"label":"关于","url":"/about"}]') FROM content_site
), target AS (
 SELECT id FROM content_pages WHERE id=(SELECT about_page_id FROM content_site)
), updated AS (
 SELECT kind,json_group_array(json(item)) AS links FROM (
   SELECT kind,CASE WHEN json_extract(e.value,'$.url')='/about'
     THEN json_set(json_remove(e.value,'$.url'),'$.page_id',target.id)
     ELSE e.value END AS item
   FROM lists JOIN json_each(lists.links) AS e LEFT JOIN target ON true
   WHERE json_extract(e.value,'$.url') IS NOT '/about' OR target.id IS NOT NULL
   ORDER BY kind,e.key
 ) GROUP BY kind
)
UPDATE content_site SET
 navigation=coalesce((SELECT links FROM updated WHERE kind='navigation'),'[]'),
 footer_links=coalesce((SELECT links FROM updated WHERE kind='footer'),'[]'),
 bottom_links=coalesce((SELECT links FROM updated WHERE kind='bottom'),'[]'),
 version=version+1;

ALTER TABLE content_site DROP COLUMN about_page_id;
ALTER TABLE content_site DROP COLUMN about_title;
ALTER TABLE content_site DROP COLUMN about_body;
