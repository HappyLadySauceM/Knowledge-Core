CREATE TABLE collaboration_group_references (
 organization_id TEXT NOT NULL,group_id TEXT NOT NULL,kind TEXT NOT NULL CHECK(kind IN ('document','file')),
 resource_id TEXT NOT NULL,revision BIGINT NOT NULL,
 PRIMARY KEY(organization_id,group_id,kind,resource_id),
 CHECK((kind='document' AND revision>0) OR (kind='file' AND revision=0)),
 FOREIGN KEY(organization_id,group_id) REFERENCES collaboration_groups(organization_id,id) ON DELETE RESTRICT
);
