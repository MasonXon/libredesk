# 统一登录与客户门户 SPA 实施计划

> **给代理执行者：** 必需子技能：推荐使用 `superpowers:subagent-driven-development` 或 `superpowers:executing-plans` 按任务执行。步骤使用 checkbox（`- [ ]`）跟踪。

**目标：** 把独立的服务端渲染客户门户替换为主前端应用里的 Vue SPA 页面，同时把客户登录合并进现有登录页：客服和客户使用同一个 UI、同一个 session，通过角色分流；权限也按角色区分。

**架构：** 继续用现有 `libredesk_session` cookie 作为唯一交互式登录会话。统一登录页的默认方式是邮箱 + 密码：客服和已有密码的客户都直接登录；客户也可以用邮箱验证码作为其他登录方式。新增客户验证码 API、客户门户 JSON API 和按角色跳转逻辑。session 中保存用户类型，并返回给前端用于分流。`/portal/*` 统一返回主 SPA shell，客户数据通过 `/api/v1/portal/*` JSON API 获取；这些 API 用共享 session 鉴权，并在服务端强制校验联系人归属。现有客服 API 保持不变，但 `authenticateUser` 必须显式拒绝 contact session 访问后台 API。

**技术栈：** Go 1.x、fastglue、fasthttp、sqlx/PostgreSQL、Redis、Vue 3、Pinia、Vue Router、共享 shadcn 风格 Vue 组件、Tailwind、Vitest、ESLint。

**需求来源：** 本轮对话中的明确要求：
- “希望登入的是同一个系统，只是权限和角色不同”
- “整个 portal 改成 Vue SPA”
- “同一个系统，只是权限和角色不同”：同一个登录页、同一个 session，登录后按角色跳转。
- “客户默认也是用密码登录，其他登录方式邮箱验证码”：默认表单是邮箱 + 密码；客户可切换到邮箱验证码登录。

## 全局约束

- 客服和客户默认都使用邮箱 + 密码登录。
- 客户除了密码，还可以用邮箱验证码登录；不要强制删除或重置存量客户的密码。
- 密码登录必须按 `user.type` 分流：agent 进入客服系统，contact 进入客户门户。
- 邮箱验证码只作为客户的其他登录方式；agent 邮箱不得通过验证码获得客户门户或后台 session。
- 客服和客户的交互式登录共用 `libredesk_session` cookie 和 `internal/auth.Auth` session manager。
- 后台 API 必须保持 agent-only；即使权限数据异常，contact session 也不能获得后台访问权限。
- 客户门户 API 只能返回当前认证 contact 拥有的数据。
- 私密备注和 continuity email 绝不能出现在客户可见数据里。
- 门户验证码限流保持不变：3 次尝试、30 分钟最多 3 次发送、30 秒重发间隔、验证码 10 分钟有效。
- 门户附件大小/数量限制继续在服务端强制校验。
- 门户开关继续使用 `portal.enabled`；后台开关仍在 `/admin/customer-portal`。
- UI 样式以 `frontend/apps/main` / `frontend/shared-ui` 现有组件为准；不要再单独做一套 CSS 系统。
- 提交信息使用简短英文，不加 `Co-authored-by:` 或任何 AI 署名。

## 重点审查

- 客服密码登录不能接受 contact 用户，除非该请求明确是客户登录并随后按 contact 角色分流；测试放在 `cmd/login_test.go`。
- 客户密码登录必须按 contact 角色创建同一个 session 并跳转到 `/portal`；测试放在 `cmd/login_test.go`。
- 客户 OTP 登录不能创建或接受 agent session；测试放在 `cmd/portal_api_test.go`。
- contact session 访问 `/api/v1/settings/portal` 或任意后台 API 必须 403；测试放在 `cmd/middlewares_test.go` 或 `cmd/portal_api_test.go`。
- 客户工单 API 必须拒绝其他 contact 的 conversation UUID/reference number，返回 404；测试放在 `cmd/portal_api_test.go` 和 `internal/conversation/portal_test.go`。
- OTP 重放、暴力尝试、重发限流和 CSRF 行为必须继续生效；测试放在 `cmd/portal_api_test.go`。
- 私密备注和 continuity email 必须不出现在客户消息 API 响应中；测试放在 `cmd/portal_api_test.go` 或 `internal/conversation/portal_test.go`。
- `/portal/*` 深链必须在刷新后仍返回 SPA shell；测试放在 `cmd/handlers_test.go` 或等价测试文件。

