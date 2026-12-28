# ThingsPanel Volkszähler WebSocket 本地电功率监测
面向已启用 Volkszähler middleware 实时 WebSocket push 的**电功率频道**。免费任务；不发送采集指令、写入或控制，也不会将其他频道的值推送至当前设备。不是 HTTP 轮询插件，不读取 HTTP history，也不支持 WAMP 发布/订阅。
## 配置与安装
1. 上游管理员启用 middleware WebSocket /socket（默认端口 8082）；在上游确认目标频道 UUID 和解释器输出为 W。共享广播频道可能含其他用户数据，请在受控隔离网络中使用。
2. 从 ThingsPanel 1.4.10 官方签名目录安装 1.0.1，按实际架构选择 AMD64/ARM64 镜像，以非 root 用户运行（UID:GID 65534:65534）；示例目录的占位镜像 ID 不用于部署。 正式目录绑定配置每 10 秒对账。
3. 管理员必须设置 `VZ_ALLOWED_CIDRS` 精确授权网关地址 /32（IPv6 /128），无默认值，拒绝 /0；平台负责注入正常运行身份及独立设备 MQTT 凭据。
4. 在平台服务访问配置中填写 host、port、uuid、transport (ws/wss；上游需真实 TLS，默认 ws)、超时 30s、最短采样间隔 1s；示例见 examples/voucher.json。实际收到该 UUID 后才显示可绑定设备；绑定后由 SDK 查询管理配置并建立独立采集。删除/配置变化或平台身份撤销关闭对应采集。
## 字段
- power_w：W，直接使用已确认是电功率频道的 middleware 解释器输出，保留正负和真零。最新有效 tuple；缺失、非数值、无效时间、其他频道不映射。没有虚构电量/功率方向。
- source_timestamp_ms：上游原始毫秒时间戳，独立于 observed_at（接收 UTC 时间）。不假装平台历史存储时间等于上游时间。
- 状态：在超时或失联时报告离线，指数退避；后续收到有效消息恢复在线。
## 安全及限制
受限 UUID、WebSocket 消息 64KiB、最多检查512条消息，DNS 全地址 allowlist、拒绝链路本地/多播/未指定地址、TLS 默认验证、无业务消息发送、无跨端控制。收到有效样本后按配置间隔重连（非历史完整流采集）；间隔期间更新不保证无遗漏。设备数上限128，发现并发8；目标 channel UUID 不可被外部平台名称空间替换。现场核对授权 channel UUID、对应协议和实际数据更新行为。
参见 docs/acceptance.md、licenses/README.md。
