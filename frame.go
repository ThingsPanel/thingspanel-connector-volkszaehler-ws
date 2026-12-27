package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
)

const maxFrame = 64 * 1024

type sample struct {
	remoteID string
	observed time.Time
	values   map[string]any
}

var uuidPattern = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func validUUID(v string) bool { return uuidPattern.MatchString(v) }
func discoveryNumber(uuid string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(uuid)))
	return "vz-" + hex.EncodeToString(sum[:16])
}
func parseFrame(b []byte, uuid string) (sample, error) {
	var r struct {
		Data struct {
			UUID   string              `json:"uuid"`
			Tuples [][]json.RawMessage `json:"tuples"`
		} `json:"data"`
	}
	invalid := errors.New("invalid or unrelated Volkszähler update")
	if len(b) > maxFrame || !validUUID(uuid) || json.Unmarshal(b, &r) != nil || !strings.EqualFold(r.Data.UUID, uuid) || len(r.Data.Tuples) == 0 || len(r.Data.Tuples) > 1024 {
		return sample{}, invalid
	}
	// The documented push shape is [timestamp milliseconds, power value, optional count].
	// Choose the latest valid tuple; do not invent a timestamp, scale, or unit.
	var ts int64
	var power float64
	for _, tuple := range r.Data.Tuples {
		if len(tuple) < 2 || len(tuple) > 3 {
			return sample{}, invalid
		}
		var t int64
		var p float64
		if string(tuple[0]) == "null" || string(tuple[1]) == "null" || json.Unmarshal(tuple[0], &t) != nil || json.Unmarshal(tuple[1], &p) != nil || t <= 0 || t > 253402300799999 || math.IsNaN(p) || math.IsInf(p, 0) {
			return sample{}, invalid
		}
		if t == ts && p != power {
			return sample{}, invalid
		}
		if t > ts {
			ts = t
			power = p
		}
	}
	return sample{remoteID: strings.ToLower(uuid), observed: time.Now().UTC(), values: map[string]any{"power_w": power, "source_timestamp_ms": ts}}, nil
}
