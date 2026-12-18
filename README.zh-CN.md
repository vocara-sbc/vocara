# Vocara 呼叫中心系统

[English](README.md)

> Vocal + Atelier — 专业语音工作坊

Vocara 提供从号码接入、智能排队、坐席处理到通话管理、实时监控和统计分析的呼叫中心能力。管理端内置 WebRTC 软电话和全局电话条，并提供智能机器人、话术流程、外呼任务与名单管理。系统支持本地开发、单机交付和 Kubernetes 部署；语音机器人通过 FreeSWITCH、media-gateway、voice-runtime、dialog-engine 和 robotctl 完成对话与人工转接。

## 功能概览

### 呼叫中心

- **坐席管理**：维护坐席资料、技能组、分机和状态，支持批量导入导出及启停。
- **组织与技能组**：维护坐席分组、技能组和技能等级。
- **分机管理**：维护分机注册信息、批量导入及坐席绑定。
- **队列管理**：配置队列参数，查看排队、分配和接听情况。
- **ACD 智能排队**：按技能匹配坐席，结合优先级、排队时长和坐席状态分配来电。
- **呼入接待**：按接入号、路由规则和时间安排确定接待目标；首次接待可选择人工队列或话术机器人。
- **呼叫控制**：统一处理呼入、呼出、保持、转接、挂机、录音、监听和耳语。
- **通话记录**：查询呼入呼出记录、播放或导出录音，并查看当日话务概况。
- **实时监控**：通过 WebSocket 推送坐席状态、通话事件和队列变化。
- **线路与报表**：管理线路资源，按坐席、队列和线路查看统计及趋势。
- **多租户与授权**：业务数据按租户隔离，提供离线 License 授权、到期提醒和使用限制。

### 智能机器人

一级菜单为“智能机器人”，包括机器人、话术流程、外呼任务和名单管理。

- **话术流程**：采用自动排列的竖向话术树和右侧节点配置，支持草稿、发布版本和版本记录。
- **节点交互**：配置播报、ASR 意图与关键词分支、兜底、结束和转接节点。
- **全局转人工**：可在可交互节点优先识别全局转人工关键词，也可配置整句 ASR 纠错词。
- **人工队列转接**：转接节点直接选择人工队列；队列只有一个技能组时自动带出，多技能组队列需要明确选择技能组。
- **电话预览**：使用编辑器当前画布发起真实电话，经过 robotctl、FreeSWITCH 和语音运行时，无需先保存或发布。
- **正式呼入**：机器人绑定已发布话术版本，接入号选择机器人后由机器人承担首次接待。
- **外呼任务与名单**：维护外呼任务、客户名单及机器人关联。

## 服务与端口

| 组件 | 端口 | 用途 |
| --- | --- | --- |
| `vocara-admin` | 8080 | 管理 API、机器人与流程管理、预览编排、FS 动态配置 |
| `vocara-agentcenter` | 8081 | 坐席、技能组、分机、签入签出和状态 |
| `vocara-acd` | 8082 | 排队、分配、暂停恢复和队列调度 |
| `vocara-callctrl` | 8083 | FreeSWITCH 呼叫控制、路由、转接和通话事件 |
| `vocara-push` | 8084 | WebSocket 实时事件推送 |
| 管理前端 | 5173（开发） | Vue 3 + Vite 管理端 |
| `robotctl` | 8093 | 机器人 ESL 事件、预览呼叫、媒体启动和转接控制 |
| `media-gateway` | 8095、8094、8099 | 管理 API、WebSocket 与 FreeSWITCH TCP PCM 接入 |
| `voice-runtime` | 8096 | 音频会话、FunASR、Piper、打断和对话驱动 |
| `dialog-engine` | 8097 | 话术图执行、规则匹配和已发布流程加载 |

机器人语音链路使用 FunASR 和 Piper。二者可以部署在 Kubernetes 其他命名空间或外部主机，地址分别由 `VOCARA_PROVIDER_FUNASR_URL` 和 `VOCARA_PROVIDER_PIPER_BASE_URL` 配置。

## 环境依赖

| 依赖 | 版本或要求 | 用途 |
| --- | --- | --- |
| MySQL | 8.0 | 业务数据、流程配置和通话记录 |
| Redis | 7 | 缓存、坐席实时状态、队列和分布式协调 |
| NATS JetStream | 2.10 | 事件消息；未启用时事件总线可按配置使用 Redis |
| FreeSWITCH | 1.10.x | SIP、WebRTC、媒体、拨号计划和 ESL |
| Go | 1.22 | 从源码启动或构建后端及 robot 核心 |
| Node.js / npm | 按管理端工程要求 | 开发或构建 Vue 管理端 |
| FunASR | 可用的 WebSocket 服务 | 机器人语音识别 |
| Piper | 可用的 HTTP 语音合成服务 | 机器人话术播报 |

Kubernetes 清单包含 MySQL、Redis 和 NATS；本地开发需要准备这些基础服务。FreeSWITCH、FunASR、Piper 及网络连通性由部署环境提供。

## 本地开发启动

在工作区根目录执行：

```bat
vocara\run.cmd
```

也可以在 `vocara` 目录执行：

```bat
run.cmd
```

脚本启动五个后端服务、管理前端和四个 robot 语音核心。开发前端使用 HTTPS 和自签名证书，地址为：

