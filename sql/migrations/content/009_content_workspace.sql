-- Historical signatures remain unknown; new immutable revisions record their actual editor.
-- 历史署名保持未知；新的不可变版本记录实际编辑者。
ALTER TABLE content_articles ADD COLUMN editor_id text NOT NULL DEFAULT '';
ALTER TABLE content_revisions ADD COLUMN editor_id text NOT NULL DEFAULT '';
-- NULL preserves legacy proposals that did not change metadata; an empty value explicitly clears it.
-- NULL 保持旧提案不改变元数据的语义；空值表示明确清空。
ALTER TABLE content_proposals ADD COLUMN category text;
ALTER TABLE content_proposals ADD COLUMN tags text;
