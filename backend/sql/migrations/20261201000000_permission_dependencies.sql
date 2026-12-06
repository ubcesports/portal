-- +goose Up
-- +goose StatementBegin
-- View membership tiers is folded into View memberships: roles that had it get
-- View memberships instead.
INSERT INTO role_permissions (role_id, permission)
SELECT role_id, 'memberships.view'
FROM role_permissions
WHERE permission = 'membership_tiers.view'
ON CONFLICT DO NOTHING;

DELETE FROM role_permissions WHERE permission = 'membership_tiers.view';
DELETE FROM permissions WHERE permission = 'membership_tiers.view';

-- Give existing roles the permissions their permissions depend on. New saves
-- add them in code; this is auth.PermissionDependencies with indirect
-- dependencies spelled out (e.g. memberships.create -> users.view).
INSERT INTO role_permissions (role_id, permission)
SELECT rp.role_id, dependency.requires
FROM role_permissions rp
JOIN (
    VALUES
        ('users.update', 'users.view'),
        ('users.export', 'users.view'),
        ('memberships.view', 'users.view'),
        ('memberships.create', 'memberships.view'),
        ('memberships.create', 'users.view'),
        ('memberships.delete', 'memberships.view'),
        ('memberships.delete', 'users.view'),
        ('membership_invitations.create', 'membership_invitations.view'),
        ('membership_invitations.delete', 'membership_invitations.view'),
        ('exec_profiles.update', 'users.view'),
        ('audit_logs.export', 'audit_logs.view'),
        ('analytics.export', 'analytics.view')
) AS dependency (permission, requires) ON dependency.permission = rp.permission
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Added dependencies are kept: they cannot be told apart from ones an admin chose.
INSERT INTO permissions (permission) VALUES ('membership_tiers.view') ON CONFLICT DO NOTHING;
-- +goose StatementEnd
