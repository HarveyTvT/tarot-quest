# Tarot Quest 设计文档

- 日期：2026-04-07
- 状态：草案待评审
- 作者：基于与用户的协同设计

## 1. 项目目标

构建一个提供"LLM + TTS 塔罗解读"的 Web 应用。核心价值：用户向虚拟塔罗师提问、抽牌，由 LLM 生成解读、由 TTS 朗读，并支持多轮对话。塔罗师角色由管理员后台统一配置（人设、LLM provider/model、TTS provider/voice 等），普通用户与付费用户分别访问不同等级的塔罗师与牌阵。

## 2. 核心功能与边界

- 用户认证：手机号+短信验证码、微信扫码登录（OAuth）
- 用户类型：普通用户（free）、付费用户（paid）、系统管理员（admin）；free/paid 由订阅有效期决定
- 塔罗师角色（Persona）：仅管理员通过后台配置；包含人设 prompt、LLM provider+model、TTS provider+voice 等
- 牌组（Deck）：管理员可上传管理多套牌图，存储于阿里云 OSS
- 牌阵（Spread）：支持 5+ 种牌阵；普通用户仅能使用单张/三张，付费用户可用全部
- 解读会话（Reading）：一次抽牌 + 围绕该牌阵的多轮对话；游客可发起但触发追问时引导注册
- 多轮对话：普通用户每个 reading 限 3 次追问，付费用户无限
- 历史记录：登录用户可查看历次解读及对话回放
- 订阅付费：订阅制（monthly / yearly），接入支付宝与微信支付
- 后台管理：独立 SPA，管理 persona / deck / spread / plan / user / order / audit-log

显式不在 MVP 范围内的：
- 邮箱密码登录
- 单次解锁、次数包等订阅之外的付费模式
- 用户自建塔罗师
- 塔罗师 RAG / 知识库
- LLM 流式 + 音频流式同步推送（仅采用"文字流式 + 音频整段"模式）
- PWA 与离线缓存
- 多语言（仅中文）

## 3. 技术栈

### 后端

- 语言：Go 1.26
- HTTP 框架：Gin（仅承担中间件、静态资源、单一 multipart 上传 handler）
- ORM：uptrace/bun（MySQL dialect）
- 接口定义：Protocol Buffers + grpc-gateway（in-process 模式，不起独立 gRPC 端口）
- 数据库：MySQL 8+
- 对象存储：阿里云 OSS（私有 bucket，预签名 URL 访问）
- 短信：阿里云短信服务
- 微信开放平台：扫码登录 + 微信支付
- 支付宝开放平台：支付
- LLM provider：OpenAI 兼容协议（覆盖 OpenRouter、硅基流动等）
- TTS provider：ElevenLabs HTTP API、edge-tts（直连 Microsoft Edge TTS websocket，无 Python 依赖）

### 前端

- React 18 + TypeScript + Vite
- 路由：React Router v6
- 状态：Zustand
- 数据请求：TanStack Query
- API 客户端：openapi-typescript 从 grpc-gateway 生成的 OpenAPI JSON 自动生成 TS 类型，配合 openapi-fetch 调用
- UI：TailwindCSS + shadcn/ui
- SSE 消费：原生 EventSource

### 部署形态

单二进制：Go 通过 `//go:embed` 嵌入两个独立打包的 SPA（前台与后台）。生产环境只需运行一个二进制 + MySQL + OSS。

## 4. 仓库结构

```
tarot-quest/
├── proto/                          # Protobuf IDL
│   └── tarot/v1/
│       ├── auth.proto
│       ├── persona.proto
│       ├── reading.proto
│       ├── deck.proto
│       ├── payment.proto
│       └── admin.proto
├── gen/                            # protoc 生成产物，提交进 git
│   ├── go/tarot/v1/*.pb.go
│   └── openapi/tarot.swagger.json
├── internal/
│   ├── auth/                       # 短信、微信 OAuth、JWT、用户/角色
│   ├── persona/                    # 塔罗师 CRUD
│   ├── reading/                    # 抽牌、解读、多轮对话（核心）
│   ├── deck/                       # 牌组、牌、牌阵
│   ├── payment/                    # 订阅、支付宝/微信支付
│   ├── llm/                        # LLM provider 抽象 + Registry
│   ├── tts/                        # TTS provider 抽象 + Registry
│   ├── storage/                    # 阿里云 OSS 客户端
│   ├── db/                         # bun 实例、迁移
│   └── server/                     # gin 装配 + grpc-gateway runtime + 静态嵌入
├── cmd/
│   └── tarot-quest/main.go         # 单二进制入口
├── migrations/                     # SQL 迁移文件
├── configs/
│   └── config.yaml
├── web/                            # 前台 SPA（用户端）
├── web-admin/                      # 后台 SPA（管理端）
├── docs/superpowers/specs/         # 本文件所在
└── Makefile
```

