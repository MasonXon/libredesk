# 客户门户（Customer Portal）

客服和客户使用同一个登录页、同一个 `libredesk_session`，登录后按角色跳转：

- `agent` → `/inboxes/assigned`，可访问全部后台 API。
- `contact` → `/portal`，只能访问自己的工单。

客户会话无法调用客服 API；客服会话也不会进入客户门户。

## 启用

在管理后台 `/admin/customer-portal` 打开门户开关，对应配置键：

| 配置键 | 说明 |
| --- | --- |
| `portal.enabled` | 总开关。关闭后所有 `/portal` 页面和 API 返回 404。 |
| `portal.inbox_id` | 接收门户工单的邮件 inbox，必须是已启用的 email 渠道。 |
| `portal.help_center_id` | 可选。绑定的 help center，用于文章、表单和文章内新建工单。 |
| `portal.form_id` | 可选。新建工单默认使用的门户表单。 |
| `portal.tickets_from_article_only` | 只允许从 help center 文章页进入新建工单。 |
| `portal.max_attachments` / `portal.max_attachment_size_mb` | 门户附件数量和单文件大小上限，服务端强制校验。 |
| `portal.status_in_progress` / `portal.status_awaiting_reply` / `portal.status_resolved` | 门户展示用的工单状态映射。 |

## 登录方式

同一登录页 `/login` 提供两种模式：

1. **密码登录（默认）**：客服和客户都用邮箱 + 密码。客户账号由联系人的邮箱和密码组成，首次使用需要管理员或系统设置密码。
2. **邮箱验证码**：仅客户模式可用，需要先配置 SMTP（`notification.email.*`）。

可选的 OIDC 登录沿用后台的 OIDC provider 配置，provider 需要开启 `enabled_for_portal`。OIDC 登录成功后同样写入共享 session。

验证码限制：最多尝试 3 次，30 分钟内最多发送 3 次，重发间隔 30 秒，验证码有效期 10 分钟。

## 页面和 API

SPA 深链：

- `/portal`、`/portal/login`、`/portal/verify`
- `/portal/tickets`、`/portal/tickets/new`、`/portal/tickets/{number}`

数据 API（只接受 contact session）：

- `GET /api/v1/portal/session`
- `GET /api/v1/portal/config`
- `GET /api/v1/portal/tickets`
- `GET /api/v1/portal/tickets/{number}`
- `POST /api/v1/portal/tickets`
- `POST /api/v1/portal/tickets/{number}/reply`
- `POST /api/v1/portal/tickets/{number}/read`
- `GET /api/v1/portal/forms/{id}`

登录相关：

- `POST /api/v1/auth/login`（密码，客服和客户共用）
- `POST /api/v1/portal/login/code`
- `POST /api/v1/portal/login/verify`
- `POST /api/v1/auth/logout`（共享 session 退出）

所有写请求需要 `csrf_token` cookie 和 `X-CSRFTOKEN` 请求头一致。

## 数据隔离

- 门户工单查询始终按当前 contact 过滤；访问其他联系人的工单返回 404。
- 私有备注（private notes）和 continuity 邮件不会出现在客户可见的消息里。
- 门户附件类型、数量和大小由服务端校验，不依赖前端限制。
- 客户 session 不能通过 `authenticateUser` 进入客服 API。

## 部署

门户不是独立进程，使用同一个 SPA 构建产物：

```bash
make build
./libredesk
```

`/portal/*` 的 GET/HEAD 请求返回主 SPA 的 `index.html`，由 Vue Router 接管后续路由。确保反向代理没有把 `/portal` 单独指向旧模板目录。