---

### 任务 1：共享 session 角色信息

**文件：**
- 修改：`internal/auth/auth.go`
- 修改：`internal/auth/models/models.go`
- 修改：`cmd/middlewares.go`
- 测试：`internal/auth/auth_test.go`
- 测试：`cmd/middlewares_test.go`

**接口：**
- 消费：现有 `Auth.SaveSession(user amodels.User, r *fastglue.Request) error`、`Auth.ValidateSession(r) (models.User, error)`、`authenticateUser(r, app) (models.User, error)`。
- 产出：session 中保存 `type`；`ValidateSession` 返回的 `models.User.Type` 有值；后台 `authenticateUser` 遇到非 agent session 用户时返回 `PermissionError`。

- [ ] **步骤 1：写失败测试**

添加测试断言：
- `SaveSession` 把 `type` 写入 session，`ValidateSession` 能返回该字段。
- 当 session 的 `type` 为 `contact` 时，`authenticateUser` 返回 `envelope.Error`，且 `ErrorType` 为 `PermissionError`。

- [ ] **步骤 2：运行测试，确认失败**

运行：`go test ./internal/auth ./cmd -run 'TestSession.*Type|TestAuthenticateUser.*Contact' -count=1`

预期：失败，因为 session 还没存储/返回 `type`，且 `authenticateUser` 仍使用 `GetAgentCachedOrLoad`。

- [ ] **步骤 3：实现角色链路**

在 `internal/auth/auth.go` 中把 `type` 加入 `SaveSession` 写入值和 `ValidateSession` 返回值。在 `cmd/middlewares.go` 中，在 `ValidateSession` 后、调用 `GetAgentCachedOrLoad` 前，拒绝 `sessUser.Type != agent` 的 session。

- [ ] **步骤 4：运行测试，确认通过**

运行：`go test ./internal/auth ./cmd -run 'TestSession.*Type|TestAuthenticateUser.*Contact' -count=1`

预期：通过。

- [ ] **步骤 5：提交**

```bash
git add internal/auth/auth.go internal/auth/models/models.go cmd/middlewares.go internal/auth/auth_test.go cmd/middlewares_test.go
git commit -m "feat: carry user role in shared sessions"
```

### 任务 2：客户登录 API

**文件：**
- 修改：`cmd/handlers.go`
- 修改：`cmd/portal.go`
- 新建：`cmd/portal_api.go`
- 测试：`cmd/portal_api_test.go`

**接口：**
- 消费：现有 OTP Redis helper、`sendPortalLoginCode`、`app.user.ResolveContact`、`app.user.Get`、`app.auth.SaveSession`、`app.auth.SetCSRFCookie`；以及扩展后的 `app.user.VerifyPassword`。
- 产出：新增客户邮箱验证码 API；`/api/v1/auth/login` 原接口扩展为支持 agent/contact 两类密码登录并返回 `type`。具体接口：
  - `POST /api/v1/portal/login/code`，JSON 入参 `{email, return?}`，返回成功但不暴露邮箱是否存在。
  - `POST /api/v1/portal/login/verify`，JSON 入参 `{email, code, return?}`，为 contact 创建共享 session，返回 `{user, redirect_to}`。
  - `GET /api/v1/portal/session`，返回当前登录角色和 contact 信息，或匿名状态。
  - 默认密码登录接口 `/api/v1/auth/login` 同时支持 agent 和 contact，返回用户类型，由前端按角色跳转。