### 模块边界约定

每个 `internal/<module>/` 目录内部自含 model / repo / service / handler 四层，对外暴露 `Service` interface 与 message 类型。其他模块只通过 interface 引用，不依赖具体实现。`cmd/tarot-quest/main.go` 是唯一同时知道所有具体类型的位置，负责依赖注入装配（手写构造，不引 wire/fx）。

### 业务接口约定

所有业务 HTTP 接口先在 `.proto` 中定义，由 grpc-gateway 生成 handler 与 OpenAPI，挂载到 gin 路由组下。gin 仅负责中间件、静态资源与一个例外：`POST /api/v1/admin/uploads/image` multipart 文件上传接口由 gin 直接实现，因为 protobuf 不适合承载二进制流。这是设计上唯一允许绕过 grpc-gateway 的接口类型。

## 5. 数据模型（MySQL / bun）

所有表默认包含：`id BIGINT PK AUTO_INCREMENT`、`created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP`、`updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP`。bun 通过 `bun.BaseModel` 与 tag `bun:",nullzero,notnull,default:current_timestamp"` 实现自动维护。下文表定义省略这三列。

### 5.1 用户与认证

**users**

| 字段 | 类型 | 说明 |
|---|---|---|
| phone | VARCHAR(20) UNIQUE NULL | 手机号登录 |
| wechat_openid | VARCHAR(64) UNIQUE NULL | 微信扫码登录 |
| wechat_unionid | VARCHAR(64) NULL | 跨应用识别 |
| nickname | VARCHAR(64) NOT NULL | |
| avatar_url | VARCHAR(512) NULL | |
| role | ENUM('user','admin') NOT NULL DEFAULT 'user' | 系统级角色 |
| tier | ENUM('free','paid') NOT NULL DEFAULT 'free' | 业务级身份 |
| paid_until | DATETIME NULL | 订阅到期；> NOW() 视为 paid |
| status | ENUM('active','banned') NOT NULL DEFAULT 'active' | |

应用层约束：phone 与 wechat_openid 至少一个非 NULL。tier 字段冗余于 paid_until，支付成功与每日定时 job 共同维护，便于查询过滤。

**sms_codes**

| 字段 | 类型 |
|---|---|
| phone | VARCHAR(20) NOT NULL（索引） |
| code | VARCHAR(8) NOT NULL |
| purpose | ENUM('login','bind') NOT NULL |
| expires_at | DATETIME NOT NULL |
| consumed_at | DATETIME NULL |

**sessions**（refresh token 存储；access token 是无状态 JWT）

| 字段 | 类型 |
|---|---|
| user_id | BIGINT FK NOT NULL |
| refresh_token_hash | CHAR(64) UNIQUE NOT NULL |
| user_agent | VARCHAR(256) NULL |
| expires_at | DATETIME NOT NULL |

### 5.2 塔罗师与牌组

**personas**

| 字段 | 类型 | 说明 |
|---|---|---|
| slug | VARCHAR(64) UNIQUE NOT NULL | URL 友好标识 |
| name | VARCHAR(64) NOT NULL | |
| avatar_url | VARCHAR(512) NULL | OSS URL |
| tagline | VARCHAR(256) NULL | 一句话简介 |
| description | TEXT NULL | 详细介绍 |
| tier | ENUM('free','paid') NOT NULL | 普通用户只能用 free |
| system_prompt | TEXT NOT NULL | LLM 人设 |
| llm_provider_name | VARCHAR(64) NOT NULL | 引用 config.llm.providers[].name |
| llm_model | VARCHAR(128) NOT NULL | |
| llm_temperature | DECIMAL(3,2) NOT NULL DEFAULT 0.7 | |
| llm_max_tokens | INT NOT NULL DEFAULT 2048 | |
| tts_provider_name | VARCHAR(64) NOT NULL | |
| tts_voice_id | VARCHAR(128) NOT NULL | |
| tts_speed | DECIMAL(3,2) NOT NULL DEFAULT 1.0 | |
| default_deck_id | BIGINT FK decks.id NOT NULL | |
| sort_order | INT NOT NULL DEFAULT 0 | |
| is_published | BOOL NOT NULL DEFAULT FALSE | 草稿/发布 |

