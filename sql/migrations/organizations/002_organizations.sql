CREATE TABLE organizations (
    id uuid PRIMARY KEY,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
    owner_membership_id uuid,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE memberships (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    role text NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
    status text NOT NULL CHECK (status IN ('active', 'suspended', 'removed')),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (organization_id, user_id),
    UNIQUE (id, organization_id)
);
ALTER TABLE organizations ADD CONSTRAINT organizations_owner_membership_fk
    FOREIGN KEY (owner_membership_id, id) REFERENCES memberships(id, organization_id) DEFERRABLE INITIALLY DEFERRED;
CREATE UNIQUE INDEX memberships_one_owner_per_organization_idx
    ON memberships (organization_id) WHERE role = 'owner';

CREATE TABLE departments (
    id uuid PRIMARY KEY,
    organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    parent_id uuid,
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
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
    expires_at timestamptz NOT NULL,
    accepted_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL,
    FOREIGN KEY (invited_by, organization_id) REFERENCES memberships(id, organization_id) ON DELETE RESTRICT
);
CREATE INDEX organization_invitations_pending_idx
    ON organization_invitations (organization_id, created_at DESC)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE TABLE audit_events (
    id uuid PRIMARY KEY,
    organization_id uuid REFERENCES organizations(id) ON DELETE SET NULL,
    actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    action text NOT NULL,
    target_id text NOT NULL DEFAULT '',
    result text NOT NULL CHECK (result IN ('success', 'denied', 'failure')),
    request_id text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL
);
CREATE INDEX audit_events_org_created_idx ON audit_events (organization_id, created_at DESC);
