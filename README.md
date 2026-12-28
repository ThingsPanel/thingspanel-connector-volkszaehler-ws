# ThingsPanel Volkszähler WebSocket 只读插件 (TP-819-v2 P065)
面向已启用 Volkszähler middleware 实时 WebSocket push 的**电功率频道**。免费任务；不发送采集指令、写入或控制，也不会将其他频道的值推送至当前设备。不是 HTTP 轮询插件，不读取 HTTP history，也不支持 WAMP 发布/订阅。
## 配置与安装
1. 上游管理员启用 middleware WebSocket /socket（默认端口 8082）；在上游确认目标频道 UUID 和解释器输出为 W。共享广播频道可能含其他用户数据，请在受控隔离网络中使用。
2. 使用 Go 1.22+ 构建：go build -trimpath -o /tmp/volkszaehler-ws . 。使用 docker build -t volkszaehler-ws:local . 构建本地镜像；正式镜像尚未发布。不要直接使用示例目录的占位镜像 ID。
3. 参考 plugin-catalog-entry.example.json，设置实际本地 Linux 镜像 ID/架构；管理员设置 VZ_ALLOWED_CIDRS 精确网关地址 /32（IPv6 /128），签名目录并通过 ThingsPanel 官方 Agent 安装。使用真实平台运行时身份、SDK 注册和独立设备 MQTT 凭据；不得使用模拟 token 投产。服务健康 /health，端口 9001。
4. 在平台服务访问配置中填写 host、port、uuid、transport (ws/wss；上游需真实 TLS，默认 ws)、超时 30s、最短采样间隔 1s；示例见 examples/voucher.json。实际收到该 UUID 后才显示可绑定设备；绑定后由 SDK 查询管理配置并建立独立采集。删除/配置变化或平台身份撤销关闭对应采集。
## 字段
- power_w：W，直接使用已确认是电功率频道的 middleware 解释器输出，保留正负和真零。最新有效 tuple；缺失、非数值、无效时间、其他频道不映射。没有虚构电量/功率方向。
- source_timestamp_ms：上游原始毫秒时间戳，独立于 observed_at（接收 UTC 时间）。不假装平台历史存储时间等于上游时间。
- 状态：在超时或失联时报告离线，指数退避；后续收到有效消息恢复在线。
## 安全及限制
受限 UUID、WebSocket 消息 64KiB、最多检查512条消息，DNS 全地址 allowlist、拒绝链路本地/多播/未指定地址、TLS 默认验证、无业务消息发送、无跨端控制。收到有效样本后按配置间隔重连（非历史完整流采集）；间隔期间更新不保证无遗漏。设备数上限128，发现并发8；目标 channel UUID 不可被外部平台名称空间替换。真机、平台和正式发布均尚未验收。
参见 docs/acceptance.md、licenses/README.md。

## 1.0.1 原版目录兼容性测试候选（非正式发布）

仅测试独立分支，不改变已审批 1.0.0 镜像或正式目录。按原版打包器要求使用 UID/GID 65534:65534，运营方必须显式填写 VZ_ALLOWED_CIDRS 精确批准的设备目标 CIDR，无默认值、拒绝 /0，未配置时不启动托管插件。隔离实验台经官方 API 显式提供 fixture CIDR，非生产默认配置。Go 业务源代码不变。正式目录白名单扩展、签名与平台发布须另行验证。
