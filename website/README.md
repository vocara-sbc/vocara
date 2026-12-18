# Vocara 产品介绍站

面向客户的产品与业务介绍单页，内容包括来电接待、排队分配、坐席协作、机器人话术、人机转接、外呼任务、通话记录和交付方式。页面使用纯 HTML、CSS 和少量原生 JavaScript，不需要 Node.js、构建工具或外部 CDN。

## 本地预览

在 `vocara` 仓库根目录执行：

```bash
python3 -I -m http.server 8000 --bind 127.0.0.1 --directory website
```

Windows 也可以使用：

```bat
py -I -m http.server 8000 --bind 127.0.0.1 --directory website
```

浏览器打开 <http://127.0.0.1:8000/>。

## 系统截图

截图只使用真实系统页面，不使用设计示意图、伪造数据或其他产品的界面。建议准备：

- `screenshots/admin.png`：管理后台或业务概览；
- `screenshots/agent.png`：坐席工作台或历史通话；
- `screenshots/ringing.png`：客户来电振铃和接听入口；
- `screenshots/talking.png`：接通后的坐席通话与业务处理；
- `screenshots/flow.png`：话术流程编辑器，需同时看到话术树和节点配置；
- `screenshots/outbound.png`：外呼任务或机器人列表。

将图片放入 `website/screenshots/` 后，页面会自动显示“系统界面”区块和对应导航，并支持点击查看大图。未放置图片时，该区块保持隐藏；当前仓库包含六张 1600×1000 的真实系统截图，账号、分机号码、队列名称、客户资料、工单内容和通话标识已作马赛克处理。公开前仍应结合实际页面检查是否有遗漏的中文业务数据。

截图建议采用浏览器宽屏视口，宽度 1440–1920 像素，保持 100% 缩放，优先展示完整业务区域。PNG 适合界面原图；图片较大时可在不影响文字清晰度的前提下转换为高质量 WebP 或 JPG，并同步修改 `index.html` 中 `screenshots` 数组的文件扩展名、标题和替代文本。

公开发布前必须检查并遮蔽：

- 客户姓名、电话号码、证件、地址和工单内容；
- 坐席、管理员、租户和账号信息；
- 令牌、密码、License、安装标识及其他授权信息；
- 内部主机、IP、域名、集群和文件路径；
- 浏览器书签、无关标签页及本地调试信息。

可以增加或减少截图，修改 `index.html` 中的 `screenshots` 数组即可。数组顺序决定页面展示顺序，目前每项使用 `file`、`title` 和 `alt` 三个字段。

## 发布到 GitHub Pages

仓库包含 `.github/workflows/pages.yml`。将 `website/` 和工作流推送到 `main` 后，在 GitHub 仓库打开 **Settings → Pages**，把 **Build and deployment → Source** 设置为 **GitHub Actions**。工作流会自动上传并发布 `website/`；也可以在 **Actions → Pages → Run workflow** 手动触发。

项目站点地址为：

```text
https://<owner>.github.io/<repository>/
```

当前仓库对应：

```text
https://vocara-sbc.github.io/vocara/
```

仓库可见性和 GitHub 套餐决定 Pages 是否可用。若仓库为私有，应先在 GitHub 设置中确认当前套餐支持私有仓库 Pages。

## 内容维护

- 业务介绍直接修改 `index.html`，样式和脚本也内联在同一文件中。
- 公开站以业务价值和使用场景为主，不展示服务端口、启动命令、内部调用地址或具体技术组件清单；开发和部署细节保留在仓库 README 与部署文档中。
- 功能描述应与当前已交付能力一致。外呼任务目前提供任务、名单和机器人关联管理，不应在公开页面表述为已经具备完整的自动外呼调度。
- 文档按钮指向 GitHub 上的 `vocara` 仓库；仓库所有者、名称或默认分支变化时，需要同步这些绝对链接。
- 不写入内部主机地址、账号、密码、令牌、kubeconfig、License、客户数据或未公开部署细节。
- 使用独立域名时，在 Pages 的 **Custom domain** 中添加域名，并在域名服务商处配置 DNS；GitHub 会为支持的域名签发 HTTPS 证书。
