package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

type binding struct {
	cfg   map[string]any
	token string
	stop  context.CancelFunc
	done  chan struct{}
}
type handler struct {
	info      sdk.ConnectorInfo
	allow     []*net.IPNet
	ops       sync.Mutex
	mu        sync.RWMutex
	bound     map[string]*binding
	reconcile chan struct{}
	discovery chan struct{}
	// Optional injected sink for offline lifecycle tests, never configured at runtime.
	sink func(string, string, *sample) error
}

func newHandler(info sdk.ConnectorInfo, allow []*net.IPNet) *handler {
	return &handler{info: info, allow: allow, bound: map[string]*binding{}, reconcile: make(chan struct{}, 1), discovery: make(chan struct{}, 8)}
}

func value(m map[string]any, k string) string { s, _ := m[k].(string); return strings.TrimSpace(s) }
func marshal(x any) string                    { b, _ := json.Marshal(x); return string(b) }
func clone(m map[string]any) map[string]any {
	b, _ := json.Marshal(m)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func (h *handler) FormConfig(context.Context) (sdk.FormConfig, error) {
	return sdk.FormConfig{Schema: map[string]any{"type": "object", "title": "Volkszähler WebSocket 只读功率", "required": []string{"host", "uuid"}, "properties": map[string]any{
		"transport":        map[string]any{"type": "string", "enum": []string{"ws", "wss"}, "default": "ws", "title": "WebSocket 传输"},
		"host":             map[string]any{"type": "string", "title": "Middleware 主机名/IP"},
		"port":             map[string]any{"type": "integer", "default": 8082, "minimum": 1, "maximum": 65535},
		"uuid":             map[string]any{"type": "string", "title": "电表频道 UUID"},
		"timeout_seconds":  map[string]any{"type": "integer", "default": 30, "minimum": 1, "maximum": 120},
		"interval_seconds": map[string]any{"type": "integer", "default": 1, "minimum": 1, "maximum": 3600},
	}, "x-order": []string{"transport", "host", "port", "uuid", "timeout_seconds", "interval_seconds"}}}, nil
}
func (h *handler) FormConfigFor(ctx context.Context, req sdk.FormConfigRequest) (sdk.FormConfig, error) {
	if req.FormType == "CFG" {
		return sdk.FormConfig{Schema: map[string]any{"type": "object", "required": []string{"remote_id"}, "properties": map[string]any{"remote_id": map[string]any{"type": "string", "title": "发现的设备标识"}}}}, nil
	}
	return h.FormConfig(ctx)
}
func (h *handler) RawFormDataFor(_ context.Context, req sdk.FormConfigRequest) (any, bool, error) {
	if req.FormType == "VCRT" {
		return map[string]any{}, true, nil
	}
	return nil, false, nil
}
func (h *handler) ListDevices(ctx context.Context, req sdk.DeviceListRequest) (sdk.DeviceListResponse, error) {
	var cfg map[string]any
	if json.Unmarshal([]byte(req.Voucher), &cfg) != nil {
		return sdk.DeviceListResponse{}, errors.New("invalid voucher")
	}
	c, e := parseConfig(cfg)
	if e != nil {
		return sdk.DeviceListResponse{}, e
	}
	select {
	case h.discovery <- struct{}{}:
		defer func() { <-h.discovery }()
	default:
		return sdk.DeviceListResponse{}, errors.New("discovery capacity reached")
	}
	s, e := collect(ctx, c, h.allow)
	if e != nil {
		return sdk.DeviceListResponse{}, e
	}
	list := []sdk.DiscoveredDevice{}
	if req.Page <= 1 {
		list = append(list, sdk.DiscoveredDevice{DeviceName: "Volkszähler Power Channel", DeviceNumber: discoveryNumber(s.remoteID), Description: "Local read-only validated power channel", ProtocolConfig: marshal(map[string]any{"remote_id": s.remoteID, "device_number": discoveryNumber(s.remoteID)})})
	}
	return sdk.DeviceListResponse{Total: 1, List: list}, nil
}

func validDeviceID(id string) bool {
	return id != "" && len(id) <= 128 && !strings.ContainsAny(id, "/+#+\x00\r\n\t")
}
func (h *handler) replace(id, token string, cfg map[string]any) error {
	h.ops.Lock()
	defer h.ops.Unlock()
	return h.replaceLocked(id, token, cfg)
}
func (h *handler) replaceLocked(id, token string, cfg map[string]any) error {
	if !validDeviceID(id) || token == "" {
		return errors.New("invalid platform device ID or missing MQTT credential")
	}
	c, e := parseConfig(cfg)
	if e != nil {
		return e
	}
	remote := strings.ToLower(value(cfg, "remote_id"))
	if remote != c.uuid || !validUUID(remote) {
		return errors.New("bind the configured discovered UUID")
	}
	if number := value(cfg, "device_number"); number != "" && number != discoveryNumber(remote) {
		return errors.New("discovery device number mismatch")
	}
	h.mu.Lock()
	prev := h.bound[id]
	if prev != nil && prev.token == token && sameConfig(prev.cfg, cfg) {
		h.mu.Unlock()
		return nil
	}
	if prev == nil && len(h.bound) >= 128 {
		h.mu.Unlock()
		return errors.New("binding capacity reached")
	}
	delete(h.bound, id)
	h.mu.Unlock()
	if prev != nil {
		prev.stop()
		<-prev.done
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &binding{cfg: clone(cfg), token: token, stop: cancel, done: make(chan struct{})}
	h.mu.Lock()
	h.bound[id] = b
	h.mu.Unlock()
	go h.worker(ctx, id, token, remote, c, b.done)
	return nil
}
func (h *handler) OnDeviceAdd(_ context.Context, req sdk.DeviceAddRequest) error {
	return h.replace(req.DeviceID, req.AccessToken, req.DeviceConfig)
}
func (h *handler) OnConfigUpdate(_ context.Context, req sdk.ConfigUpdateRequest) error {
	h.ops.Lock()
	defer h.ops.Unlock()
	h.mu.RLock()
	b := h.bound[req.DeviceID]
	h.mu.RUnlock()
	if b == nil {
		return errors.New("binding not found")
	}
	return h.replaceLocked(req.DeviceID, b.token, req.DeviceConfig)
}
func (h *handler) OnDeviceDelete(_ context.Context, req sdk.DeviceDeleteRequest) error {
	h.ops.Lock()
	defer h.ops.Unlock()
	h.mu.Lock()
	b := h.bound[req.DeviceID]
	delete(h.bound, req.DeviceID)
	h.mu.Unlock()
	if b != nil {
		b.stop()
		<-b.done
	}
	return nil
}
func (h *handler) OnDisconnect(ctx context.Context, req sdk.DisconnectRequest) error {
	return h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: req.DeviceID})
}
func (h *handler) OnEvent(context.Context, sdk.EventNotification) error {
	select {
	case h.reconcile <- struct{}{}:
	default:
	}
	return nil
}
func (h *handler) snapshot() (map[string]map[string]any, map[string]string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	cfg := map[string]map[string]any{}
	tokens := map[string]string{}
	for id, b := range h.bound {
		cfg[id] = clone(b.cfg)
		tokens[id] = b.token
	}
	return cfg, tokens
}
func (h *handler) clearBindings() {
	h.ops.Lock()
	defer h.ops.Unlock()
	h.mu.Lock()
	prev := h.bound
	h.bound = map[string]*binding{}
	h.mu.Unlock()
	for _, b := range prev {
		b.stop()
	}
	for _, b := range prev {
		<-b.done
	}
}
func (h *handler) worker(ctx context.Context, id, token, remote string, c endpointConfig, done chan struct{}) {
	defer close(done)
	var client mqtt.Client
	defer func() {
		if client != nil {
			client.Disconnect(100)
		}
	}()
	failures := 0
	for {
		if ctx.Err() != nil {
			return
		}
		s, e := collect(ctx, c, h.allow)
		if ctx.Err() != nil {
			return
		}
		if e != nil || s.remoteID != remote {
			failures++
			_ = h.publish(ctx, id, token, nil, &client)
		} else {
			failures = 0
			_ = h.publish(ctx, id, token, &s, &client)
		}
		wait := c.interval
		if failures > 0 {
			n := failures
			if n > 6 {
				n = 6
			}
			b := time.Duration(1<<n) * time.Second
			if b > wait {
				wait = b
			}
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}
func (h *handler) publish(ctx context.Context, id, token string, s *sample, client *mqtt.Client) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if h.sink != nil {
		return h.sink(id, token, s)
	}
	if h.info.MQTTBroker == "" {
		return errors.New("MQTT broker not configured")
	}
	if *client == nil || !(*client).IsConnected() {
		if *client != nil {
			(*client).Disconnect(50)
		}
		sum := sha256.Sum256([]byte(h.info.InstanceID + "\x00" + id))
		opts := mqtt.NewClientOptions().AddBroker(h.info.MQTTBroker).SetClientID("vz-" + hex.EncodeToString(sum[:16])).SetUsername(token).SetConnectTimeout(5 * time.Second).SetAutoReconnect(false)
		next := mqtt.NewClient(opts)
		t := next.Connect()
		if !t.WaitTimeout(6*time.Second) || t.Error() != nil {
			next.Disconnect(50)
			return errors.New("MQTT connection failed")
		}
		*client = next
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	send := func(topic string, payload any) error {
		t := (*client).Publish(topic, 1, false, payload)
		if !t.WaitTimeout(5*time.Second) || t.Error() != nil {
			return errors.New("MQTT publish failed")
		}
		return nil
	}
	if s == nil {
		return send("devices/status/"+id, []byte("0"))
	}
	payload := clone(s.values)
	payload["observed_at"] = s.observed.Format(time.RFC3339Nano)
	if e := send("devices/telemetry", []byte(marshal(payload))); e != nil {
		return e
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return send("devices/status/"+id, []byte("1"))
}
