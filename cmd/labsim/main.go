// Synthetic fixture only. No live equipment.
package main

import (
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"log"
	"net/http"
	"os"
	"time"
)

const uuid = "e3e88600-714f-4cdd-8288-02eda412b198"

func main() {
	path := os.Getenv("P065_LAB_STATE")
	if path == "" {
		log.Fatal("fixture state path required")
	}
	http.HandleFunc("/socket", func(w http.ResponseWriter, r *http.Request) {
		u := websocket.Upgrader{}
		c, e := u.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer c.Close()
		raw, e := os.ReadFile(path)
		if e != nil {
			return
		}
		var f map[string]string
		if json.Unmarshal(raw, &f) != nil {
			return
		}
		var power int
		var ts int64
		switch f["phase"] {
		case "baseline":
			power = -125
			ts = 1730000000000
		case "recovery":
			power = 0
			ts = 1730000001000
		default:
			return
		}
		_ = c.SetWriteDeadline(time.Now().Add(time.Second * 3))
		_ = c.WriteMessage(websocket.TextMessage, []byte(`{"data":{"uuid":"00000000-0000-0000-0000-000000000000","tuples":[[1730000000000,999,1]]}}`))
		_ = c.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf(`{"version":"fixture","data":{"uuid":"%s","tuples":[[%d,%d,1]]}}`, uuid, ts, power)))
	})
	log.Fatal(http.ListenAndServe(":8082", nil))
}