```text
https://localhost:5173
```

首次访问需要接受浏览器的证书风险提示。浏览器麦克风和 WebRTC 需要安全上下文，因此不要把开发地址随意改成普通 HTTP。

Git Bash 中可以使用：

```bash
./run.sh dev
./run.sh robot status
./run.sh robot restart
./run.sh robot stop
./run.sh stop
```

`dev` 默认使用各服务的 `config.local.yaml`；需要使用标准本地配置时执行 `./run.sh dev all standard`，或设置 `VOCARA_CONFIG_PROFILE`。只启动 robot 四个语音核心可执行 `./run.sh dev core`；只启动业务服务可执行 `VOCARA_WITH_ROBOT=0 ./run.sh dev services`。

robot 日志位于 `logs/robot/`，统一入口的进程记录位于 `.run/`。`callctrl` 默认在启动前从 `../core/callctrl` 检查并构建，可通过 `VOCARA_REBUILD_CALLCTRL=0` 跳过。

## 数据库初始化

按文件名顺序执行迁移：

```text
db/migrations/001_init_schema.sql
db/migrations/002_robot_integration.sql
```

`001_init_schema.sql` 包含初始化和删表语义，不得在已有业务数据的数据库上重复执行。`002_robot_integration.sql` 包含机器人、流程、外呼任务、名单和接入号关联所需的结构变更；执行前应备份并核对目标库，不要重复执行非幂等的 ALTER 语句。

## 单机交付

交付包 `dist/` 包含五个业务后端二进制、前端构建产物、配置模板、Nginx 运行时和启停脚本；`callctrl` 以预编译二进制随包提供。

### Windows

1. 按现场环境修改 `configs/` 中 MySQL、Redis、NATS、ESL 等地址；
2. 将授权文件放到 `dist/license/vocara.lic`；
3. 双击 `start.cmd`，启动后访问 `http://localhost`；
4. 使用 `stop.cmd` 停止服务。

### Linux

1. 初始化数据库并按顺序执行迁移；
2. 修改 `configs/` 中的基础设施和 FreeSWITCH 地址；
3. 将 `vocara.lic` 放到交付包的 `license/` 目录；
4. 执行 `./start.sh` 启动后端，使用 `./stop.sh` 停止；
5. 将 `web/` 作为站点根目录，并把 `nginx/nginx.conf` 中的站点配置接入系统 Nginx；
6. 通过 Nginx 站点访问管理端。

交付包不包含四个 robot 语音核心及其镜像；需要机器人能力时，还应部署 `../core` 中对应的二进制或容器镜像、FreeSWITCH 媒体模块和语音服务。

## Kubernetes 部署

部署清单位于 `deploy/k8s/`。基础顺序为 namespace、ConfigMap、MySQL/Redis/NATS、业务服务、robot 语音核心、FreeSWITCH、前端和 Ingress：

```bash
cd deploy/k8s
kubectl apply -f namespace.yaml
kubectl apply -f configmap.yaml
kubectl apply -f mysql.yaml
kubectl apply -f redis.yaml
kubectl apply -f nats.yaml

kubectl apply -f vocara-admin.yaml
kubectl apply -f vocara-agentcenter.yaml
kubectl apply -f vocara-acd.yaml
kubectl apply -f vocara-callctrl.yaml
kubectl apply -f vocara-push.yaml

kubectl apply -f robot-configmap.yaml
kubectl apply -f vocara-dialog-engine.yaml
kubectl apply -f vocara-voice-runtime.yaml
kubectl apply -f vocara-media-gateway.yaml
kubectl apply -f vocara-robotctl.yaml

kubectl apply -f freeswitch-sbc.yaml
kubectl apply -f freeswitch-agent.yaml
kubectl apply -f vocara-web.yaml
kubectl apply -f ingress.yaml
```

应用前需要核对镜像仓库、数据库与 Redis、内部接口 token、License、两套 FreeSWITCH ESL、robotctl 的 SBC 地址、media-gateway 公告地址、FunASR/Piper 地址及节点网络。`media-gateway` 清单使用 hostNetwork 和节点选择器，其他 Kubernetes 拓扑需要相应调整。

完整配置、检查命令、扩容和注意事项见 [Kubernetes 部署说明](deploy/k8s/README.md)。

## 文档导航

| 文档 | 内容 |
| --- | --- |
| [English README](README.md) | English overview and distribution guide |
| [产品介绍站](https://vocara-sbc.github.io/vocara/) | GitHub Pages 产品单页，源码位于 `website/` |
| [交付包说明](deploy/README.md) | `dist/` 目录和单机使用方式 |
| [Kubernetes 部署说明](deploy/k8s/README.md) | 集群部署顺序、配置、检查和资源说明 |
| [核心模块中文说明](../core/README.zh-CN.md) | callctrl、robot 语音核心、构建和镜像 |
| [FreeSWITCH 媒体模块](../core/freeswitch/mod_robot_media/README.md) | PCM 模块、镜像构建、加载和验收边界 |
| [项目任务计划](TASK_PLAN.md) | 阶段进度、决策背景、已知问题和待验证事项 |

正式 README、设计文档和部署清单描述当前系统；实施过程、排障记录和阶段事项统一维护在 `TASK_PLAN.md`。
