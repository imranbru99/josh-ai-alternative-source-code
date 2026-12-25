package bridge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// File is what the bridge keeps on its own disk. Passwords of devices stay here and never reach the server.
type File struct {
	Server     string            `json:"server"`
	ID         int64             `json:"id"`
	Secret     string            `json:"secret"`
	Next       int64             `json:"next"` // the first number that was certainly not used before
	MQTT       string            `json:"mqtt,omitempty"`
	MQTTUser   string            `json:"mqtt_user,omitempty"`
	MQTTPass   string            `json:"mqtt_pass,omitempty"`
	Secrets    map[string]Secret `json:"secrets,omitempty"`
	AllowLocal bool              `json:"allow_local,omitempty"` // for tests: devices on this computer

	path string
	mu   sync.Mutex
	at   int64
}

// Secret is the content of the Authorization header for one device address.
type Secret struct {
	Host  string `json:"host"`
	Value string `json:"value"`
}

// Load reads the file of the bridge.
func Load(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f := &File{path: path}
	if err := json.Unmarshal(b, f); err != nil {
		return nil, errors.New("the file of the bridge is damaged: pair it again")
	}
	f.at = f.Next
	return f, nil
}

// Save writes the file so that a power cut leaves either the old or the new one.
func (f *File) Save() error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	t, err := os.CreateTemp(filepath.Dir(f.path), ".bridge-*") // readable by the owner only
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(t.Name()) }()
	if _, err = t.Write(b); err == nil {
		err = t.Sync()
	}
	if e := t.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(t.Name(), f.path)
}

// Count returns a number that is larger than all before, also after a restart and when the clock of the computer is wrong.
// Numbers are reserved in blocks, so the disk is written once in a thousand times.
func (f *File) Count() (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.at++
	if f.at >= f.Next {
		f.Next = f.at + 1000
		if err := f.Save(); err != nil {
			return 0, err
		}
	}
	return f.at, nil
}
