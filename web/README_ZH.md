# NanoKVM 前端页面

NanoKVM 前端页面的代码。更多文档请参考 [Wiki](https://wiki.sipeed.com/nanokvm) 。

## 目录结构

```shell
src
├── api                // 后端接口
├── assets             // 资源文件
├── components         // 公共组件
├── i18n               // 多语言
├── jotai             // 全局 jotai 变量
├── lib               // lib
├── pages             // 页面
│    ├── auth             // 鉴权页面
│    ├── desktop          // 远程桌面
│    └── terminal         // 终端
├── router.tsx        // 路由
└── types             // 类型定义
```

## 本地开发

开发服务器会将 `/api`（包括 WebSocket）转发到 NanoKVM，页面与接口同源，登录等功能与设备上一致。

1. 编辑 `.env.development` 文件，将 `NANOKVM_URL` 修改为你的 NanoKVM 地址，例如 `http://192.168.0.1`。
2. 执行 `pnpm dev` 启动服务，然后在浏览器中访问 http://localhost:3001/ 。


建议在浏览器中禁用缓存，防止在开发过程中出现无法访问的情况。

1. 打开开发者工具；
2. 点击 `Network` 选项卡；
3. 勾选 `Disable cache` 选项；
4. 刷新页面。

## 部署

编译：

```shell
cd web
pnpm install
pnpm build
```

1. 编译完成后会生成 `dist` 文件夹；
2. 将该文件夹重命名为 `web`；
3. 将 `web` 文件夹上传到 NanoKVM 的 `/kvmapp/server/` 目录下；
4. 在 NanoKVM 中执行 `/etc/init.d/S95nanokvm restart` 重启服务。


注意：

1. 上传文件需要启用 SSH 功能。请在 Web `设置 - SSH` 中检查 SSH 是否已经启用。
2. 更新 web 目录后，浏览器可能会有缓存。如果遇到打不开页面的情况，请强制刷新或清空缓存。
