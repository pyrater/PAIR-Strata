// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

const clientFile = "explorer-clients"

type inferenceKey struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Only immutable snapshots are visible to inference. Serialize admin edits,
// never hold a lock across inference or publish an uncommitted revocation.
type clientRegistry struct {
	mu      sync.Mutex
	current atomic.Pointer[clientConfig]
}
type clientConfig struct {
	Keys      []inferenceKey      `json:"keys"`
	Aliases   map[string]string   `json:"aliases"`
	Verifiers map[string][32]byte `json:"verifiers"`
}

func readClients() (*clientConfig, error) {
	path := stateFile(clientFile)
	c := &clientConfig{Keys: []inferenceKey{}, Aliases: map[string]string{}, Verifiers: map[string][32]byte{}}
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return c, nil
	}
	if !privatePath(path, false) {
		return nil, unavailable
	}
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, c) != nil || c.Keys == nil || c.Aliases == nil || c.Verifiers == nil || len(c.Verifiers) != len(c.Keys) {
		return nil, unavailable
	}
	for _, k := range c.Keys {
		if _, ok := c.Verifiers[k.ID]; !ok || k.ID == "" || k.Name == "" {
			return nil, unavailable
		}
	}
	return c, nil
}

func (reg *clientRegistry) load() {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	c, _ := readClients() // Unavailable registry disables named auth, not the core key.
	reg.current.Store(c)
}

func (reg *clientRegistry) authenticate(r *http.Request) inferenceKey {
	c := reg.current.Load()
	if c == nil || len(c.Keys) == 0 {
		return inferenceKey{}
	}
	got := sha256.Sum256([]byte(requestToken(r)))
	for _, k := range c.Keys {
		want := c.Verifiers[k.ID]
		if subtle.ConstantTimeCompare(got[:], want[:]) == 1 {
			return k
		}
	}
	return inferenceKey{}
}

// Require a generated token, not a password. Format checks can reject obvious
// low-diversity input; randomness itself must come from the generator.
func validInferenceToken(s string) bool {
	if len(s) < 32 || len(s) > 256 {
		return false
	}
	var seen [128]bool
	distinct := 0
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b < 33 || b > 126 {
			return false
		}
		if !seen[b] {
			seen[b] = true
			distinct++
		}
	}
	// A repeated block also occurs inside the doubled string, off boundary.
	return distinct >= 12 && !strings.Contains((s + s)[1:2*len(s)-1], s)
}

var clientNamePattern = regexp.MustCompile(`^[\pL\pN][\pL\pN ._@/+\-]{0,63}$`)
var clientToken = regexp.MustCompile(`\S{32,}`)
var clientHash = regexp.MustCompile(`^c-[a-f0-9]{32}$`)

func safeClientName(s string) bool {
	return clientNamePattern.MatchString(s) && !clientToken.MatchString(s) && explorerLabel(s, 128) == s
}

type clientChange struct{ Action, Name, ClientID, ID, Key string }

func (c *clientConfig) change(q clientChange, core string) bool {
	q.Name = strings.TrimSpace(q.Name)
	if q.Name != "" && !safeClientName(q.Name) {
		return false
	}
	switch q.Action {
	case "alias":
		if _, err := netip.ParseAddr(q.ClientID); !clientHash.MatchString(q.ClientID) && (err != nil || strings.Contains(q.ClientID, "%")) {
			return false
		}
		if q.Name == "" {
			delete(c.Aliases, q.ClientID)
		} else {
			if _, exists := c.Aliases[q.ClientID]; !exists && len(c.Aliases) >= 4096 {
				return false
			}
			c.Aliases[q.ClientID] = q.Name
		}
	case "addKey":
		if q.Name == "" || len(c.Keys) >= 256 || !validInferenceToken(q.Key) || sameSecret(q.Key, core) {
			return false
		}
		raw, err := os.ReadFile(adminPath())
		if err != nil || sameSecret(q.Key, strings.TrimSpace(string(raw))) {
			return false
		}
		d, err := loadBrowser()
		if err != nil || len(d.Hash) != 0 && subtle.ConstantTimeCompare(passwordHash(q.Key, d.Salt), d.Hash) == 1 {
			return false
		}
		sum := sha256.Sum256([]byte(q.Key))
		for _, k := range c.Keys {
			if strings.EqualFold(q.Name, k.Name) || c.Verifiers[k.ID] == sum {
				return false
			}
		}
		id := rand.Text()
		c.Keys = append(c.Keys, inferenceKey{id, q.Name})
		c.Verifiers[id] = sum
	case "revokeKey":
		i := slices.IndexFunc(c.Keys, func(k inferenceKey) bool { return k.ID == q.ID })
		if i < 0 {
			return false
		}
		c.Keys = slices.Delete(c.Keys, i, i+1)
		delete(c.Verifiers, q.ID)
	default:
		return false
	}
	return true
}

func explorerClients(w http.ResponseWriter, r *http.Request, core string) {
	var q clientChange
	if r.Method == http.MethodPost {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
			apiError(w, 400, "Invalid client request")
			return
		}
	}
	reg := &explorer.registry
	reg.mu.Lock()
	c, err := readClients()
	if err == nil && r.Method == http.MethodPost {
		if !c.change(q, core) {
			reg.mu.Unlock()
			apiError(w, 400, "Invalid or duplicate client, name or key; use a unique generated token (32–256 printable non-space ASCII characters)")
			return
		}
		var raw []byte
		raw, err = json.Marshal(c)
		if err == nil {
			err = saveJSON(clientFile, raw)
		}
		if err == nil {
			reg.current.Store(c)
		}
	}
	reg.mu.Unlock()
	if err != nil {
		apiError(w, 503, "Client configuration unavailable")
		return
	}
	aliases := make([]map[string]string, 0, len(c.Aliases))
	for id, name := range c.Aliases {
		aliases = append(aliases, map[string]string{"clientId": id, "name": name})
	}
	jsonResponse(w, 200, map[string]any{"aliases": aliases, "keys": c.Keys})
}

// X-Pair-App is a self-reported label, never a principal. There is no
// authenticated human username in the current shared browser session model.
func (rec *explorerRecord) identify(r *http.Request, k inferenceKey, admin bool) {
	// Never turn the supplied credential into a searchable correlation label.
	if rec.Trace != "" || rec.Purpose != "" {
		if token := requestToken(r); token != "" {
			if strings.Contains(rec.Trace, token) {
				rec.Trace = ""
			}
			if strings.Contains(rec.Purpose, token) {
				rec.Purpose = ""
			}
		}
	}
	rec.SourceIP = rec.Client
	rec.KeyName = k.Name
	if app := r.Header.Get("X-Pair-App"); app != "" && safeClientName(app) {
		rec.AppID = app
	}
	rec.ClientID = rec.SourceIP
	if k.ID != "" || rec.AppID != "" || admin || rec.Source != "API" {
		scope := k.ID
		if admin {
			scope = "admin"
		}
		rec.ClientID = "c-" + digest(strings.Join([]string{rec.SourceIP, scope, rec.Source, rec.AppID}, "\x00"))[:32]
	}
	if k.Name != "" {
		rec.Client = k.Name + " · " + rec.SourceIP
	}
	if rec.AppID != "" {
		rec.Client += " · app: " + rec.AppID
	}
}

func (r *explorerRecord) displayClient() string {
	if c := explorer.registry.current.Load(); c != nil {
		if name := c.Aliases[r.ClientID]; name != "" {
			return name
		}
	}
	return r.Client
}
