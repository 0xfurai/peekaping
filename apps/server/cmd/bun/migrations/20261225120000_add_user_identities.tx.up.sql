-- SSO sign-in (PP-38). The same file runs on SQLite and PostgreSQL.
--
-- user_identities links an account to its user at an OpenID Connect provider: the provider's issuer
-- and the user's subject there, which never changes, where an email address may. An account has at
-- most one identity per provider. A user's identities go with the user.
CREATE TABLE IF NOT EXISTS user_identities (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    issuer VARCHAR(512) NOT NULL,
    subject VARCHAR(255) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    UNIQUE (issuer, subject),
    UNIQUE (user_id, issuer)
);
