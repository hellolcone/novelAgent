# NovelAgent — 多智能体协作长篇小说创作平台

NovelAgent 是一个面向长篇小说创作的 **全栈 AI 多智能体（Multi-Agent）协作平台**。项目采用前后端分离与 Go 微服务架构，结合可编排的多角色 Agent 流水线、基于 `pgvector` 的章节长期记忆与语义检索（RAG），以及沉浸式分屏创作工作台，帮助创作者高效完成从世界观设定、角色塑造到章节续写与润色的全流程创作。

---

## 界面预览

![NovelAgent 创作构想与工作台预览](assets/ui-home.jpg)

---

## 核心特性

### 1. 可编排的多 Agent 创作流水线
- **流水线预设与节点编排**：支持自定义流水线预设（Pipeline Preset）与多阶段角色节点（Pipeline Node），灵活串联大纲规划、正文扩写、细节润色、一致性审校等不同角色。
- **SSE 实时流式输出**：通过 Server-Sent Events（SSE）实时推送每个 Agent 阶段的执行状态与生成内容，内置增量合并批处理（Delta Batcher），兼顾低延迟与流畅渲染。
- **AI 辅助设定**：在世界观、简介等设定表单中提供一键 AI 辅助生成与润色能力。

### 2. 长篇小说长期记忆与语义检索（RAG）
- **后台异步记忆同步**：内置按 `chapter_id` 哈希分片的后台 Worker 池，章节保存后自动触发摘要提取、文本分块与向量化（Embedding）入库，单章串行、多章并行。
- **混合语义检索**：基于 PostgreSQL + `pgvector` 实现章节片段与设定实体的向量检索，在 Agent 生成时自动拼装相关上下文，有效缓解长篇创作中的“遗忘”与设定冲突问题。
- **实体看板与记忆重建**：支持查看/编辑自动提取的记忆实体（人物、地点、物品、事件等），并在切换 Embedding 模型维度时提供告警与一键覆盖重建向量索引。

### 3. 沉浸式创作工作台（Web Studio）
- **多视图协作**：涵盖落地展示页、创作者首页、书架管理、流水线中心、小说创作工作台与系统设置。
- **高效编辑体验**：支持可拖拽分屏、章节目录树、角色档案面板、世界观设定表单、记忆检索面板、自动保存与多主题切换（亮色/暗色等）。

### 4. 灵活的模型配置与安全架构
- **OpenAI 兼容协议**：支持对接任意 OpenAI 兼容接口（对话模型 + Embedding 模型），用户可在前端「设置 -> 模型配置」中独立配置并测试连通性。
- **企业级安全设计**：
  - **API Key 加密存储**：用户填写的大模型 API Key 经 **AES-256-GCM** 加密后落库，返回前端仅展示脱敏掩码。
  - **内部 RPC 鉴权**：微服务间 gRPC 调用通过共享密钥 `InternalToken` 进行 HMAC 签名校验。
  - **SSRF 防护**：默认拦截指向本机/内网/云元数据地址的模型 BaseURL 请求（如需对接本地 Ollama，可在配置中显式配置 `AllowedPrivateHosts` 放行）。
  - **会话与认证**：支持图形验证码、bcrypt 密码哈希、HttpOnly Cookie 会话、L1 本地缓存 + Redis Pub/Sub 实时登出/踢人失效。

---

## 系统架构

```mermaid
flowchart LR
    Web["Web 前端 (Vue 3 + Vite + Pinia)"] -->|HTTP / SSE| GW["gateway (HTTP 网关 :8888)"]
    GW -->|gRPC HMAC| UserRPC["user.rpc (用户与会话服务 :8081)"]
    GW -->|gRPC Stream| AgentRPC["agent.rpc (小说与多智能体服务 :8082)"]

    UserRPC --> PG[("PostgreSQL + pgvector")]
    AgentRPC --> PG
    GW --> Redis[("Redis 会话缓存 / PubSub")]
    UserRPC --> Redis
    AgentRPC --> Redis
    AgentRPC -->|OpenAI Compatible API| LLM["LLM / Embedding 服务"]
```

---

## 技术栈

| 层级 | 技术选型 |
| :--- | :--- |
| **后端框架** | Go 1.26、go-zero v1.11、gRPC / Protobuf |
| **数据与存储** | PostgreSQL（含 `pgvector` 扩展）、GORM + GORM Gen、Redis |
| **前端框架** | Vue 3.5、TypeScript、Vite 8、Vue Router 5、Pinia 4 |
| **UI 与样式** | Element Plus 2、UnoCSS、VueUse |
| **包管理与构建** | Go Modules + Makefile（后端）、pnpm（前端） |

---

## 目录结构