- [ ] **步骤 1：写失败测试**

添加测试断言：
- 有效 contact OTP 会写入 `libredesk_session` cookie 和 CSRF cookie，响应角色为 `contact`。
- contact 使用邮箱+密码登录 `/api/v1/auth/login` 会写入同一个共享 session，响应角色为 `contact`。
- agent 邮箱请求 OTP 验证会报错且不创建客户 session。
- disabled contact 会报错。
- OTP 暴力尝试和重发限制仍会拒绝请求。

- [ ] **步骤 2：运行测试，确认失败**

运行：`go test ./cmd -run 'TestPortalAPI.*(Code|Verify|Agent|Disabled|Limit)' -count=1`

预期：失败，因为路由/handler 还不存在。

- [ ] **步骤 3：实现 API handler**

复用/迁移 `handlePortalSendCode` 和 `handlePortalVerifyCode` 的 OTP 校验逻辑，改成纯 JSON 请求/响应。成功时调用 `app.auth.SaveSession` 写入 contact 用户字段和类型，再调用 `SetCSRFCookie`。默认跳转 `/portal`；如果提供了合法的 `/portal...` 返回地址，则跳转该地址。

- [ ] **步骤 4：运行测试，确认通过**

运行：`go test ./cmd -run 'TestPortalAPI.*(Code|Verify|Agent|Disabled|Limit)' -count=1`

预期：通过。

- [ ] **步骤 5：提交**

```bash
git add cmd/handlers.go cmd/portal.go cmd/portal_api.go cmd/portal_api_test.go
git commit -m "feat: add customer sign-in APIs"
```

### 任务 3：客户门户 JSON API

**文件：**
- 修改：`cmd/handlers.go`
- 新建：`cmd/portal_data_api.go`
- 测试：`cmd/portal_api_test.go`

**接口：**
- 消费：现有 `internal/conversation` 门户查询方法、`internal/portalform.Manager.GetForCustomer`、`cmd/portal.go` 的附件 helper。
- 产出：
  - `GET /api/v1/portal/tickets`
  - `GET /api/v1/portal/tickets/{number}`
  - `POST /api/v1/portal/tickets`
  - `POST /api/v1/portal/tickets/{number}/reply`
  - `POST /api/v1/portal/tickets/{number}/read`
  - `GET /api/v1/portal/forms/{id}`
  - `GET /api/v1/portal/config`

所有接口都要求共享 session 登录，且角色为 `contact`。所有工单查询都必须用登录 contact ID 校验归属。

- [ ] **步骤 1：写失败测试**

测试覆盖：
- 匿名请求 → 401。
- agent session → 403。
- contact A 读取 contact B 的工单 → 404。
- contact 回复缺少 CSRF header → 403。
- 工单消息响应中不包含私密备注/continuity 消息。
- 新建工单遵守表单和附件限制。

- [ ] **步骤 2：运行测试，确认失败**

运行：`go test ./cmd -run 'TestPortalDataAPI' -count=1`

预期：失败，因为路由/handler 不存在。

- [ ] **步骤 3：实现 handler**

新增 `portalContactAPI` middleware：校验共享 session、要求 `type == contact`、确认 contact 仍然启用。复用 `getPortalConversation` 的归属判断逻辑，改成 JSON API 版本。返回适合 Vue 组件消费的 DTO，不返回 HTML 模板视图。

- [ ] **步骤 4：运行测试，确认通过**

运行：`go test ./cmd -run 'TestPortalDataAPI' -count=1`

预期：通过。

- [ ] **步骤 5：提交**

```bash
git add cmd/handlers.go cmd/portal_data_api.go cmd/portal_api_test.go
git commit -m "feat: add customer portal data APIs"
```

### 任务 4：为门户路由返回 SPA shell

**文件：**
- 修改：`cmd/handlers.go`
- 修改：`cmd/portal.go`
- 测试：`cmd/portal_api_test.go`

