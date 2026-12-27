package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const fixtureUUID = "e3e88600-714f-4cdd-8288-02eda412b198"

func allowLoop(t *testing.T) []*net.IPNet {
	t.Helper()
	n, e := parseCIDRs("127.0.0.0/8", true)
	if e != nil {
		t.Fatal(e)
	}
	return n
}
func wsGateway(t *testing.T, fail *atomic.Bool) (string, int, func()) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/socket" {
			http.NotFound(w, r)
			return
		}
		u := websocket.Upgrader{}
		c, e := u.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer c.Close()
		if fail != nil && fail.Load() {
			return
		}
		_ = c.WriteMessage(websocket.TextMessage, []byte(`{"data":{"uuid":"00000000-0000-0000-0000-000000000000","tuples":[[1730000000000,500,1]]}}`))
		_ = c.WriteMessage(websocket.TextMessage, []byte(`{"data":{"uuid":"`+fixtureUUID+`","tuples":[[1730000000000,-125,1],[1730000000001,0,1]]}}`))
	}))
	u, _ := url.Parse(s.URL)
	p, _ := strconv.Atoi(u.Port())
	return u.Hostname(), p, s.Close
}
func TestProtocolCases(t *testing.T) {
	good := `{"data":{"uuid":"` + fixtureUUID + `","tuples":[[123,-125,1],[124,0,1]]}}`
	s, e := parseFrame([]byte(good), fixtureUUID)
	if e != nil || s.values["power_w"] != float64(0) || s.values["source_timestamp_ms"] != int64(124) {
		t.Fatalf("valid latest tuple: %v %v", s, e)
	}
	for _, bad := range []string{"{}", `{"data":{"uuid":"` + fixtureUUID + `","tuples":[[123,null]]}}`, `{"data":{"uuid":"` + fixtureUUID + `","tuples":[[null,0]]}}`, `{"data":{"uuid":"` + fixtureUUID + `","tuples":[[1,1],[1,2]]}}`, `{"data":{"uuid":"` + fixtureUUID + `","tuples":[[1,"0"]]}}`, `{"data":{"uuid":"` + fixtureUUID + `","tuples":[[1,1e999]]}}`, good + "junk", strings.Repeat("x", maxFrame+1)} {
		if _, e := parseFrame([]byte(bad), fixtureUUID); e == nil {
			t.Fatal("accepted invalid tuple")
		}
	}
	if _, e := parseFrame([]byte(good), "00000000-0000-0000-0000-000000000000"); e == nil {
		t.Fatal("unrelated channel")
	}
	if _, e := parseCIDRs("0.0.0.0/0", true); e == nil {
		t.Fatal("unbounded allowlist")
	}
}
func TestActualWebsocket(t *testing.T) {
	host, port, close := wsGateway(t, nil)
	defer close()
	c, e := parseConfig(map[string]any{"host": host, "port": port, "uuid": fixtureUUID})
	if e != nil {
		t.Fatal(e)
	}
	s, e := collect(context.Background(), c, allowLoop(t))
	if e != nil || s.remoteID != fixtureUUID || s.values["power_w"] != float64(0) {
		t.Fatalf("sample: %v %v", s, e)
	}
	if _, e := collect(context.Background(), c, nil); e == nil {
		t.Fatal("unapproved upstream")
	}
}
func TestSDKDiscovery(t *testing.T) {
	host, port, close := wsGateway(t, nil)
	defer close()
	h := newHandler(sdk.ConnectorInfo{}, allowLoop(t))
	defer h.clearBindings()
	v := marshal(map[string]any{"host": host, "port": port, "uuid": fixtureUUID})
	r, e := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: v, Page: 1})
	if e != nil || len(r.List) != 1 {
		t.Fatalf("discovery: %v", e)
	}
	d := r.List[0]
	var pc map[string]string
	if json.Unmarshal([]byte(d.ProtocolConfig), &pc) != nil || pc["remote_id"] != fixtureUUID || pc["device_number"] != d.DeviceNumber || d.DeviceNumber != discoveryNumber(fixtureUUID) {
		t.Fatal("identity mismatch")
	}
	server := httptest.NewServer(sdk.NewServer(sdk.ConnectorInfo{ServiceIdentifier: "volkszaehler-ws", InstanceID: "test"}, h))
	defer server.Close()
	for path, needle := range map[string]string{"/health": "ok", "/api/v1/form/config": "uuid", "/api/v1/plugin/device/list?voucher=" + url.QueryEscape(v) + "&page=1": d.DeviceNumber} {
		resp, e := http.Get(server.URL + path)
		if e != nil {
			t.Fatal(e)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(body), needle) {
			t.Fatalf("SDK path %s", path)
		}
	}
	cmd, e := http.Post(server.URL+"/api/v1/device/command", "application/json", strings.NewReader(`{"device_id":"test","command":{"set":1}}`))
	if e != nil {
		t.Fatal(e)
	}
	defer cmd.Body.Close()
	if cmd.StatusCode < 300 {
		t.Fatal("control accepted")
	}
}
func TestMockLifecycle(t *testing.T) {
	var fail atomic.Bool
	host, port, close := wsGateway(t, &fail)
	defer close()
	cfg := map[string]any{"host": host, "port": port, "uuid": fixtureUUID, "interval_seconds": 1, "timeout_seconds": 1}
	var present atomic.Bool
	present.Store(true)
	var token atomic.Value
	token.Store("token1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer runtime" || r.URL.Path != "/api/v1/plugin/service/access/list" {
			w.WriteHeader(403)
			return
		}
		var devs []map[string]any
		if present.Load() {
			devs = append(devs, map[string]any{"id": "platform-a", "device_number": "svc-namespaced", "voucher": map[string]any{"username": token.Load()}, "protocol_config": map[string]any{"remote_id": fixtureUUID, "device_number": discoveryNumber(fixtureUUID), "host": "169.254.169.254"}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{{"voucher": cfg, "devices": devs}}})
	}))
	defer server.Close()
	info := sdk.ConnectorInfo{ServiceIdentifier: "volkszaehler-ws", RuntimeToken: "runtime", BackendURL: server.URL}
	h := newHandler(info, allowLoop(t))
	defer h.clearBindings()
	events := make(chan string, 30)
	h.sink = func(id, key string, s *sample) error {
		if id != "platform-a" {
			return fmt.Errorf("wrong id")
		}
		events <- fmt.Sprintf("%s:%t", key, s != nil)
		return nil
	}
	client := sdk.NewPlatformClient(info, nil)
	apply := func() {
		t.Helper()
		if e := reconcileOnce(context.Background(), client, h); e != nil {
			t.Fatal(e)
		}
	}
	wait := func(want string) {
		t.Helper()
		deadline := time.After(9 * time.Second)
		for {
			select {
			case got := <-events:
				if got == want {
					return
				}
			case <-deadline:
				t.Fatal("missing", want)
			}
		}
	}
	apply()
	wait("token1:true")
	b, _ := h.snapshot()
	if value(b["platform-a"], "device_number") != discoveryNumber(fixtureUUID) {
		t.Fatal("namespaced identity overrode original")
	}
	fail.Store(true)
	wait("token1:false")
	fail.Store(false)
	wait("token1:true")
	token.Store("token2")
	apply()
	wait("token2:true")
	present.Store(false)
	apply()
	b, _ = h.snapshot()
	if len(b) != 0 {
		t.Fatal("unbind failed")
	}
}
