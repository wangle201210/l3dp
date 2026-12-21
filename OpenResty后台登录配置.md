# 后台登录与默认首页部署

适用于已部署`l3dp`、已配置`HTTPS`和站点根反向代理的服务器。下列两个文件可以分别安装。它们保存在`OpenResty`站点目录，更新应用镜像时会保留。迁移服务器或重建站点时，需要单独恢复。

| 文件 | 作用 | 预期结果 |
|---|---|---|
| `l3dp-admin-landing.conf` | 设置管理员登录后的默认首页 | 管理员进入经营看板，商户仍进入门店资料 |
| `l3dp-admin-login.conf` | 隐藏管理端和商户端的自助注册入口 | 后台账号由管理员创建，客户仍可在`H5`自行注册 |

## 在新服务器上安装

1. 从`1Panel`中找到目标网站的`server`配置，确认其中包含`include /www/sites/你的域名/proxy/*.conf;`。当前站点的宿主机目录是`/opt/1panel/apps/openresty/openresty/www/sites/sly.scyytc.com/proxy/`。新站点按实际安装路径和域名替换。非`1Panel`部署可在对应`server`中直接引入两个文件。
2. 确认`OpenResty`能访问应用。以下配置使用`http://127.0.0.1:19120`。若反代容器无法通过回环地址访问宿主机，两个文件的`proxy_pass`均改为该站点现有根反代使用的可达地址，不附加路径。若修改过`/api/v1`前缀，也要同步调整两个`location`。
3. 确认已支持`ngx_http_lua_module`、`cjson.safe`和`ngx_http_sub_module`。将下方两个代码块分别保存为对应文件，放进站点的`proxy/`目录。保留原有的`root.conf`和微信验证文件规则。若已有同名文件，先备份到该目录之外。若已有完全相同的`location`，合并规则，避免重复定义。
4. 按文末步骤检查配置并平滑重载。无需重新构建或重启应用容器。

## 管理员默认进入经营看板

文件名为`l3dp-admin-landing.conf`。浏览器地址中的`#`后面是前端路由，服务端只需将`GET /api/v1/user/info`响应中的`data.homePath`设为`/l3dp/overview`。不要把`/admin/`或`#`写入该字段。

规则要求菜单中有可见且启用的顶级经营看板。超级管理员或具备`l3dp:dashboard:read`且无商户权限的账号使用该首页。商户和其他无看板权限的账号沿用宿主返回值。规则不分配角色或权限，也不修改数据库。显式指定的跳转目标仍按前端路由逻辑处理。

```nginx
# Prefer the printing dashboard for platform operators. Leave shop-only
# accounts, users without this menu and all permission data unchanged.
location = /api/v1/user/info {
    proxy_pass http://127.0.0.1:19120;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-Port $server_port;
    proxy_set_header Accept-Encoding "";
    proxy_set_header If-None-Match "";
    proxy_set_header If-Modified-Since "";
    proxy_hide_header ETag;
    add_header Cache-Control "private, no-store" always;

    header_filter_by_lua_block {
        if ngx.req.get_method() == "GET" and ngx.status == 200
           and (ngx.header["Content-Type"] or ""):find("application/json", 1, true)
           and not ngx.header["Content-Encoding"] then
            ngx.header.content_length = nil
            ngx.ctx.info_parts = {}
        end
    }
    body_filter_by_lua_block {
        local parts = ngx.ctx.info_parts
        if not parts then return end
        parts[#parts + 1] = ngx.arg[1] or ""
        if not ngx.arg[2] then
            ngx.arg[1] = nil
            return
        end
        local body = table.concat(parts)
        ngx.ctx.info_parts = nil
        ngx.arg[1] = body
        local obj = require("cjson.safe").decode(body)
        if type(obj) ~= "table" or obj.code ~= 0 or type(obj.data) ~= "table" then return end
        local user = obj.data
        if type(user.permissions) ~= "table" or type(user.menus) ~= "table" then return end
        local dashboard, shop, super = false, false, false
        for _, perm in ipairs(user.permissions) do
            if perm == "l3dp:dashboard:read" then dashboard = true end
            if perm == "l3dp:shop:view" then shop = true end
            if perm == "*:*:*" then super = true end
        end
        if not super and (not dashboard or shop) then return end
        for _, menu in ipairs(user.menus) do
            if menu.path == "/l3dp/overview" and menu.perms == "l3dp:dashboard:read"
               and menu.status == 1 and menu.visible == 1 and menu.type == "M" then
                -- Preserve empty arrays, large IDs and all other original JSON bytes.
                ngx.arg[1] = body:gsub('("homePath"%s*:%s*")/[^"]*"', '%1/l3dp/overview"', 1)
                return
            end
        end
    }
}
```

## 隐藏后台注册入口，保留客户注册

文件名为`l3dp-admin-login.conf`。宿主参数`sys.auth.registerEnabled`保持`true`，否则客户的`POST /api/v1/auth/register`也会被禁用。此规则将经本站反代读取的公开前端配置改为`false`，仅控制页面入口。注册接口仍开放，注册成功只授予普通用户角色。管理员仍可在“权限管理 → 用户管理”手动建号。

```nginx
# The admin and merchant login share LinaPro's public UI settings.
# H5 phone signup still uses the unmodified /api/v1/auth/register endpoint.
location = /api/v1/config/public/frontend {
    proxy_pass http://127.0.0.1:19120;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-Port $server_port;
    proxy_set_header Accept-Encoding "";
    proxy_set_header If-None-Match "";
    proxy_set_header If-Modified-Since "";
    proxy_hide_header ETag;
    sub_filter_types application/json;
    sub_filter_once on;
    sub_filter '"registerEnabled":true' '"registerEnabled":false';
    add_header Cache-Control "no-store" always;
}
```

## 检查、重载与验收

先用`docker ps`确认本机的`OpenResty`容器名。以下命令在服务器上执行，替换示例容器名。语法检查失败时先修正问题，避免重载错误配置。

```sh
OPENRESTY='1Panel-openresty-1hE6'
docker exec "$OPENRESTY" openresty -t &&
  docker exec "$OPENRESTY" openresty -s reload
```

用独立的无痕窗口从`https://你的域名/admin/`登录，避免之前的会话或带有`redirect`参数的链接影响验证。

| 验收项 | 预期结果 |
|---|---|
| 管理员登录 | 地址为`/admin/#/l3dp/overview`，能看到经营看板 |
| 已关联门店的商户登录 | 地址为`/admin/#/l3dp/shop`，能看到门店资料，不能访问平台看板 |
| 后台自助注册 | 登录页没有“创建账号”，直接打开`/admin/#/auth/register`回到登录页 |
| 客户注册 | 从`/x/l3dp/h5`打开“登录 / 注册”，能切换到手机号注册表单 |

管理员首页未变化时，在浏览器网络面板检查`/api/v1/user/info`的`data.homePath`、菜单及权限。若响应被压缩、菜单字段改变或看板不可见，首页规则会保留原值。注册入口重新出现时，核对`/api/v1/config/public/frontend`中`data.auth.registerEnabled`经站点访问为`false`、直连应用为`true`，并检查上游字段名和空格是否仍匹配`sub_filter`。

## 回滚

只移走要撤回的配置文件，或恢复安装前的备份。备份不要保留在`proxy/*.conf`匹配范围内。若使用单独的`include`指令，移除对应引用。重新检查并重载，再按角色登录确认。撤回首页规则后恢复宿主默认首页，撤回注册入口规则后后台会再次显示创建账号入口。
