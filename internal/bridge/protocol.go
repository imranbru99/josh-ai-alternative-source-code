package bridge

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
)

// Version is sent with every request.
const Version = "1.0"

// Sync is what the bridge tells the server.
type Sync struct {
	Rev     string   `json:"rev"`
	Wait    int64    `json:"wait"`
	Push    bool     `json:"push,omitempty"` // only tells something, takes no orders
	States  []Report `json:"states,omitempty"`
	Results []Result `json:"results,omitempty"`
}

// Report is the state of one device. N grows with every report; Age is in seconds, so the clocks need not agree.
type Report struct {
	Device int64 `json:"device"`
	N      int64 `json:"n"`
	On     bool  `json:"on"`
	Level  int64 `json:"level"`
	Age    int64 `json:"age"`
	Gone   bool  `json:"gone,omitempty"`
}

// Result says what became of a command.
type Result struct {
	Command int64  `json:"command"`
	OK      bool   `json:"ok"`
	Note    string `json:"note,omitempty"`
}

// Answer is what the server tells the bridge.
type Answer struct {
	Status   string    `json:"status"` // waiting or active
	Rev      string    `json:"rev,omitempty"`
	Devices  []Device  `json:"devices,omitempty"`
	Commands []Command `json:"commands,omitempty"`
}

// Device is one entry of the list the bridge works with.
type Device struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Conn Conn   `json:"conn"`
}

// Command is one order. Life is in seconds; a command that is older is dropped.
type Command struct {
	ID     int64 `json:"id"`
	Device int64 `json:"device"`
	On     bool  `json:"on"`
	Level  int64 `json:"level"`
	Life   int64 `json:"life"`
}

// Sign makes the signature of a request.
func Sign(key, method, path string, count int64, body []byte) []byte {
	m := hmac.New(sha256.New, []byte(key))
	fmt.Fprintf(m, "%s\n%s\n%d\n%x", method, path, count, sha256.Sum256(body))
	return m.Sum(nil)
}