**decks**

| 字段 | 类型 |
|---|---|
| name | VARCHAR(64) NOT NULL |
| slug | VARCHAR(64) UNIQUE NOT NULL |
| description | TEXT NULL |
| cover_url | VARCHAR(512) NULL |
| is_default | BOOL NOT NULL DEFAULT FALSE |

应用层约束：全局只允许一个 deck 的 `is_default = TRUE`。

**cards**

| 字段 | 类型 |
|---|---|
| deck_id | BIGINT FK decks.id NOT NULL |
| card_number | INT NOT NULL（0..77） |
| arcana | ENUM('major','minor') NOT NULL |
| suit | ENUM('cups','wands','swords','pentacles') NULL |
| rank | VARCHAR(16) NULL |
| name | VARCHAR(64) NOT NULL |
| image_url | VARCHAR(512) NOT NULL |
| keywords_upright | JSON NOT NULL |
| keywords_reversed | JSON NOT NULL |
| meaning_upright | TEXT NOT NULL |
| meaning_reversed | TEXT NOT NULL |

UNIQUE: `(deck_id, card_number)`。

**spreads**

| 字段 | 类型 |
|---|---|
| name | VARCHAR(64) NOT NULL |
| slug | VARCHAR(64) UNIQUE NOT NULL |
| card_count | INT NOT NULL |
| tier | ENUM('free','paid') NOT NULL |
| positions | JSON NOT NULL |
| sort_order | INT NOT NULL DEFAULT 0 |

`positions` 形如 `[{"index":0,"name":"过去","description":"..."}, ...]`。

MVP 内置 5 种牌阵：单张牌、三张牌（过去/现在/未来）、凯尔特十字（10）、爱情金字塔（7）、事业四要素（4）。前两者 tier=free，其余 paid。

### 5.3 解读与对话

**readings**

| 字段 | 类型 |
|---|---|
| user_id | BIGINT FK NULL |
| anon_session_id | CHAR(36) NULL |
| persona_id | BIGINT FK NOT NULL |
| deck_id | BIGINT FK NOT NULL |
| spread_id | BIGINT FK NOT NULL |
| question | TEXT NOT NULL |
| status | ENUM('drawn','interpreted','closed') NOT NULL |
| follow_up_count | INT NOT NULL DEFAULT 0 |
| started_at | DATETIME NOT NULL |
| closed_at | DATETIME NULL |

索引：`(user_id, started_at DESC)`、`(anon_session_id)`。
应用层约束：`user_id` 与 `anon_session_id` 至少一个非 NULL。

**reading_cards**

| 字段 | 类型 |
|---|---|
| reading_id | BIGINT FK NOT NULL |
| position_index | INT NOT NULL |
| card_id | BIGINT FK NOT NULL |
| reversed | BOOL NOT NULL |

UNIQUE: `(reading_id, position_index)`。

**reading_messages**

| 字段 | 类型 |
|---|---|
| reading_id | BIGINT FK NOT NULL |
| role | ENUM('user','assistant','system') NOT NULL |
| content | MEDIUMTEXT NOT NULL |
| audio_object_key | VARCHAR(512) NULL | OSS object key（不存签名 URL） |
| audio_duration_ms | INT NULL |
| audio_error | VARCHAR(256) NULL | TTS 失败原因 |
| tokens_prompt | INT NULL |
| tokens_completion | INT NULL |
| llm_provider_name | VARCHAR(64) NULL | 留痕 |
| llm_model | VARCHAR(128) NULL |
| tts_provider_name | VARCHAR(64) NULL |
| tts_voice_id | VARCHAR(128) NULL |

索引：`(reading_id, created_at)`。

### 5.4 支付与订阅

**subscription_plans**

| 字段 | 类型 |
|---|---|
| code | VARCHAR(32) UNIQUE NOT NULL |
| name | VARCHAR(64) NOT NULL |
| price_cents | INT NOT NULL |
| duration_days | INT NOT NULL |
| is_active | BOOL NOT NULL DEFAULT TRUE |

**orders**

| 字段 | 类型 |
|---|---|
| order_no | CHAR(32) UNIQUE NOT NULL |
| user_id | BIGINT FK NOT NULL |
| plan_id | BIGINT FK NOT NULL |
| amount_cents | INT NOT NULL |
| channel | ENUM('alipay','wechat') NOT NULL |
| status | ENUM('pending','paid','failed','refunded','closed') NOT NULL |
| channel_trade_no | VARCHAR(64) NULL |
| paid_at | DATETIME NULL |
| raw_notify | JSON NULL |

