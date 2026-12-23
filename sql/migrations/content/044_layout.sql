UPDATE content_site SET footer_links=(
 WITH existing AS (
   SELECT ordinality AS idx,value AS item,coalesce(value->>'group','') AS grp FROM jsonb_array_elements(footer_links::jsonb) WITH ORDINALITY
 ), ordered AS (
   SELECT item,idx,dense_rank() OVER(ORDER BY first_idx)-1 AS pos FROM (
     SELECT *,min(idx) OVER(PARTITION BY grp) AS first_idx FROM existing
   ) ranked
 )
 SELECT jsonb_agg(item ORDER BY pos,idx)::text FROM (
   SELECT item,pos,idx FROM ordered
   UNION ALL SELECT jsonb_build_object('label',coalesce(nullif(trim(friend_section::jsonb->>'title'),''),'友链'),'url','/links','group','','preview',true),coalesce((friend_section::jsonb->>'position')::int,40),-1
 ) merged
),version=version+1 WHERE (friend_section::jsonb->>'hidden')::boolean=false;
ALTER TABLE content_site DROP COLUMN friend_section;
ALTER TABLE content_site ADD COLUMN bottom_links text;
