-- SQLite rowid tables allow NULL in non-integer primary keys; reject existing invalid rows before adding guards.
-- SQLite rowid 表允许非整数主键为 NULL；添加保护前先拒绝已有非法数据。
CREATE TEMP TABLE primary_identity_guard (invalid_count integer NOT NULL CHECK(invalid_count=0));
INSERT INTO primary_identity_guard SELECT
 (SELECT count(*) FROM users WHERE id IS NULL) +
 (SELECT count(*) FROM password_credentials WHERE user_id IS NULL) +
 (SELECT count(*) FROM external_identities WHERE id IS NULL) +
 (SELECT count(*) FROM action_tokens WHERE id IS NULL) +
 (SELECT count(*) FROM sessions WHERE id IS NULL) +
 (SELECT count(*) FROM organizations WHERE id IS NULL) +
 (SELECT count(*) FROM memberships WHERE id IS NULL) +
 (SELECT count(*) FROM departments WHERE id IS NULL) +
 (SELECT count(*) FROM organization_invitations WHERE id IS NULL) +
 (SELECT count(*) FROM audit_events WHERE id IS NULL) +
 (SELECT count(*) FROM organization_topologies WHERE organization_id IS NULL) +
 (SELECT count(*) FROM email_outbox WHERE id IS NULL) +
 (SELECT count(*) FROM content_articles WHERE id IS NULL) +
 (SELECT count(*) FROM content_proposals WHERE id IS NULL);
DROP TABLE primary_identity_guard;

-- Triggers preserve applied schemas and enforce PostgreSQL-equivalent primary identity non-nullability.
-- 触发器保留已应用表结构，并强制执行与 PostgreSQL 等价的主键非空约束。
CREATE TRIGGER users_identity_insert BEFORE INSERT ON users
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER users_identity_update BEFORE UPDATE ON users
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER password_credentials_identity_insert BEFORE INSERT ON password_credentials
WHEN NEW.user_id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER password_credentials_identity_update BEFORE UPDATE ON password_credentials
WHEN NEW.user_id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER external_identities_identity_insert BEFORE INSERT ON external_identities
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER external_identities_identity_update BEFORE UPDATE ON external_identities
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER action_tokens_identity_insert BEFORE INSERT ON action_tokens
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER action_tokens_identity_update BEFORE UPDATE ON action_tokens
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER sessions_identity_insert BEFORE INSERT ON sessions
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER sessions_identity_update BEFORE UPDATE ON sessions
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER organizations_identity_insert BEFORE INSERT ON organizations
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER organizations_identity_update BEFORE UPDATE ON organizations
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER memberships_identity_insert BEFORE INSERT ON memberships
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER memberships_identity_update BEFORE UPDATE ON memberships
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER departments_identity_insert BEFORE INSERT ON departments
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER departments_identity_update BEFORE UPDATE ON departments
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER organization_invitations_identity_insert BEFORE INSERT ON organization_invitations
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER organization_invitations_identity_update BEFORE UPDATE ON organization_invitations
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER audit_events_identity_insert BEFORE INSERT ON audit_events
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER audit_events_identity_update BEFORE UPDATE ON audit_events
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER organization_topologies_identity_insert BEFORE INSERT ON organization_topologies
WHEN NEW.organization_id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER organization_topologies_identity_update BEFORE UPDATE ON organization_topologies
WHEN NEW.organization_id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER email_outbox_identity_insert BEFORE INSERT ON email_outbox
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER email_outbox_identity_update BEFORE UPDATE ON email_outbox
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER content_articles_identity_insert BEFORE INSERT ON content_articles
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER content_articles_identity_update BEFORE UPDATE ON content_articles
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER content_proposals_identity_insert BEFORE INSERT ON content_proposals
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
CREATE TRIGGER content_proposals_identity_update BEFORE UPDATE ON content_proposals
WHEN NEW.id IS NULL BEGIN SELECT RAISE(ABORT,'primary identity must not be null'); END;