**接口：**
- 消费：`serveIndexPage`、`portalPage` 检查、`/portal` 路由族。
- 产出：`GET|HEAD /portal`、`/portal/login`、`/portal/verify`、`/portal/tickets`、`/portal/tickets/{number}`、`/portal/tickets/new` 返回主应用 `index.html`，带 no-store headers。数据和变更都走 `/api/v1/portal/*`。

- [ ] **步骤 1：写失败测试**

断言每个门户 SPA 路由都返回包含 app root 的 HTML，且 `Content-Type: text/html`。

- [ ] **步骤 2：运行测试，确认失败**

运行：`go test ./cmd -run 'TestPortalSPARoutes' -count=1`

预期：失败，因为现在仍是服务端模板 handler。

- [ ] **步骤 3：替换门户页面路由**

把这些路由改成 `notAuthPage(serveIndexPage)`，或新增 `servePortalIndexPage`，同时检查 `PortalEnabled`。保留 OIDC callback 路由，因为它们是外部 provider 的回调地址。

- [ ] **步骤 4：运行测试，确认通过**

运行：`go test ./cmd -run 'TestPortalSPARoutes' -count=1`

预期：通过。

- [ ] **步骤 5：提交**

```bash
git add cmd/handlers.go cmd/portal.go cmd/portal_api_test.go
git commit -m "feat: serve customer portal as SPA"
```

### 任务 5：统一登录 UI（带客户模式）

**文件：**
- 修改：`frontend/apps/main/src/views/auth/UserLoginView.vue`
- 修改：`frontend/apps/main/src/api/index.js`
- 如需要，修改：`frontend/apps/main/src/stores/appSettings.js` 或等价配置 store
- 测试：`frontend/apps/main/src/views/auth/UserLoginView.test.js`

**接口：**
- 消费：`api.login`、`api.sendPortalCode`、`api.verifyPortalCode`、`api.getPortalSession`。
- 产出：一个登录页，默认就是邮箱 + 密码表单；提供“邮箱验证码登录”的切换入口：
  - 默认模式：agent 和 contact 都使用邮箱 + 密码提交到同一个 `/api/v1/auth/login`。
  - 验证码模式：客户使用邮箱 → 6 位验证码表单，调用 `sendPortalCode` 和 `verifyPortalCode`。
  - 两种模式都使用 `AuthLayout` 和现有 `Card`、`Input`、`Label`、`Button`、`Error` 组件。
  - 成功后：agent 进入原有落地页；contact 进入 `/portal`。

- [ ] **步骤 1：写失败组件测试**

断言：
- 默认密码表单无论 agent 还是 contact 都提交到 `api.login`。
- 切换验证码模式后，把邮箱提交给 `sendPortalCode`，再把验证码提交给 `verifyPortalCode`。
- 客户通过密码或验证码登录成功后都跳转到 `/portal`。
- agent 登录成功后仍进入 agent 落地页。
- OIDC provider 按钮仍然渲染。

- [ ] **步骤 2：运行测试，确认失败**

运行：`cd frontend && ./node_modules/.bin/vitest run apps/main/src/views/auth/UserLoginView.test.js`

预期：失败，因为新 API 方法和 UI 模式不存在。

- [ ] **步骤 3：实现 UI 和 API 方法**

新增 `mode = ref('password' | 'code')`，默认 `password`。复用现有样式和布局，使用现有校验 helper。默认密码表单仍提交 `/api/v1/auth/login`；验证码模式只在用户主动切换后启用。

- [ ] **步骤 4：运行测试，确认通过**

运行：`cd frontend && ./node_modules/.bin/vitest run apps/main/src/views/auth/UserLoginView.test.js`

预期：通过。

- [ ] **步骤 5：提交**

```bash
git add frontend/apps/main/src/views/auth/UserLoginView.vue frontend/apps/main/src/api/index.js frontend/apps/main/src/views/auth/UserLoginView.test.js
git commit -m "feat: unify agent and customer login UI"
```

