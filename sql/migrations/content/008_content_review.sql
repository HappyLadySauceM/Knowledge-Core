-- Retain unknown reviewers for historical decisions; all new reviews record their actor and time.
-- 历史决定保留未知审核人；所有新审核记录执行人及时间。
ALTER TABLE content_proposals ADD COLUMN reviewed_by uuid;
ALTER TABLE content_proposals ADD COLUMN reviewed_at timestamptz;
ALTER TABLE content_proposals ADD COLUMN rejection_reason text NOT NULL DEFAULT '';