索引：`(user_id, created_at DESC)`、`(status)`。

**subscriptions**

| 字段 | 类型 |
|---|---|
| user_id | BIGINT FK NOT NULL |
| order_id | BIGINT FK UNIQUE NOT NULL |
| plan_id | BIGINT FK NOT NULL |
| starts_at | DATETIME NOT NULL |
| ends_at | DATETIME NOT NULL |

### 5.5 系统/审计

**audit_logs**

| 字段 | 类型 |
|---|---|
| actor_user_id | BIGINT FK NOT NULL |
| action | VARCHAR(64) NOT NULL |
| target_type | VARCHAR(32) NULL |
| target_id | BIGINT NULL |
| metadata | JSON NULL |

## 6. LLM 与 TTS 抽象

### 6.1 接口定义

```go
// internal/llm
type Provider interface {
    Name() string
    Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
    ChatStream(ctx context.Context, req ChatRequest) (<-chan ChatChunk, error)
}

type ChatRequest struct {
    Model       string
    Messages    []Message  // role: system|user|assistant
    Temperature float32
    MaxTokens   int
}

type ChatChunk struct {
    Delta            string
    FinishReason     string
    PromptTokens     int  // 仅在最后一个 chunk 填充
    CompletionTokens int
}

type Registry struct{ providers map[string]Provider }
func (r *Registry) Get(name string) (Provider, error)
```

```go
// internal/tts
type Synthesizer interface {
    Name() string
    Synthesize(ctx context.Context, req SynthRequest) (SynthResponse, error)
    ListVoices(ctx context.Context) ([]Voice, error)
}

type SynthRequest struct {
    Text    string
    VoiceID string
    Speed   float32
}

type SynthResponse struct {
    Audio      []byte
    MimeType   string  // audio/mpeg
    DurationMs int
}

type Registry struct{ providers map[string]Synthesizer }
```

### 6.2 配置示例

```yaml
llm:
  providers:
    - name: openrouter-default
      kind: openai_compatible
      base_url: https://openrouter.ai/api/v1
      api_key_env: OPENROUTER_API_KEY
    - name: siliconflow-default
      kind: openai_compatible
      base_url: https://api.siliconflow.cn/v1
      api_key_env: SILICONFLOW_API_KEY

tts:
  providers:
    - name: elevenlabs-main
      kind: elevenlabs
      api_key_env: ELEVENLABS_API_KEY
    - name: edge-tts-default
      kind: edge_tts
```

### 6.3 设计要点

- Persona 表存的是 `llm_provider_name` / `tts_provider_name` 字符串，运行时由 Registry 解析为具体 client；DB 不存任何 API key
- 当前唯一 LLM kind 是 `openai_compatible`，覆盖 OpenRouter / 硅基流动 / 任何 OpenAI 兼容网关；后续接入 Anthropic 原生只需新增一个 `kind`，调用方代码不变
- TTS edge_tts 的 Go 实现通过 https://realdubbing.com/api/tts/generate 第三方代理调用 Microsoft Edge TTS（无需鉴权，不依赖 Python 子进程）；voice id 使用标准的 Microsoft Edge TTS 命名（如 zh-CN-XiaoxiaoNeural）
- 后台编辑 persona 时校验 provider name 必须在 Registry 中注册，避免运行时错误
- `reading_messages` 持久化"当时使用的 provider/model/voice"，后续若管理员改了 persona 配置，历史消息仍可追溯原始上下文

## 7. Proto / API 接口

### 7.1 文件划分

- `proto/tarot/v1/auth.proto` —— `AuthService`
- `proto/tarot/v1/persona.proto` —— `PersonaService`
- `proto/tarot/v1/reading.proto` —— `ReadingService`
- `proto/tarot/v1/deck.proto` —— `DeckService`
- `proto/tarot/v1/payment.proto` —— `PaymentService`
- `proto/tarot/v1/admin.proto` —— `AdminService`

### 7.2 AuthService

| RPC | HTTP |
|---|---|
| SendSmsCode | POST /api/v1/auth/sms/send |
| LoginBySms | POST /api/v1/auth/sms/login |
| WechatQrCreate | POST /api/v1/auth/wechat/qr |
| WechatQrPoll | GET /api/v1/auth/wechat/qr/{scene} |
| WechatCallback | POST /api/v1/auth/wechat/callback |
| RefreshToken | POST /api/v1/auth/refresh |
| Logout | POST /api/v1/auth/logout |
| Me | GET /api/v1/auth/me |

