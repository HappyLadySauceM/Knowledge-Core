CREATE TABLE users (
    id uuid PRIMARY KEY,
    email text NOT NULL,
    normalized_email text NOT NULL UNIQUE CHECK (length(normalized_email) BETWEEN 3 AND 254),
    display_name text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 160),
    status text NOT NULL CHECK (status IN ('active', 'disabled')),
    email_verified_at datetime,
    security_version bigint NOT NULL DEFAULT 1 CHECK (security_version > 0),
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL
);

CREATE TABLE password_credentials (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    password_hash text NOT NULL,
    changed_at datetime NOT NULL
);

CREATE TABLE external_identities (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL CHECK (provider = 'github'),
    subject text NOT NULL,
    email text NOT NULL,
    created_at datetime NOT NULL,
    UNIQUE (provider, subject),
    UNIQUE (user_id, provider)
);

CREATE TABLE action_tokens (
    id uuid PRIMARY KEY,
    user_id uuid REFERENCES users(id) ON DELETE CASCADE,
    email text NOT NULL,
    purpose text NOT NULL CHECK (purpose IN ('email-verification', 'password-reset')),
    token_hash char(64) NOT NULL UNIQUE,
    expires_at datetime NOT NULL,
    consumed_at datetime,
    created_at datetime NOT NULL,
    CHECK(purpose<>'password-reset' OR user_id IS NOT NULL)
);
CREATE INDEX action_tokens_pending_email_idx ON action_tokens (email, purpose, expires_at) WHERE consumed_at IS NULL;
CREATE INDEX action_tokens_pending_user_idx ON action_tokens (user_id, purpose, expires_at) WHERE consumed_at IS NULL;

CREATE TABLE sessions (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash char(64) NOT NULL UNIQUE,
    security_version bigint NOT NULL CHECK(security_version>0),
    auth_time datetime NOT NULL,
    last_seen_at datetime NOT NULL,
    expires_at datetime NOT NULL,
    revoked_at datetime,
    csrf_hash char(64) NOT NULL,
    created_at datetime NOT NULL,
    CHECK(auth_time<=last_seen_at AND expires_at>auth_time)
);
CREATE INDEX sessions_active_user_idx ON sessions (user_id, created_at) WHERE revoked_at IS NULL;
CREATE TABLE organizations (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
    owner_membership_id uuid NOT NULL,
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK(version>0),
    FOREIGN KEY (owner_membership_id,id) REFERENCES memberships(id,organization_id) DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE memberships (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id uuid NOT NULL,
    role text NOT NULL CHECK (role IN ('admin', 'member')),
    status text NOT NULL CHECK (status IN ('active', 'suspended', 'removed')),
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK(version>0),
    UNIQUE (organization_id, user_id),
    UNIQUE (id, organization_id)
);
CREATE TABLE departments (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    parent_id uuid CHECK(parent_id IS NULL OR parent_id<>id),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
    sort_order integer NOT NULL DEFAULT 0,
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK(version>0),
    UNIQUE (id, organization_id),
    FOREIGN KEY (parent_id, organization_id) REFERENCES departments(id, organization_id) ON DELETE RESTRICT
);
CREATE INDEX departments_org_parent_idx ON departments (organization_id, parent_id, sort_order);

CREATE TABLE membership_departments (
    organization_id uuid NOT NULL,
    membership_id uuid NOT NULL,
    department_id uuid NOT NULL,
    is_primary boolean NOT NULL DEFAULT false,
    PRIMARY KEY (organization_id, membership_id, department_id),
    FOREIGN KEY (membership_id, organization_id) REFERENCES memberships(id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (department_id, organization_id) REFERENCES departments(id, organization_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX membership_departments_one_primary_idx
    ON membership_departments (organization_id, membership_id) WHERE is_primary;

CREATE TABLE organization_invitations (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    email text NOT NULL,
    role text NOT NULL CHECK (role IN ('admin', 'member')),
    invited_by uuid NOT NULL,
    token_hash char(64) NOT NULL UNIQUE,
    expires_at datetime NOT NULL,
    accepted_at datetime,
    revoked_at datetime,
    created_at datetime NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK(version>0),
    CHECK(accepted_at IS NULL OR revoked_at IS NULL),
    FOREIGN KEY (invited_by, organization_id) REFERENCES memberships(id, organization_id) ON DELETE RESTRICT
);
CREATE INDEX organization_invitations_pending_idx
    ON organization_invitations (organization_id, created_at DESC)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE TABLE audit_events (
    id uuid PRIMARY KEY,
    organization_id uuid,
    actor_user_id uuid,
    action text NOT NULL,
    target_id text NOT NULL DEFAULT '',
    result text NOT NULL CHECK (result IN ('success', 'denied', 'failure')),
    request_id text NOT NULL DEFAULT '',
    created_at datetime NOT NULL
);
CREATE INDEX audit_events_org_created_idx ON audit_events (organization_id, created_at DESC);

CREATE TABLE organization_topologies (organization_id uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE);
CREATE TABLE email_outbox (
    id uuid PRIMARY KEY,
    recipient text NOT NULL,
    subject text NOT NULL,
    ciphertext text NOT NULL,
    state text NOT NULL CHECK (state IN ('pending', 'sending', 'sent', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 6),
    available_at datetime NOT NULL,
    locked_until datetime,
    expires_at datetime NOT NULL,
    created_at datetime NOT NULL,
    CHECK(state<>'sending' OR (locked_until IS NOT NULL AND attempts>0))
);

CREATE INDEX email_outbox_ready_idx
    ON email_outbox (available_at, created_at)
    WHERE state IN ('pending', 'sending');

CREATE INDEX email_outbox_expiry_idx
    ON email_outbox (expires_at, created_at, id)
    WHERE state IN ('pending', 'sending');

CREATE INDEX email_outbox_failed_idx
    ON email_outbox (id)
    WHERE state = 'failed';

CREATE INDEX email_outbox_sending_lease_idx
    ON email_outbox (locked_until, expires_at, created_at, id)
    WHERE state = 'sending';



ALTER TABLE email_outbox ADD COLUMN traceparent text NOT NULL DEFAULT '';
ALTER TABLE email_outbox ADD COLUMN tracestate text NOT NULL DEFAULT '';
ALTER TABLE email_outbox ADD COLUMN request_id text NOT NULL DEFAULT '';
ALTER TABLE audit_events ADD COLUMN trace_id text NOT NULL DEFAULT '';
ALTER TABLE audit_events ADD COLUMN span_id text NOT NULL DEFAULT '';