### 任务 6：门户 Vue 路由和布局

**文件：**
- 新建：`frontend/apps/main/src/layouts/portal/PortalLayout.vue`
- 新建：`frontend/apps/main/src/views/portal/PortalLoginView.vue`
- 新建：`frontend/apps/main/src/views/portal/PortalTicketsView.vue`
- 新建：`frontend/apps/main/src/views/portal/PortalTicketView.vue`
- 新建：`frontend/apps/main/src/views/portal/PortalNewTicketView.vue`
- 修改：`frontend/apps/main/src/router/index.js`
- 测试：`frontend/apps/main/src/router/portal.test.js`
- 测试：每个新 view 的组件测试

**接口：**
- 消费：任务 3 的门户 API 和任务 2 的 session API。
- 产出：`/portal/login`、`/portal`、`/portal/tickets/:number`、`/portal/tickets/new` SPA 路由。路由守卫要求共享 session 的角色是 `contact`；未登录跳 `/portal/login`。

- [ ] **步骤 1：写失败测试**

断言路由守卫把匿名访问 `/portal` 重定向到 `/portal/login`，agent session 不能访问 portal 页面，contact session 可以访问。

- [ ] **步骤 2：运行测试，确认失败**

运行：`cd frontend && ./node_modules/.bin/vitest run apps/main/src/router/portal.test.js apps/main/src/views/portal`

预期：失败，因为路由和组件不存在。

- [ ] **步骤 3：实现门户 layout、路由和 views**

使用主应用现有的组件、卡片、按钮、输入框、表格和 Tailwind token。不要使用帮助中心模板 CSS。通过 JSON API 渲染工单列表、详情、新建工单和回复表单。

- [ ] **步骤 4：运行测试，确认通过**

运行：`cd frontend && ./node_modules/.bin/vitest run apps/main/src/router/portal.test.js apps/main/src/views/portal`

预期：通过。

- [ ] **步骤 5：提交**

```bash
git add frontend/apps/main/src/layouts/portal frontend/apps/main/src/views/portal frontend/apps/main/src/router/index.js frontend/apps/main/src/router/portal.test.js
git commit -m "feat: build customer portal SPA pages"
```

### 任务 7：按角色跳转和退出登录

**文件：**
- 修改：`frontend/apps/main/src/router/index.js`
- 修改：`frontend/apps/main/src/views/auth/UserLoginView.vue`
- 修改：`frontend/apps/main/src/views/authorized/LogoutView.vue` 或等价 logout handler
- 测试：`frontend/apps/main/src/router/redirects.test.js`

**接口：**
- 消费：`/api/v1/portal/session`、现有 user store、共享 logout API。
- 产出：agent 登录后进入 agent 路由；contact 登录后进入 `/portal`；agent 访问 `/portal` 被重定向到 agent home；contact 访问 agent 路由被重定向到 `/portal`；两端都能正常退出。

- [ ] **步骤 1：写失败测试**

断言 agent 和 contact 在登录和路由守卫场景下的跳转行为。

- [ ] **步骤 2：运行测试，确认失败**

运行：`cd frontend && ./node_modules/.bin/vitest run apps/main/src/router/redirects.test.js`

预期：失败。

- [ ] **步骤 3：实现跳转**

在 router guard 里加 session bootstrap，通过 `/api/v1/auth/me` 或 `/api/v1/portal/session` 获取 `user.type`，然后按路由族强制分流。

- [ ] **步骤 4：运行测试，确认通过**

运行：`cd frontend && ./node_modules/.bin/vitest run apps/main/src/router/redirects.test.js`

预期：通过。

- [ ] **步骤 5：提交**

```bash
git add frontend/apps/main/src/router frontend/apps/main/src/views/auth/UserLoginView.vue frontend/apps/main/src/router/redirects.test.js
git commit -m "feat: redirect users by session role"
```