`LoginResponse { access_token, refresh_token, user UserProfile }`，`UserProfile` 含 role/tier/paid_until。

### 7.3 PersonaService（公开）

| RPC | HTTP |
|---|---|
| ListPersonas | GET /api/v1/personas |
| GetPersona | GET /api/v1/personas/{slug} |

返回的公开 Persona 不含 system_prompt、provider/model 等敏感字段。

### 7.4 ReadingService（核心）

| RPC | HTTP |
|---|---|
| CreateReading | POST /api/v1/readings |
| StreamInterpretation | GET /api/v1/readings/{reading_id}/interpretation/stream |
| StreamFollowUp | POST /api/v1/readings/{reading_id}/follow_up |
| RegenerateMessageAudio | POST /api/v1/readings/{reading_id}/messages/{message_id}/audio/regenerate |
| CloseReading | POST /api/v1/readings/{reading_id}/close |
| GetReading | GET /api/v1/readings/{reading_id} |
| ListMyReadings | GET /api/v1/readings |
| ClaimAnonymousReadings | POST /api/v1/readings/claim |

`StreamInterpretation` 与 `StreamFollowUp` 为 server-streaming，grpc-gateway 自动暴露为 SSE（`text/event-stream`）。流的语义：

- 中间事件：`InterpretationChunk { string delta = 1; bool done = 2; }`
- 末尾事件：`InterpretationChunk { done = true, message_id, audio_url, audio_duration_ms, audio_error }`
- 末尾事件中的 `audio_url` 为对 OSS 私有对象生成的预签名 URL（默认 1 小时有效期）；若 TTS 失败则为空且 `audio_error` 描述原因

### 7.5 DeckService（公开）

| RPC | HTTP |
|---|---|
| ListDecks | GET /api/v1/decks |
| GetDeck | GET /api/v1/decks/{slug} |
| ListSpreads | GET /api/v1/spreads |

### 7.6 PaymentService

| RPC | HTTP | 说明 |
|---|---|---|
| ListPlans | GET /api/v1/plans | 公开 |
| CreateOrder | POST /api/v1/orders | 已登录 |
| GetOrder | GET /api/v1/orders/{order_no} | 已登录 |
| ListMyOrders | GET /api/v1/orders | 已登录 |
| AlipayNotify | POST /api/v1/payment/alipay/notify | 第三方回调；body 为 google.api.HttpBody |
| WechatPayNotify | POST /api/v1/payment/wechat/notify | 第三方回调；body 为 google.api.HttpBody |

### 7.7 AdminService（要求 role=admin）

- Persona：List / Create / Update / Delete / Publish
- LLM 与 TTS：ListLLMProviders、ListTTSVoices（数据源是配置 Registry，不查 DB）
- Deck：List / Create / Update；Card：Update
- Spread：List / Create / Update / Delete
- Plan：List / Create / Update / Toggle
- User：List / Update（role / status / 手动延长 paid_until）
- Order：List
- AuditLog：List
- Dashboard：Stats（用户数、今日订单、MRR、今日 reading 数）

所有 admin 接口前缀 `/api/v1/admin/*`。

### 7.8 文件上传例外

```
POST /api/v1/admin/uploads/image
  multipart/form-data: file
  → 200 { url: "https://oss.../uploads/xxx.png" }
```

由 gin 直接处理。前端拿到 URL 后再通过 proto 接口写入业务表。

### 7.9 错误约定

业务错误返回标准 gRPC status code，由 grpc-gateway 自动映射 HTTP：

| Code | HTTP | 用途示例 |
|---|---|---|
| InvalidArgument | 400 | 参数校验失败 |
| Unauthenticated | 401 | 未登录 |
| PermissionDenied | 403 | 角色不足、tier 不足 |
| NotFound | 404 | 资源不存在 |
| ResourceExhausted | 429 | 追问超额、SMS 频率限制 |
| FailedPrecondition | 412 | 状态机不允许、订阅未激活 |
| Internal | 500 | 服务端错误 |

业务错误码以字符串形式塞入 status detail，例如 `TAROT_LOGIN_REQUIRED`、`TAROT_QUOTA_EXCEEDED`、`TAROT_SUBSCRIPTION_REQUIRED`、`TAROT_SPREAD_TIER_REQUIRED`、`TAROT_PERSONA_TIER_REQUIRED`。前端按业务码显示文案。

## 8. 关键交互流程

### 8.1 匿名用户首次解读 + 转登录

