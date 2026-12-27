# P065 验收记录
- 查重：GitHub ThingsPanel 253 个仓，名称与说明 Volkszähler/VZLogger 无匹配；开放 PR Volkszähler 0；本地无匹配；公开市场可见20条无匹配（不保证未公开审核/私有数据完整）；P001 HTTP GET 无 WebSocket push，P010 是 DSMR 报文，不重复。
- 固定 EVCC 参考源： https://github.com/evcc-io/evcc/blob/458a0261dd771587cf944ce4dc2971eade9f9942/templates/definition/meter/volkszaehler-ws.yaml ，免费任务，默认 8082、/socket、UUID、power W。
- 官方 middleware 事实来源：https://github.com/volkszaehler/volkszaehler.org/blob/843af4138635787c388dfc430ecf5f2a2dfb9430/lib/Server/MiddlewareAdapter.php （广播为 data 内独立 UUID 和变换后的 tuples）及同提交 lib/Server/WsClientAdapter.php （接收消息会关闭连接）、test/PushServerTest.php （timestamp,value,count）。独立实现，不复制/链接 GPL 代码；EVCC MIT 参考许可和 SDK 及依赖许可随附。
- 协议模拟：真实 WebSocket /socket、不同频道过滤、带有效时间戳的零值和负值、缺失和非法 JSON/超大消息拒绝、allowlist 拒绝。
- SDK：真实 HTTP health/form/discovery，保持原始发现 device_number 和独立 remote_id，拒绝控制。
- 模拟平台：认证 ServiceAccessList、区分平台 namespace ID、独立设备 MQTT token，失联恢复、token 轮换、解绑关闭 worker。
- 本机独立 Mosquitto MQTT wire：收到实际 power_w=0、source_timestamp_ms 和设备 online；不等于真正租户授权与历史入库。
- 代码及模拟验收以本次测试输出为准；真实 ThingsPanel 平台签名安装/绑定/当前历史/在线/解绑尚未验收；真机未运行；市场、镜像正式发布未做。