### 任务 8：安全移除旧 HTML portal

**文件：**
- 修改：`cmd/handlers.go`
- 修改：`static/public/web-templates/portal/*`（删除或暂时保留未引用）
- 修改：`static/public/static/portal.css`（删除或暂时保留未引用）
- 测试：`go test ./cmd -run 'TestPortalSPARoutes|TestPortalAPI' -count=1`

**接口：**
- 消费：前面任务的 JSON portal API 和 SPA 路由。
- 产出：没有任何路由再渲染 `portal-login`、`portal-verify`、`portal-tickets`、`portal-ticket`、`portal-new-ticket` 模板。旧模板可先保留为未引用文件，后续再清。

- [ ] **步骤 1：写失败清理断言**

断言 portal 路由响应不再包含服务端渲染特征 class，例如 `pt-auth-card`。

- [ ] **步骤 2：运行测试，确认失败**

运行：`go test ./cmd -run 'TestPortalSPARoutes' -count=1`

预期：失败，直到旧 handler 被完全移除。

- [ ] **步骤 3：移除旧 handler/template 注册**

删除无用 handler 调用和 template 注册。如果 OTP/邮件 helper 仍被 JSON API 使用，则保留。

- [ ] **步骤 4：运行测试，确认通过**

运行：`go test ./cmd -run 'TestPortalSPARoutes|TestPortalAPI' -count=1`

预期：通过。

- [ ] **步骤 5：提交**

```bash
git add cmd/handlers.go cmd/portal.go cmd/portal_template_test.go static/public/web-templates/portal static/public/static/portal.css
git commit -m "chore: remove legacy portal templates"
```

### 任务 9：端到端验证和部署说明

**文件：**
- 如已有门户部署文档，则修改：`README.md`
- 手动验证清单记录在本计划文档

**接口：**
- 消费：前面所有任务。
- 产出：一个通过验证的构建，以及明确的配置步骤：启用门户、选择邮件 inbox、选择 help center。

- [ ] **步骤 1：运行完整自动化检查**

运行：

```bash
go test ./...
cd frontend && ./node_modules/.bin/vitest run
cd frontend && ./node_modules/.bin/eslint . --ext .vue,.js,.jsx,.cjs,.mjs
```

预期：全部通过。

- [ ] **步骤 2：手动 smoke**

构建、stuff、本地启动后验证：
- 默认密码登录 UI 对 agent 和 customer 都可用，agent 登录后进入 agent app，customer 登录后进入 `/portal`。
- 客户切换到验证码模式后，发送验证码、校验验证码，登录后进入 `/portal`。
- customer 能查看自己的工单、新建工单、回复。
- customer 不能访问后台 API，也不能访问其他 contact 的工单。
- `/portal/login` 深链能加载 SPA shell。
- `portal.enabled` 开关仍在 `/admin/customer-portal`。

- [ ] **步骤 3：补充文档**

确保文档说明：在管理后台启用客户门户、选择邮件 inbox、配置 SMTP、可选配置 help center。

- [ ] **步骤 4：仅在文档有变化时提交**

```bash
git add README.md docs
git commit -m "docs: describe unified customer portal setup"
```

## 自检

- 需求覆盖：共用 UI/session — 任务 1、5、7；agent/customer 默认密码登录 + 客户验证码方式 — 任务 2、5；整个门户 SPA — 任务 3、4、6、8；权限/角色分离 — 任务 1、3、7；私密数据隐藏 — 任务 3；门户开关和后台配置 — 任务 9。
- 重点审查：上面列出的每个失败模式都有至少一个带测试的任务覆盖。
- 类型一致性：API 名称固定为 `sendPortalCode`、`verifyPortalCode`、`getPortalSession`；session 角色字段固定为 `type`；角色值固定为 `agent`、`contact`。
- 篇幅比例：计划保持在决策/测试粒度，没有把组件实现逐行写出来。
