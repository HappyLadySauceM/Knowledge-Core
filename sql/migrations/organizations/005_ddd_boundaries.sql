-- Validate the existing ownership invariant before converting persisted roles.
-- 转换持久化角色前，先校验已有所有权不变量。
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM organizations o
        LEFT JOIN memberships m ON m.id=o.owner_membership_id AND m.organization_id=o.id
        WHERE m.id IS NULL OR m.role<>'owner' OR m.status<>'active'
    ) OR EXISTS (
        SELECT 1 FROM memberships m JOIN organizations o ON o.id=m.organization_id
        WHERE m.role='owner' AND m.id<>o.owner_membership_id
    ) THEN
        RAISE EXCEPTION 'invalid organization ownership state';
    END IF;
END $$;

-- An account must retain a usable credential after the aggregate boundary changes.
-- 调整聚合边界后，账号必须仍保留可用凭据。
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM users u
        WHERE NOT EXISTS (SELECT 1 FROM password_credentials p WHERE p.user_id=u.id AND p.password_hash<>'')
          AND NOT EXISTS (SELECT 1 FROM external_identities e WHERE e.user_id=u.id AND e.provider='github' AND e.subject<>'')
    ) THEN
        RAISE EXCEPTION 'account without authentication credential';
    END IF;
END $$;

-- Reject legacy cycles and assignments lacking exactly one primary department.
-- 拒绝存量环路，以及未恰好指定一个主部门的部门分配。
DO $$
BEGIN
    IF EXISTS (
        WITH RECURSIVE ancestors AS (
            SELECT id, parent_id, ARRAY[id] AS path, false AS cyclic FROM departments
            UNION ALL
            SELECT d.id, d.parent_id, a.path || d.id, d.id=ANY(a.path)
            FROM ancestors a JOIN departments d ON d.id=a.parent_id WHERE NOT a.cyclic
        ) SELECT 1 FROM ancestors WHERE cyclic
    ) OR EXISTS (
        SELECT 1 FROM membership_departments GROUP BY organization_id,membership_id
        HAVING count(*) FILTER (WHERE is_primary)<>1
    ) THEN
        RAISE EXCEPTION 'invalid department hierarchy or primary assignment';
    END IF;
END $$;

DROP INDEX memberships_one_owner_per_organization_idx;
ALTER TABLE memberships DROP CONSTRAINT memberships_role_check;
UPDATE memberships SET role='admin' WHERE role='owner';
ALTER TABLE memberships ADD CONSTRAINT memberships_role_check CHECK (role IN ('admin','member'));
ALTER TABLE organizations ALTER COLUMN owner_membership_id SET NOT NULL;

ALTER TABLE organizations ADD COLUMN version bigint NOT NULL DEFAULT 1 CHECK (version>0);
ALTER TABLE memberships ADD COLUMN version bigint NOT NULL DEFAULT 1 CHECK (version>0);
ALTER TABLE departments ADD COLUMN version bigint NOT NULL DEFAULT 1 CHECK (version>0);
ALTER TABLE organization_invitations ADD COLUMN version bigint NOT NULL DEFAULT 1 CHECK (version>0);
ALTER TABLE organization_invitations ADD CONSTRAINT organization_invitations_single_outcome CHECK (accepted_at IS NULL OR revoked_at IS NULL);
ALTER TABLE departments ADD CONSTRAINT departments_no_self_parent CHECK (parent_id IS NULL OR parent_id<>id);
ALTER TABLE action_tokens ADD CONSTRAINT action_tokens_reset_subject CHECK (purpose<>'password-reset' OR user_id IS NOT NULL);
ALTER TABLE sessions ADD CONSTRAINT sessions_positive_security_version CHECK (security_version>0);
ALTER TABLE sessions ADD CONSTRAINT sessions_valid_times CHECK (auth_time<=last_seen_at AND expires_at>auth_time);
ALTER TABLE email_outbox ADD CONSTRAINT email_outbox_attempt_limit CHECK (attempts<=6);
ALTER TABLE email_outbox ADD CONSTRAINT email_outbox_sending_lease CHECK (state<>'sending' OR (locked_until IS NOT NULL AND attempts>0));

CREATE TABLE organization_topologies (
    organization_id uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE
);
INSERT INTO organization_topologies(organization_id) SELECT id FROM organizations;

-- Contexts reference identity through contracts, not cross-context foreign keys.
-- 上下文通过契约引用身份，不使用跨上下文外键。
ALTER TABLE memberships DROP CONSTRAINT memberships_user_id_fkey;
ALTER TABLE audit_events DROP CONSTRAINT audit_events_actor_user_id_fkey;
ALTER TABLE audit_events DROP CONSTRAINT audit_events_organization_id_fkey;
