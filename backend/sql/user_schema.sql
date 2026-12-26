-- novel_agent database, schema user_svc (source of truth; models are generated from these tables)
-- Apply: psql -h 127.0.0.1 -U postgres -d novel_agent -f sql/user_schema.sql
CREATE SCHEMA IF NOT EXISTS user_svc;
SET search_path TO user_svc;

CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL    PRIMARY KEY,
    email         VARCHAR(255) NOT NULL,
    username      VARCHAR(64)  NOT NULL DEFAULT '',
    password_hash VARCHAR(100) NOT NULL,
    status        SMALLINT     NOT NULL DEFAULT 1,  -- 账号状态：1=正常，0=永久封禁
    locked_until  TIMESTAMPTZ,                      -- 账号被封禁截止时间（1天后 / 7天后 / 永久封禁为100年后；为空表示未封禁）
    last_login_ip VARCHAR(45)  NOT NULL DEFAULT '', -- 最后一次安全登录成功的客户端 IP（兼容 IPv4/IPv6）
    last_login_at TIMESTAMPTZ,                      -- 最后一次安全登录成功的时间
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_users_email ON users (email);

COMMENT ON TABLE  users               IS '用户基础与安全状态表';
COMMENT ON COLUMN users.id            IS '用户主键 ID';
COMMENT ON COLUMN users.email         IS '登录邮箱（全站唯一，小写存储）';
COMMENT ON COLUMN users.username      IS '用户昵称';
COMMENT ON COLUMN users.password_hash IS '密码 bcrypt 哈希值';
COMMENT ON COLUMN users.status        IS '账号状态：1=正常，0=永久封禁';
COMMENT ON COLUMN users.locked_until  IS '账号被封禁截止时间（1天后 / 7天后 / 永久封禁为100年后；为空表示未封禁）';
COMMENT ON COLUMN users.last_login_ip IS '最后一次安全登录成功的客户端 IP（兼容 IPv4/IPv6）';
COMMENT ON COLUMN users.last_login_at IS '最后一次安全登录成功的时间';
COMMENT ON COLUMN users.created_at    IS '账号创建时间';
COMMENT ON COLUMN users.updated_at    IS '记录最近更新时间';