1. 前端在 localStorage 生成 UUIDv4 作为 `anon_session_id`，每次请求通过 header `X-Anon-Session: <uuid>` 发送
2. `GET /api/v1/personas?tier=free` 列出免费塔罗师
3. `POST /api/v1/readings` 创建 reading；service 校验 persona/spread tier=free，使用 `crypto/rand` 洗牌抽 N 张，写 readings + reading_cards
4. 前端建立 SSE 连接 `GET /api/v1/readings/{id}/interpretation/stream`
5. service 拼装 messages（system: persona.system_prompt + 牌面摘要；user: 用户问题），调 `llm.ChatStream`
6. 边收 chunk 边推送 `InterpretationChunk { delta }`
7. 流结束：写 reading_messages（assistant），同步调 `tts.Synthesize`，PutObject 到 OSS 私有 bucket（key 形如 `tarot/readings/{rid}/messages/{mid}.mp3`），生成预签名 URL
8. 推送末尾事件 `{ done=true, message_id, audio_url, audio_duration_ms }` 后关闭流
9. 用户点"追问"：`POST /api/v1/readings/{id}/follow_up`；service 检查 user.is_anonymous → `PermissionDenied + TAROT_LOGIN_REQUIRED`
10. 前端弹注册引导 → 用户完成手机号或微信登录 → 拿到 token
11. 前端调 `POST /api/v1/readings/claim { anon_session_id }`：`UPDATE readings SET user_id=?, anon_session_id=NULL WHERE anon_session_id=?`
12. 前端重新调 follow_up 接口，正常进入多轮对话流程

### 8.2 付费用户多轮追问 + 配额检查

1. `POST /api/v1/readings`：service 校验 persona.tier=paid 时要求 `user.tier='paid' && user.paid_until > NOW()`，否则 `FailedPrecondition + TAROT_SUBSCRIPTION_REQUIRED`；spread 同理
2. 抽牌、首次解读流程同 8.1 步骤 4-8
3. `POST /api/v1/readings/{id}/follow_up`：
   - 加载 reading 与已有 messages
   - 配额检查：若 `user.tier='free' && reading.follow_up_count >= 3` → `ResourceExhausted + TAROT_QUOTA_EXCEEDED`
   - 拼对话上下文：`[system + 牌面摘要, assistant 初次解读, ...历史 user/assistant 交替, user 本次问题]`
   - 长上下文管理：若总 token 超过 `persona.llm_max_tokens * 0.6`，丢弃最早的 user/assistant 对，保留 system 与初次解读。MVP 不做 summarize
   - 调 `llm.ChatStream`、写 user + assistant 两条消息、`UPDATE readings.follow_up_count = follow_up_count + 1`
   - TTS + OSS 流程同 8.1

### 8.3 订阅购买（支付宝）

1. `GET /api/v1/plans`
2. `POST /api/v1/orders { plan_code, channel:'alipay' }`：service 生成 order_no，写 orders（status=pending），调 alipay client 的 TradePagePay 拿到 form_html，返回前端
3. 前端跳转/打开支付宝收银台，用户完成支付
4. 支付宝异步通知 `POST /api/v1/payment/alipay/notify`：
   - 用 alipay 公钥验签
   - 解析 out_trade_no 找到 order
   - 事务：
     - `UPDATE orders SET status='paid', channel_trade_no=?, paid_at=NOW(), raw_notify=? WHERE order_no=? AND status='pending'`
     - 受影响行 = 1 时继续，否则视为重复回调直接返回 success
     - `INSERT subscriptions (user_id, order_id, plan_id, starts_at=NOW(), ends_at=NOW()+plan.duration)`
     - `UPDATE users SET tier='paid', paid_until=GREATEST(COALESCE(paid_until, NOW()), ends_at) WHERE id=?`
   - 返回 `success`（支付宝约定的固定字符串）
5. 前端轮询 `GET /api/v1/orders/{order_no}` 直到 status=paid，跳"购买成功"页，并调 `/auth/me` 刷新本地用户信息

微信支付逻辑相同，差异封装在 channel adapter 中：回调内容是 JSON、签名算法不同、应答体格式不同。

### 8.4 Admin 创建塔罗师

1. `GET /api/v1/admin/llm/providers` → 从 LLM Registry 列出 provider names
2. `GET /api/v1/admin/tts/providers/{name}/voices` → 调用 `tts.ListVoices`
3. `POST /api/v1/admin/uploads/image`（multipart）→ 上传头像到 OSS → 返回 url
4. `POST /api/v1/admin/personas`（JSON 含 url、provider 选择、prompt）→ AdminCreatePersona：校验 provider name 在 Registry 存在 → INSERT personas（is_published=false）→ INSERT audit_logs
5. `POST /api/v1/admin/personas/{id}/publish` → UPDATE is_published=true

