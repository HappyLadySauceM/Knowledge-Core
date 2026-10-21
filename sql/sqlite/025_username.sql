-- PostgreSQL and SQLite keep this migration byte-identical on purpose; boolean/text rely on
-- SQLite type affinity, and the full character-set contract is enforced by the identity domain
-- because SQL LIKE patterns cannot express it portably.
-- PostgreSQL 与 SQLite 刻意保持本迁移逐字相同；boolean/text 依赖 SQLite 类型亲和性，
-- 完整字符集契约由身份领域层强制，因为 SQL LIKE 模式无法以可移植方式表达。
ALTER TABLE users ADD COLUMN username text CHECK (
    length(username) BETWEEN 3 AND 64
    AND username = lower(username)
    AND username NOT LIKE '%@%'
    AND substr(username, 1, 1) NOT IN ('-', '.', '_')
    AND substr(username, -1) NOT IN ('-', '.', '_')
);
CREATE UNIQUE INDEX users_username_key ON users (username);
