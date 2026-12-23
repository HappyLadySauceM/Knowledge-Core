UPDATE content_site SET footer_links=(
 WITH existing AS (
   SELECT key AS idx,value AS item,coalesce(json_extract(value,'$.group'),'') AS grp FROM json_each(footer_links)
 ), ordered AS (
   SELECT item,idx,dense_rank() OVER(ORDER BY first_idx)-1 AS pos FROM (
     SELECT *,min(idx) OVER(PARTITION BY grp) AS first_idx FROM existing
   )
 )
 SELECT json_group_array(json(item)) FROM (
   SELECT item,pos,idx FROM ordered
   UNION ALL SELECT json_object('label',coalesce(nullif(trim(json_extract(friend_section,'$.title')),''),'友链'),'url','/links','group','','preview',json('true')),coalesce(json_extract(friend_section,'$.position'),40),-1
   ORDER BY pos,idx
 )
),version=version+1 WHERE json_extract(friend_section,'$.hidden')=0;
ALTER TABLE content_site DROP COLUMN friend_section;
ALTER TABLE content_site ADD COLUMN bottom_links text;
