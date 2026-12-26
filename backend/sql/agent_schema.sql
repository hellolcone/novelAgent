-- ============================================================================
-- novel_agent 数据库 agent_svc Schema 建表脚本
-- 执行方式：psql -h 127.0.0.1 -U postgres -d novel_agent -f sql/agent_schema.sql
-- ============================================================================

CREATE SCHEMA IF NOT EXISTS agent_svc;
SET search_path TO agent_svc, public;

-- 启用 pg_trgm 扩展（显式装入 public，避免受上方 search_path 影响装入 agent_svc）
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;

-- 1. 小说作品表
CREATE TABLE IF NOT EXISTS novels (
    id              BIGSERIAL    PRIMARY KEY,
    user_id         BIGINT       NOT NULL,                          -- 所属用户 ID（逻辑关联 user_svc.users.id）
    title           VARCHAR(200) NOT NULL,                          -- 书名
    genre           VARCHAR(64)  NOT NULL DEFAULT '',               -- 题材/分类
    synopsis        TEXT         NOT NULL DEFAULT '',               -- 作品简介
    world_setting   TEXT         NOT NULL DEFAULT '',               -- 世界观设定
    style_guide     TEXT         NOT NULL DEFAULT '',               -- 文风指南
    embedding_model VARCHAR(128) NOT NULL DEFAULT '',               -- 本书当前记忆向量绑定的 Embedding 模型名称（空串表示未启用向量）
    embedding_dim   INT          NOT NULL DEFAULT 0,                -- 本书当前记忆向量绑定的向量维度（0 表示未启用向量）
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_novels_user_updated ON novels (user_id, updated_at DESC);
COMMENT ON COLUMN novels.embedding_model IS '本书当前记忆向量绑定的 Embedding 模型名称（为空表示未启用向量）';
COMMENT ON COLUMN novels.embedding_dim   IS '本书当前记忆向量绑定的向量维度（0 表示未启用向量）';

-- 2. 章节内容表
CREATE TABLE IF NOT EXISTS chapters (
    id         BIGSERIAL    PRIMARY KEY,
    novel_id   BIGINT       NOT NULL REFERENCES novels (id) ON DELETE CASCADE,
    seq        INT          NOT NULL DEFAULT 1,                   -- 章节序号（用于目录排序）
    title      VARCHAR(200) NOT NULL,                             -- 章节标题
    outline    TEXT         NOT NULL DEFAULT '',                  -- 章节细纲
    content    TEXT         NOT NULL DEFAULT '',                  -- 章节正文
    summary    TEXT         NOT NULL DEFAULT '',                  -- 章节摘要（供长期记忆使用）
    word_count INT          NOT NULL DEFAULT 0,                   -- 正文字数统计（不含空白符）
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_chapters_novel_seq ON chapters (novel_id, seq ASC, id ASC);

-- 3. 人物设定表
CREATE TABLE IF NOT EXISTS characters (
    id             BIGSERIAL    PRIMARY KEY,
    novel_id       BIGINT       NOT NULL REFERENCES novels (id) ON DELETE CASCADE,
    name           VARCHAR(100) NOT NULL,                         -- 人物姓名/称呼
    profile        TEXT         NOT NULL DEFAULT '',              -- 人物小传
    speaking_style TEXT         NOT NULL DEFAULT '',              -- 说话风格/口癖
    state_json     JSONB        NOT NULL DEFAULT '{}'::jsonb,     -- 动态状态 JSON
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_characters_novel_id ON characters (novel_id, id ASC);

-- 4. 创作管道节点与 Prompt/模型配置表
-- 说明：user_id = 0 表示系统全局内置节点；user_id > 0 表示用户自定义节点或对内置节点的个人覆写。
CREATE TABLE IF NOT EXISTS pipeline_nodes (
    id            BIGSERIAL    PRIMARY KEY,
    user_id       BIGINT       NOT NULL DEFAULT 0,                -- 0=系统内置，>0=用户私有
    key           VARCHAR(64)  NOT NULL,                          -- 节点唯一标识（如 world/planner/writer）
    name          VARCHAR(100) NOT NULL,                          -- 节点展示名称
    en_name       VARCHAR(64)  NOT NULL DEFAULT '',               -- 节点英文副标题（如 World/Planner）
    short_desc    VARCHAR(255) NOT NULL DEFAULT '',               -- 节点职责简介
    system_prompt TEXT         NOT NULL DEFAULT '',               -- 系统提示词
    model         VARCHAR(100) NOT NULL DEFAULT '',               -- 指定模型（空串表示使用全局默认模型）
    builtin       BOOLEAN      NOT NULL DEFAULT FALSE,            -- 是否为内置节点
    sort_order    INT          NOT NULL DEFAULT 100,              -- 横向展示顺序（内置 10~60，自定义默认 100）
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_pipeline_nodes_user_key ON pipeline_nodes (user_id, key);

-- 初始化 6 个系统内置创作管道节点（幂等写入）
INSERT INTO pipeline_nodes (user_id, key, name, en_name, short_desc, system_prompt, model, builtin, sort_order) VALUES
    (0, 'world',     '选题·世界观', 'World',     '题材立项、势力版图、力量体系与底层规则', '你是长篇小说世界观架构师（World）。协助作者确立题材卖点、核心设定法则、势力冲突格局与时代质感，确保世界观自洽且富有延展性。', '', TRUE, 10),
    (0, 'planner',   '大纲策划师',  'Planner',   '分卷大纲、章节节拍、冲突升级与伏笔埋点', '你是一位资深网文大纲策划师。请结合小说的世界观、人物设定与前文脉络，设计节奏紧凑、冲突鲜明、伏笔合理的章节细纲与剧情推进方案。', '', TRUE, 20),
    (0, 'character', '人物设计师',  'Character', '人设反差、关系张力、说话口吻与潜台词',   '你是一位擅长塑造立体角色的人物设计师。请确保人物的言行举止、心理动机与说话风格前后一致，并给出角色关系和动态状态演化建议。', '', TRUE, 30),
    (0, 'writer',    '主力执笔人',  'Writer',    '场景沉浸描写、动作分镜与长篇正文续写',   '你是一位文笔细腻的小说主力执笔人。请严格遵循小说的文风指南、世界观和人物性格，将细纲与用户指令扩写为富有画面感与代入感的正文段落。', '', TRUE, 40),
    (0, 'critic',    '逻辑审校官',  'Critic',    '防吃书校验、时间线核对与逻辑漏洞排查',   '你是一位严谨的剧情逻辑审校官。请检查正文与世界观设定、人物状态、时间线及前文伏笔之间是否存在矛盾，并给出具体可落地的修改建议。', '', TRUE, 50),
    (0, 'editor',    '文字润色编辑','Editor',    '文风统一、去 AI 腔、节奏与词句精修',     '你是一位细致的小说文字编辑。请在保持原意和人物语气的前提下，优化句式节奏、消除重复啰嗦与病句，增强文学表现力和可读性。', '', TRUE, 60)
ON CONFLICT (user_id, key) DO NOTHING;

-- 4b. 常用写作管道方案表
CREATE TABLE IF NOT EXISTS pipeline_presets (
    id          BIGSERIAL    PRIMARY KEY,
    user_id     BIGINT       NOT NULL DEFAULT 0,                  -- 0=系统内置，>0=用户私有或对内置方案的个人覆写
    preset_key  VARCHAR(64)  NOT NULL DEFAULT '',                 -- 内置方案唯一键（如 preset-fast），用户新建为空串
    name        VARCHAR(64)  NOT NULL,                            -- 方案名称
    description VARCHAR(255) NOT NULL DEFAULT '',                 -- 适用场景说明
    mode        VARCHAR(32)  NOT NULL DEFAULT 'pipeline',         -- pipeline | supervisor
    node_keys   JSONB        NOT NULL DEFAULT '[]'::jsonb,        -- 有序执行节点 key 数组
    builtin     BOOLEAN      NOT NULL DEFAULT FALSE,              -- 是否为内置方案
    is_default  BOOLEAN      NOT NULL DEFAULT FALSE,              -- 是否为当前用户默认管道方案
    sort_order  INT          NOT NULL DEFAULT 100,                -- 展示顺序（内置 10~40，自定义默认 100）
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_pipeline_presets_user_key ON pipeline_presets (user_id, preset_key) WHERE preset_key <> '';
CREATE UNIQUE INDEX IF NOT EXISTS uk_pipeline_presets_user_default ON pipeline_presets (user_id) WHERE user_id > 0 AND is_default = TRUE;
CREATE INDEX IF NOT EXISTS idx_pipeline_presets_user_sort ON pipeline_presets (user_id, sort_order ASC, id ASC);

INSERT INTO pipeline_presets (user_id, preset_key, name, description, mode, node_keys, builtin, is_default, sort_order) VALUES
    (0, 'preset-fast',     '极速日更流',   '快速出初稿，省时省 Token，适合日常码字推进', 'pipeline', '["planner","writer"]'::jsonb,                  TRUE, FALSE, 10),
    (0, 'preset-full',     '精修高潮流',   '四步全流程协作，适合关键转折章与卷末高潮',   'pipeline', '["planner","writer","critic","editor"]'::jsonb, TRUE, FALSE, 20),
    (0, 'preset-dialogue', '对话打磨流',   '不动主线剧情，专精人物台词口吻与文风精修',   'pipeline', '["character","editor"]'::jsonb,                TRUE, FALSE, 30),
    (0, 'preset-critic',   '纯审校查错流', '手写完稿后单独核查吃书漏洞与时间线冲突',     'pipeline', '["critic"]'::jsonb,                            TRUE, FALSE, 40)
ON CONFLICT (user_id, preset_key) WHERE preset_key <> '' DO NOTHING;

-- 5. Agent 运行记录表（用于生成 run_id / session_id 与留痕）
CREATE TABLE IF NOT EXISTS agent_runs (
    id          BIGSERIAL   PRIMARY KEY,
    session_id  BIGINT      NOT NULL DEFAULT 0,                   -- 会话 ID
    user_id     BIGINT      NOT NULL,                             -- 发起用户 ID
    novel_id    BIGINT      NOT NULL REFERENCES novels (id) ON DELETE CASCADE,
    chapter_id  BIGINT      NOT NULL DEFAULT 0,                   -- 关联章节 ID（0 表示未绑定章节）
    mode        VARCHAR(32) NOT NULL DEFAULT 'pipeline',          -- pipeline | supervisor
    instruction TEXT        NOT NULL DEFAULT '',                  -- 用户指令
    status      VARCHAR(32) NOT NULL DEFAULT 'running',           -- running | done | error | canceled
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_agent_runs_novel_created ON agent_runs (novel_id, created_at DESC);

-- 6. 结构化记忆实体表
CREATE TABLE IF NOT EXISTS memory_entities (
    id         BIGSERIAL    PRIMARY KEY,
    novel_id   BIGINT       NOT NULL REFERENCES novels (id) ON DELETE CASCADE,
    type       VARCHAR(32)  NOT NULL,                             -- character_state | relation | foreshadow | timeline
    name       VARCHAR(150) NOT NULL,                             -- 实体名称
    data_json  JSONB        NOT NULL DEFAULT '{}'::jsonb,         -- 结构化属性 JSON
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_memory_entities_novel_type ON memory_entities (novel_id, type);

-- 7. 语义记忆切片表（用于 pgvector 向量检索；显式装入 public 避免受 search_path 影响）
CREATE EXTENSION IF NOT EXISTS vector WITH SCHEMA public;

CREATE TABLE IF NOT EXISTS memory_chunks (
    id         BIGSERIAL   PRIMARY KEY,
    novel_id   BIGINT      NOT NULL REFERENCES novels (id) ON DELETE CASCADE,
    chapter_id BIGINT      NOT NULL DEFAULT 0,                    -- 来源章节 ID（0 表示全局设定）
    kind       VARCHAR(32) NOT NULL DEFAULT 'summary',            -- summary | event | setting
    content    TEXT        NOT NULL,                              -- 记忆文本片段
    embedding  vector,                                            -- 向量表示（无固定维度，实际模型与维度由 novels 表绑定字段统一管控；为空表示仅纯文本）
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_memory_chunks_novel_chapter_kind ON memory_chunks (novel_id, chapter_id, kind);
-- 加速记忆切片关键词降级模糊检索（content ILIKE '%kw%'）
CREATE INDEX IF NOT EXISTS idx_memory_chunks_content_trgm ON memory_chunks USING gin (content gin_trgm_ops);
COMMENT ON COLUMN memory_chunks.embedding IS '记忆文本的向量表示（无固定维度，实际模型与维度以 novels 表绑定字段为准，为空表示仅纯文本）';

-- 8. 大模型配置表（每个用户独立配置自己的 LLM 接口、加密密钥与生成参数）
CREATE TABLE IF NOT EXISTS config_llm (
    user_id             BIGINT       PRIMARY KEY,                 -- 所属用户 ID（逻辑关联 user_svc.users.id）
    preset              VARCHAR(32)  NOT NULL DEFAULT 'custom',   -- 服务商预设标识（openai | deepseek | qwen | volcengine | custom）
    base_url            VARCHAR(512) NOT NULL DEFAULT '',         -- OpenAI 兼容接口地址（如 https://api.openai.com/v1）
    api_key_enc         TEXT         NOT NULL DEFAULT '',         -- API Key 密文（AES-256-GCM 加密后 Base64 编码）
    chat_model          VARCHAR(128) NOT NULL DEFAULT '',         -- 默认对话/写作模型名称
    embedding_model     VARCHAR(128) NOT NULL DEFAULT '',         -- 向量化模型名称（留空则不启用向量检索）
    embedding_dimension INT          NOT NULL DEFAULT 1536,       -- 向量维度（需与 pgvector 列维度一致）
    temperature         REAL         NOT NULL DEFAULT 0,          -- 采样温度（0~2，业务层未传时默认 0.8，表级默认 0 以兼容首次显式写 0）
    top_p               REAL         NOT NULL DEFAULT 0.95,       -- 核采样阈值（0~1）
    max_tokens          INT          NOT NULL DEFAULT 4096,       -- 单次生成的最大输出 token 数
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),      -- 创建时间
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT now()       -- 最近更新时间
);

COMMENT ON TABLE  config_llm                     IS '大模型配置表（按用户隔离存储 OpenAI 兼容接口、加密 API Key 及生成参数）';
COMMENT ON COLUMN config_llm.user_id             IS '所属用户 ID（主键，逻辑关联 user_svc.users.id）';
COMMENT ON COLUMN config_llm.preset              IS '服务商预设标识（openai / deepseek / qwen / volcengine / custom）';
COMMENT ON COLUMN config_llm.base_url            IS 'OpenAI 兼容接口地址（包含版本路径如 /v1 或 /api/v3）';
COMMENT ON COLUMN config_llm.api_key_enc         IS 'API Key 密文（经 AES-256-GCM 加密后以 Base64 存储）';
COMMENT ON COLUMN config_llm.chat_model          IS '对话与小说写作使用的默认模型名称';
COMMENT ON COLUMN config_llm.embedding_model     IS '长期记忆语义检索使用的向量模型名称（为空表示不启用）';
COMMENT ON COLUMN config_llm.embedding_dimension IS '向量模型输出维度（默认 1536，需与 memory_chunks.embedding 对齐）';
COMMENT ON COLUMN config_llm.temperature         IS '生成采样温度（0.0 ~ 2.0，越高越有想象力，越低越稳定）';
COMMENT ON COLUMN config_llm.top_p               IS '核采样阈值（0.0 ~ 1.0）';
COMMENT ON COLUMN config_llm.max_tokens          IS '单次角色生成的最大输出 token 数';
COMMENT ON COLUMN config_llm.created_at          IS '配置首次创建时间';
COMMENT ON COLUMN config_llm.updated_at          IS '配置最近一次更新时间';

-- 9. Agent 运行步骤产出表（持久化每个协作角色的生成内容，刷新页面不丢失）
CREATE TABLE IF NOT EXISTS agent_run_steps (
    id         BIGSERIAL   PRIMARY KEY,
    run_id     BIGINT      NOT NULL REFERENCES agent_runs (id) ON DELETE CASCADE,
    step       INT         NOT NULL,
    role_key   VARCHAR(64) NOT NULL,
    role_name  VARCHAR(100) NOT NULL DEFAULT '',
    content    TEXT        NOT NULL DEFAULT '',
    status     VARCHAR(32) NOT NULL DEFAULT 'done',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_agent_run_steps_run_step ON agent_run_steps (run_id, step ASC);

COMMENT ON TABLE  agent_run_steps            IS 'Agent 多角色协作每步产出记录表';
COMMENT ON COLUMN agent_run_steps.id         IS '步骤记录主键 ID';
COMMENT ON COLUMN agent_run_steps.run_id     IS '所属运行记录 ID（级联关联 agent_runs.id）';
COMMENT ON COLUMN agent_run_steps.step       IS '执行步骤序号（从 1 开始）';
COMMENT ON COLUMN agent_run_steps.role_key   IS '协作角色标识（如 planner / writer / editor）';
COMMENT ON COLUMN agent_run_steps.role_name  IS '协作角色展示名称';
COMMENT ON COLUMN agent_run_steps.content    IS '该角色本步生成的完整文本内容';
COMMENT ON COLUMN agent_run_steps.status     IS '步骤状态（done | error | canceled）';
COMMENT ON COLUMN agent_run_steps.created_at IS '记录创建时间';