### 8.5 服务启动

`cmd/tarot-quest/main.go`：

1. 加载 `configs/config.yaml` + 环境变量
2. 连接 MySQL → bun.DB
3. 运行 pending migrations
4. 构建 LLM Registry：遍历 `config.llm.providers`，按 kind 实例化 client
5. 构建 TTS Registry：同上
6. 构建 OSS client
7. 构建模块 service：auth / persona / reading / deck / payment / admin（构造函数手动注入依赖）
8. 构建 gin engine + 全局中间件（recover、CORS、request log、JWT 解析、限流）
9. 构建 grpc-gateway runtime mux，把每个 service 注册为 in-process handler
10. mux 挂到 gin 的 `/api/v1/*` group
11. 单独注册 `POST /api/v1/admin/uploads/image` 的 gin handler
12. `//go:embed all:web/dist` 与 `//go:embed all:web-admin/dist` 挂载（详见 §10）
13. `http.ListenAndServe`

## 9. 认证、权限与限流

- Access token：JWT，签名算法 HS256，包含 `user_id`、`role`、`tier`、`exp`；默认 1 小时
- Refresh token：随机 256 位字符串，hash 后存入 `sessions` 表；默认 30 天
- gin 中间件 `JWTMiddleware`：解析 Authorization header；无 token 时构造匿名 user 注入 context（is_anonymous=true，并从 `X-Anon-Session` header 取 anon id）；有 token 时解析失败返回 401
- gin 中间件 `RequireRole(role)`：用于 `/api/v1/admin/*` 路由组，role != admin 返回 403
- 业务级 tier 校验由 service 自行完成（更灵活，按字段而非按路由）
- 限流（基于 IP + user_id 复合 key，使用进程内 token bucket，MVP 不引 redis）：
  - `SendSmsCode`：单手机号 60 秒 1 次、单 IP 每分钟 5 次
  - `StreamInterpretation` / `StreamFollowUp`：单 user 每分钟 6 次
  - 其他默认：单 IP 每秒 20 次

## 10. 部署与构建

### 10.1 双 SPA 嵌入

```go
//go:embed all:web/dist
var webFS embed.FS

//go:embed all:web-admin/dist
var adminFS embed.FS
```

挂载顺序（gin 路由由前向后匹配）：

| 优先级 | 路径 | 内容 |
|---|---|---|
| 1 | `/api/v1/*` | grpc-gateway mux |
| 2 | `/admin/assets/*`、`/admin/*.js`、`/admin/*.css`、`/admin/*.svg` | `web-admin/dist` 静态资源 |
| 3 | `/admin`、`/admin/*`（其他） | SPA fallback → `web-admin/dist/index.html` |
| 4 | `/assets/*`、`/*.js`、`/*.css`、`/favicon.ico`、`/*.svg` | `web/dist` 静态资源 |
| 5 | `/`、`/*`（其他） | SPA fallback → `web/dist/index.html` |

vite 配置：
- `web/vite.config.ts`：`base: '/'`
- `web-admin/vite.config.ts`：`base: '/admin/'`

### 10.2 OpenAPI 共享

两个前端项目各自跑 `codegen.sh`，从同一份 `gen/openapi/tarot.swagger.json` 生成各自的 `src/api/generated.ts`。MVP 不引 npm workspaces。

### 10.3 开发模式

| 进程 | 端口 |
|---|---|
| Go 后端（air 热重载） | 8080 |
| `web` Vite dev | 5173（proxy `/api` → 8080） |
| `web-admin` Vite dev | 5174（proxy `/api` → 8080，base `/admin/`） |

### 10.4 Makefile 目标

```
make proto              # 重新生成 .pb.go 与 openapi.json
make web-codegen        # 两个前端项目各自 codegen
make web-build          # 两个前端项目 npm run build
make build              # proto && web-build && go build
make dev-backend        # air
make dev-web            # cd web && npm run dev
make dev-admin          # cd web-admin && npm run dev
make migrate            # 运行迁移
```

### 10.5 配置文件