```text
novelAgent/
├── backend/                     # Go 微服务后端（单 Go Module）
│   ├── Makefile                 # 代码生成、编译、测试与启动命令
│   ├── common/                  # 公共基础库（加密、错误码、RPC 鉴权/日志、Token 等）
│   ├── gateway/                 # HTTP 网关与 SSE 流式转发服务 (:8888)
│   │   └── etc/gateway.example.yaml
│   ├── user/                    # 用户认证、验证码与会话管理 gRPC 服务 (:8081)
│   │   └── etc/user.example.yaml
│   ├── agent/                   # 小说/章节/角色/流水线/LLM/长期记忆 gRPC 服务 (:8082)
│   │   └── etc/agent.example.yaml
│   └── sql/                     # PostgreSQL 建表脚本
│       ├── user_schema.sql      # user_svc schema
│       └── agent_schema.sql     # agent_svc schema（依赖 pgvector）
└── web/                         # Vue 3 前端应用
    ├── src/
    │   ├── api/                 # HTTP & SSE 接口封装
    │   ├── components/          # 通用组件、工作台分屏组件、设置组件等
    │   ├── router/              # 路由与鉴权守卫
    │   ├── stores/              # Pinia 状态管理（auth / studio / agentRun / pipeline 等）
    │   ├── styles/              # 主题与设计 Token
    │   ├── types/               # TypeScript 类型定义
    │   └── views/               # 页面视图（首页、书架、工作台、流水线中心、设置等）
    ├── package.json
    └── vite.config.ts
```

---

## 快速开始

### 1. 环境要求
- **Go**：1.24+（项目 `go.mod` 使用 `1.26.4`）
- **Node.js**：`^22.18.0` 或 `>=24.12.0`，推荐使用 **pnpm**
- **PostgreSQL**：15+，且已安装 **`pgvector`** 扩展
- **Redis**：6.0+

### 2. 初始化数据库
在 PostgreSQL 中创建数据库 `novel_agent` 并启用 `pgvector` 扩展，然后依次导入建表脚本：

```bash
# 创建数据库（按需调整用户名与主机）
createdb -U postgres novel_agent

# 启用 pgvector 扩展
psql -U postgres -d novel_agent -c "CREATE EXTENSION IF NOT EXISTS vector;"

# 导入用户服务与智能体服务表结构
psql -U postgres -d novel_agent -f backend/sql/user_schema.sql
psql -U postgres -d novel_agent -f backend/sql/agent_schema.sql
```

### 3. 配置后端服务
三个服务均提供了配置模板，复制为正式配置文件并填写真实参数（正式 `.yaml` 已被 `.gitignore` 忽略，不会被提交）：

```bash
cp backend/user/etc/user.example.yaml backend/user/etc/user.yaml
cp backend/agent/etc/agent.example.yaml backend/agent/etc/agent.yaml
cp backend/gateway/etc/gateway.example.yaml backend/gateway/etc/gateway.yaml
```

**必填配置项说明：**
- `Postgres.DSN`（`user.yaml` / `agent.yaml`）：替换为你的 PostgreSQL 连接密码与地址。
- `InternalToken`（**三个文件必须保持一致**）：用于内部 gRPC 调用的 HMAC 签名密钥，请替换为随机强密钥。
- `Crypto.Secret`（`agent.yaml`）：用于 AES-256-GCM 加密用户大模型 API Key 的强口令。
- `Cache` / `AuthCache`（三个文件）：确保指向同一个 Redis 实例（如有密码请填写 `Pass` / `RedisPass`）。
- 如需对接本地 Ollama 等内网模型地址，请在 `agent.yaml` 的 `LLM.AllowedPrivateHosts` 中取消注释并添加对应主机名。

### 4. 编译并启动后端
在 `backend/` 目录下编译全部服务，并分别在三个终端启动（建议先起 RPC 再起 Gateway）：

```bash
cd backend
make build

# 终端 1：启动用户服务 (:8081)
make run-user

# 终端 2：启动智能体业务服务 (:8082)
make run-agent

# 终端 3：启动 HTTP 网关 (:8888)
make run-gateway
```

### 5. 启动前端
在 `web/` 目录下安装依赖并启动开发服务器：

```bash
cd web
pnpm install
pnpm dev
```

启动后访问前端地址，注册登录账号，并在 **「设置 -> 模型配置」** 中填写你的大模型 BaseURL、API Key、对话模型及 Embedding 模型，测试连通后即可开始创作。

---

## 常用开发命令

### 后端（在 `backend/` 目录下）
```bash
make build        # 编译 user / agent / gateway 三个二进制到 backend/bin/
make test         # 运行所有单元测试
make vet          # 运行 go vet 静态检查
make gen-api      # 根据 gateway/gateway.api 重新生成 HTTP 网关代码（需 goctl）
make gen-rpc      # 根据 *.proto 重新生成 gRPC 代码（需 goctl）
make gen-model    # 根据当前 PostgreSQL 表结构重新生成 GORM Gen 模型与查询代码
```

### 前端（在 `web/` 目录下）
```bash
pnpm dev          # 启动本地开发服务器
pnpm build        # 类型检查并构建生产包（输出到 web/dist/）
pnpm type-check   # 仅运行 vue-tsc 类型检查
pnpm format       # 使用 Prettier 格式化 src/
```

---

## 生产部署注意事项
1. 将三个服务的 `Mode` 均改为 `pro`（网关在 `pro` 模式下会自动强制开启 Cookie `Secure` 属性并校验 Redis 配置）。
2. 数据库与 Redis 跨机房或云托管部署时，请启用 TLS / `sslmode=require`（或 `verify-full`）并配置强密码。
3. 若网关前置了 Nginx / SLB 等反向代理，请在 `gateway.yaml` 中正确配置 `TrustedProxies` 网段，以安全获取真实客户端 IP 与协议。