```yaml
server:
  addr: ":8080"
  base_url: "https://tarot.example.com"

db:
  dsn: "user:pass@tcp(localhost:3306)/tarot?parseTime=true&charset=utf8mb4"

jwt:
  secret_env: JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h

storage:
  oss:
    endpoint: oss-cn-hangzhou.aliyuncs.com
    bucket: tarot-quest
    access_key_id_env: OSS_AK_ID
    access_key_secret_env: OSS_AK_SECRET
    presign_ttl: 1h

sms:
  aliyun:
    access_key_id_env: SMS_AK_ID
    access_key_secret_env: SMS_AK_SECRET
    sign_name: "塔罗探索"
    template_code: "SMS_xxx"

wechat:
  app_id_env: WECHAT_APP_ID
  app_secret_env: WECHAT_APP_SECRET

payment:
  alipay:
    app_id_env: ALIPAY_APP_ID
    private_key_env: ALIPAY_PRIVATE_KEY
    public_key_env: ALIPAY_PUBLIC_KEY
    notify_url: "https://tarot.example.com/api/v1/payment/alipay/notify"
    return_url: "https://tarot.example.com/pay/success"
  wechat:
    mch_id_env: WECHAT_MCH_ID
    api_key_env: WECHAT_PAY_API_KEY
    notify_url: "https://tarot.example.com/api/v1/payment/wechat/notify"

llm:
  providers:
    - name: openrouter-default
      kind: openai_compatible
      base_url: https://openrouter.ai/api/v1
      api_key_env: OPENROUTER_API_KEY
    - name: siliconflow-default
      kind: openai_compatible
      base_url: https://api.siliconflow.cn/v1
      api_key_env: SILICONFLOW_API_KEY

tts:
  providers:
    - name: elevenlabs-main
      kind: elevenlabs
      api_key_env: ELEVENLABS_API_KEY
    - name: edge-tts-default
      kind: edge_tts
```

## 11. 错误处理与可观测性

- 结构化日志：使用 `log/slog`，所有请求带 trace_id（gin 中间件生成）
- panic 恢复：gin recover 中间件，记录 stack 后返回 500
- LLM/TTS 调用失败：service 层 retry 1 次（指数退避），仍失败则按场景：
  - 文字流失败 → SSE 推送 error 事件，前端展示"解读失败，请重试"
  - TTS 失败 → 不阻塞文字结果，末尾事件 `audio_url=""` + `audio_error` 字段
- 支付回调日志：原始内容存入 `orders.raw_notify` 与 `audit_logs`
- 度量：MVP 阶段使用 Prometheus client_golang 暴露 `/metrics`，记录请求量、延迟、LLM 调用次数与失败率

## 12. 测试策略

- **单元测试**：service 层逻辑用 testify + sqlmock；LLM/TTS provider 用 fake 实现
- **集成测试**：Go test 启动 `httptest` server + 真实 MySQL（docker-compose 起一个测试库）+ stub 的 LLM/TTS provider，覆盖关键流程：创建 reading、SSE 解读、追问配额、支付回调幂等、匿名认领
- **支付回调测试**：构造支付宝/微信的签名 payload（用测试密钥），验证幂等与发券逻辑
- **前端测试**：MVP 仅做关键 hook 的单元测试（vitest），不引入 e2e
- **手动验收清单**：
  - 匿名 → 解读 → 追问触发登录 → 登录后认领 → 继续追问
  - free 用户尝试 paid persona → 提示订阅
  - free 用户达到 3 次追问 → 提示订阅
  - 订阅成功 → 立刻能用 paid persona 与 paid spread
  - 续费叠加 paid_until
  - 后台创建/编辑 persona、上传牌图、编辑 spread

## 13. 风险与待决问题

1. **edge-tts Go 实现**：需调研可用的开源库或自行实现 websocket 客户端；若工作量大，MVP 可先只实现 ElevenLabs，edge-tts 留作 P1
2. **微信扫码登录资质**：需开发者申请微信开放平台账号；本地开发期间用 mock provider 替代
3. **支付商户资质**：支付宝/微信支付需企业资质；本地开发期间用 sandbox + mock 回调
4. **bun MySQL JSON 支持**：bun 对 MySQL JSON 字段的反序列化需用 `json.RawMessage` 或自定义类型；写代码前确认
5. **SSE 与 grpc-gateway 行为**：默认 `text/event-stream` 输出格式需在原型阶段验证一次，确认前端 EventSource 能正确消费
6. **OSS 私有 bucket 预签名**：阿里云 OSS Go SDK 的 `SignURL` 方法可生成预签名 URL，确认其生命周期与 STS 临时凭证策略

## 14. 后续阶段（不在 MVP 内）

- 流式 TTS（边出文字边出音频片段）
- 用户自建塔罗师与分享
- 塔罗师 RAG / 知识库
- 多语言界面与多语言 voice
- 单次塔罗师解锁、次数包等付费模式
- 移动端原生 App
