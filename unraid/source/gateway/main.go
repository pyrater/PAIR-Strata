// SPDX-License-Identifier: Apache-2.0
// PAIR Core: LAN inference gateway and local-only administration for the pinned PAIR broker.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const version = "2.9.3"
const desktopVersion = "2.9.1"
const merge = "774b52fa9a371469594a060c3b8570c3b4ed8e6d"

func env(name, fallback string) string {
	if s := os.Getenv(name); s != "" {
		return s
	}
	return fallback
}
func socketPath() string { return env("PAIR_CONTROL_SOCKET", "/tmp/pair-core/control.sock") }
func keyPath() string    { return filepath.Join(env("PAIR_STATE_DIR", "/data"), "api-key") }
func loadKey() (string, error) {
	return loadSecret(keyPath(), "pair-")
}
func loadSecret(path, prefix string) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return "", err
		}
		raw := make([]byte, 32)
		if _, err = rand.Read(raw); err != nil {
			return "", err
		}
		k := prefix + base64.RawURLEncoding.EncodeToString(raw)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return "", err
		}
		_, writeErr := fmt.Fprintln(f, k)
		closeErr := f.Close()
		if writeErr != nil {
			return "", writeErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		return k, nil
	}
	if err != nil {
		return "", err
	}
	k := strings.TrimSpace(string(b))
	if len(k) < 32 || strings.ContainsAny(k, " \r\n\t") {
		return "", errors.New("api-key must be a single token of at least 32 characters")
	}
	if err = os.Chmod(path, 0600); err != nil {
		return "", err
	}
	return k, nil
}

type frame struct {
	ID     uint64          `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}
type broker struct {
	cmd     *exec.Cmd
	in      io.WriteCloser
	done    chan struct{}
	seq     atomic.Uint64
	writer  sync.Mutex
	mu      sync.Mutex
	pending map[uint64]chan frame
	invites map[string]json.RawMessage
}

func startBroker() (*broker, error) {
	dir := env("PAIR_BIN_DIR", "/opt/pair/bin")
	engines := "strata"
	if os.Getenv("PAIR_UNIFIED") == "1" {
		engines += ",ollama,lmstudio,llamacpp,vllm,basalt"
	}
	cmd := exec.Command(filepath.Join(dir, "nvpair-ui-broker"), "--proxy-engines", engines, "--log-level", savedLevel())
	cmd.Dir = dir
	if os.Getenv("PAIR_UNIFIED") == "1" {
		cmd.Env = append(os.Environ(), "PAIR_STATE_DIR="+env("PAIR_STATE_DIR", "/data"))
	}
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	b := &broker{cmd: cmd, in: in, done: make(chan struct{}), pending: map[uint64]chan frame{}, invites: map[string]json.RawMessage{}}
	if err = cmd.Start(); err != nil {
		in.Close()
		return nil, err
	}
	go func() {
		// Never log broker frames: responses can contain short-lived pairing PINs.
		scanner := bufio.NewScanner(out)
		scanner.Buffer(make([]byte, 64*1024), 32*1024*1024)
		for scanner.Scan() {
			var f frame
			if json.Unmarshal(scanner.Bytes(), &f) != nil {
				continue
			}
			b.receive(f)
		}
		if e := scanner.Err(); e != nil {
			log.Printf("broker RPC reader failed: %v", e)
			_ = cmd.Process.Kill()
		}
		err := cmd.Wait()
		if err != nil {
			log.Printf("PAIR broker exited: %v", err)
		}
		close(b.done)
	}()
	return b, nil
}
func (b *broker) receive(f frame) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f.ID != 0 {
		if ch := b.pending[f.ID]; ch != nil {
			select {
			case ch <- f:
			default:
			}
		}
		return
	}
	switch f.Method {
	case "cluster:invite-received", "cluster:invite-canceled", "cluster:invite-expired", "cluster:invite-failed", "cluster:invite-declined":
		var inv struct {
			InviteID string `json:"inviteId"`
		}
		if json.Unmarshal(f.Params, &inv) == nil && inv.InviteID != "" {
			if f.Method == "cluster:invite-received" {
				b.invites[inv.InviteID] = append(json.RawMessage(nil), f.Params...)
			} else {
				delete(b.invites, inv.InviteID)
			}
		}
	}
}
func (b *broker) rpc(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := b.seq.Add(1)
	ch := make(chan frame, 1)
	b.mu.Lock()
	b.pending[id] = ch
	b.mu.Unlock()
	defer func() { b.mu.Lock(); delete(b.pending, id); b.mu.Unlock() }()
	msg := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	b.writer.Lock()
	_, err = b.in.Write(append(data, '\n'))
	b.writer.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-b.done:
		return nil, errors.New("PAIR broker stopped")
	case f := <-ch:
		if len(f.Error) > 0 && string(f.Error) != "null" {
			return nil, fmt.Errorf("PAIR RPC error: %s", f.Error)
		}
		if len(f.Result) == 0 {
			return json.RawMessage("null"), nil
		}
		return f.Result, nil
	}
}
func (b *broker) pendingInvites() []json.RawMessage {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]json.RawMessage, 0, len(b.invites))
	for _, i := range b.invites {
		out = append(out, i)
	}
	return out
}
func (b *broker) finishInvite(id string, result json.RawMessage) {
	var r struct {
		State string `json:"state"`
	}
	if json.Unmarshal(result, &r) == nil && r.State != "" && r.State != "pending" {
		b.mu.Lock()
		delete(b.invites, id)
		b.mu.Unlock()
	}
}
func (b *broker) stop() {
	select {
	case <-b.done:
		return
	default:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	_, _ = b.rpc(ctx, "shutdown", nil)
	cancel()
	_ = b.in.Close()
	select {
	case <-b.done:
	case <-time.After(19 * time.Second):
		_ = b.cmd.Process.Kill()
		<-b.done
	}
}

type coreState struct {
	broker caller
	port   atomic.Int64
}

func (s *coreState) poll(ctx context.Context, b *broker) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		call, cancel := context.WithTimeout(ctx, 3*time.Second)
		result, err := b.rpc(call, "strata-proxy:get-status", nil)
		cancel()
		var p struct {
			Ready bool `json:"ready"`
			Port  int  `json:"port"`
		}
		n := int64(0)
		if err == nil && json.Unmarshal(result, &p) == nil && p.Ready && p.Port >= 1024 && p.Port <= 65535 {
			n = int64(p.Port)
		}
		old := s.port.Swap(n)
		if n != old {
			log.Printf("PAIR Strata facade port: %d (0 = not ready)", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-b.done:
			s.port.Store(0)
			return
		case <-tick.C:
		}
	}
}

func jsonResponse(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
func apiError(w http.ResponseWriter, code int, msg string) {
	jsonResponse(w, code, map[string]any{"error": map[string]string{"message": msg, "type": "pair_core_error"}})
}
func parseNetworks(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(s, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("bad allowed CIDR %q", part)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}
func permitted(addr string, nets []netip.Prefix) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range nets {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
func requestToken(r *http.Request) string {
	token := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		token = strings.TrimPrefix(h, "Bearer ")
	}
	if token == "" {
		token = r.Header.Get("X-Api-Key")
	}
	return token
}

func tokenMatches(r *http.Request, want [32]byte) bool {
	got := sha256.Sum256([]byte(requestToken(r)))
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

var paths = map[string]string{
	"/v1/models": "GET", "/v1/chat/completions": "POST", "/v1/completions": "POST", "/v1/embeddings": "POST", "/v1/responses": "POST", "/v1/messages": "POST",
}

func gateway(s *coreState, key string, nets []netip.Prefix) http.Handler {
	explorer.registry.load()
	want := sha256.Sum256([]byte(key))
	proxy := &httputil.ReverseProxy{
		ModifyResponse: gatewayResponse,
		Rewrite: func(pr *httputil.ProxyRequest) {
			port := pr.In.Context().Value(portContextKey{}).(int64)
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = net.JoinHostPort("127.0.0.1", strconv.FormatInt(port, 10))
			pr.Out.Host = pr.Out.URL.Host
			pr.Out.Header.Del("X-Pair-Target")
			if os.Getenv("PAIR_UNIFIED") == "1" {
				pr.Out.Header.Del("Accept-Encoding")
			}
			if pr.In.Method == "POST" {
				pr.Out.Header.Del("X-Pair-Job")
				if id, ok := pr.In.Context().Value(jobContext{}).(string); ok {
					pr.Out.Header.Set("X-Pair-Job", id[3:])
				}
				pr.Out = pr.Out.WithContext(context.WithValue(pr.Out.Context(), traceKey{}, pr.In.Header.Get("X-Pair-Trace") == "1"))
				pr.Out.Header.Set("X-Pair-Trace", "1")
				pr.Out.Header.Del("Accept-Encoding")
				if d, ok := pr.In.Context().Value(targetKey{}).(destination); ok {
					if d.Engine == "custom" {
						pr.Out.Header = make(http.Header)
						pr.Out.Header.Set("Content-Type", "application/json")
					} else {
						pr.Out.Header.Set("X-Pair-Target", d.Engine+":"+d.Worker)
					}
				}
			}
			// PAIR's local endpoint has no API key. The LAN credentials must not reach workers.
			for _, h := range []string{"Authorization", "X-Api-Key", "X-Pair-App", "Cookie", "Origin", "Referer", "Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "Proxy-Authorization"} {
				pr.Out.Header.Del(h)
			}
		},
		Transport:     &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext, MaxIdleConns: 64, MaxIdleConnsPerHost: 32, IdleConnTimeout: 90 * time.Second, DisableCompression: true},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, e error) {
			apiError(w, http.StatusBadGateway, "PAIR facade unavailable; check core status")
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !permitted(r.RemoteAddr, nets) {
			apiError(w, 403, "client network is not allowed")
			return
		}
		port := s.port.Load()
		if r.URL.Path == "/healthz" && r.Method == "GET" {
			code := 200
			if port == 0 {
				code = 503
			}
			jsonResponse(w, code, map[string]any{"ready": port != 0, "pair_port": port, "version": version})
			return
		}
		var named inferenceKey
		core := tokenMatches(r, want)
		if !core {
			named = explorer.registry.authenticate(r)
		}
		admin := !core && named.ID == ""
		if admin && !((r.URL.Path == "/v1/chat/completions" || r.URL.Path == "/v1/models") && isAdmin(r, key)) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			apiError(w, 401, "valid PAIR Core API key required")
			return
		}
		method, ok := paths[r.URL.Path]
		if !ok || r.URL.RawPath != "" || r.URL.IsAbs() {
			apiError(w, 404, "unsupported inference API route")
			return
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			apiError(w, 405, "method not allowed")
			return
		}
		if r.ContentLength > 32<<20 {
			apiError(w, http.StatusRequestEntityTooLarge, "request body exceeds 32 MiB limit")
			return
		}
		// Long contexts and streamed generation intentionally have no short response timeout.
		var captureRun *capture
		if r.Method == "POST" {
			policy := currentPolicy()
			r = r.WithContext(context.WithValue(r.Context(), loggingKey{}, policy))
			if policy.history() {
				r, captureRun = beginCapture(r)
				captureRun.rec.identify(r, named, admin)
				defer captureRun.finish(r.Context())
				w = &explorerOutput{w, captureRun}
			}
		}
		r, port, ok = catalogRequest(w, r, s, port)
		if !ok {
			return
		}
		if os.Getenv("PAIR_UNIFIED") == "1" && r.Method == "GET" && r.URL.Path == "/v1/models" {
			r = r.WithContext(context.WithValue(r.Context(), discoveredKey{}, discoveredModels(r.Context(), s.broker)))
		}
		if port == 0 {
			if r.Method == "GET" && r.URL.Path == "/v1/models" {
				if rules, err := aliases(); err == nil && (len(rules) > 0 || len(appendDiscovered(r.Context(), nil)) > 0) {
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": appendDiscovered(r.Context(), appendAliases(nil, rules))})
					return
				}
			}
			apiError(w, 503, "PAIR Strata facade not ready")
			return
		}
		target, _ := r.Context().Value(targetKey{}).(destination)
		if !tasksOn() && (target.Engine == "" || target.Engine == "strata" || target.Engine == "auto" || target.Engine == "basalt") && !wakeForRequest(r, s.broker) {
			apiError(w, 503, "Wake-on-LAN failed or no model available after 90 seconds")
			return
		}
		if r.Method == "POST" {
			ctx, finish := trackJob(r.Context())
			jobID := ctx.Value(jobContext{}).(string)
			if requestPolicy(ctx).history() {
				noteRequester(jobID, r.RemoteAddr)
				defer finishRequester(jobID)
			}
			defer finish()
			r = r.WithContext(ctx)
			if captureRun != nil {
				rec := captureRun.rec
				rec.ID = jobID
				rec.Route = target.Engine
				if target.Model != "" {
					rec.Model = explorerLabel(target.Model, 512)
				}
				rec.Target = target.Worker
			}
			if tasksOn() && len(rules()) > 0 && s.broker != nil {
				go wakeQueued(ctx, s.broker)
			}
		}
		r = r.WithContext(context.WithValue(r.Context(), startedKey{}, time.Now()))
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), portContextKey{}, port)))
	})
}

type portContextKey struct{}

type adminRequest struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

func adminHandler(b *broker, s *coreState, bind string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/command" {
			http.NotFound(w, r)
			return
		}
		var req adminRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req); err != nil {
			apiError(w, 400, "invalid command")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		var method string
		var params any
		switch req.Command {
		case "status", "ready":
			jsonResponse(w, 200, map[string]any{"gateway": bind, "ready": s.port.Load() != 0, "pair_port": s.port.Load(), "version": version, "pair_merge": merge})
			return
		case "nodes":
			method = "discovery:get-nodes"
		case "members":
			method = "nodes:get-initial"
		case "targets":
			method = "strata-proxy:nodes/list"
		case "pending":
			jsonResponse(w, 200, b.pendingInvites())
			return
		case "invite":
			if len(req.Args) != 1 {
				apiError(w, 400, "usage: pairctl invite HOST[:PORT]")
				return
			}
			host := req.Args[0]
			port := 14321
			if h, p, e := net.SplitHostPort(host); e == nil {
				host = h
				port, e = strconv.Atoi(p)
				if e != nil || port < 1 || port > 65535 {
					apiError(w, 400, "invalid pairing port")
					return
				}
			}
			// An unbracketed IPv6 literal is accepted; hostnames/IP only, no URL or path.
			if host == "" || strings.ContainsAny(host, "/\\ \r\n\t@") {
				apiError(w, 400, "invalid pairing address")
				return
			}
			method = "cluster:invite-node"
			params = map[string]any{"address": host, "port": port}
		case "invite-status":
			if len(req.Args) != 1 {
				apiError(w, 400, "usage: pairctl invite-status INVITE_ID")
				return
			}
			method = "cluster:invite-status"
			params = map[string]any{"inviteId": req.Args[0]}
		case "accept", "decline":
			if (req.Command == "accept" && len(req.Args) != 2) || (req.Command == "decline" && len(req.Args) != 1) {
				apiError(w, 400, "invite ID and PIN required for accept")
				return
			}
			p := map[string]any{"inviteId": req.Args[0], "accept": req.Command == "accept"}
			if req.Command == "accept" {
				pin := req.Args[1]
				if len(pin) != 6 || strings.Trim(pin, "0123456789") != "" {
					apiError(w, 400, "PIN must be six digits")
					return
				}
				p["pin"] = pin
			}
			params = p
			method = "cluster:respond-to-invite"
		default:
			apiError(w, 400, "unknown command")
			return
		}
		result, err := b.rpc(ctx, method, params)
		if err != nil {
			apiError(w, 502, err.Error())
			return
		}
		if req.Command == "accept" || req.Command == "decline" {
			b.finishInvite(req.Args[0], result)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(result)
	})
}
func unixListener(path string) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	if old, err := os.Lstat(path); err == nil {
		if old.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("control path exists and is not a socket")
		}
		c, e := net.DialTimeout("unix", path, time.Second)
		if e == nil {
			c.Close()
			return nil, errors.New("control socket already active")
		}
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

func run() error {
	syscall.Umask(0077)
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		if dir := os.Getenv(name); dir != "" {
			if err := os.MkdirAll(dir, 0700); err != nil {
				return err
			}
		}
	}
	key, err := loadKey()
	if err != nil {
		return fmt.Errorf("API key: %w", err)
	}
	nets, err := parseNetworks(env("PAIR_ALLOWED_CIDRS", "127.0.0.0/8,192.168.0.0/16,10.0.0.0/8,172.16.0.0/12"))
	if err != nil {
		return err
	}
	bind := env("PAIR_GATEWAY_BIND", "0.0.0.0:17840")
	tlsCert, tlsKey := os.Getenv("PAIR_TLS_CERT"), os.Getenv("PAIR_TLS_KEY")
	if (tlsCert == "") != (tlsKey == "") {
		return errors.New("both PAIR_TLS_CERT and PAIR_TLS_KEY are required")
	}
	lan, err := net.Listen("tcp", bind)
	if err != nil {
		return fmt.Errorf("gateway listen: %w", err)
	}
	defer lan.Close()
	ctl, err := unixListener(socketPath())
	if err != nil {
		return err
	}
	defer ctl.Close()
	b, err := startBroker()
	if err != nil {
		return err
	}
	defer b.stop()
	s := &coreState{broker: b}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	go s.poll(ctx, b)
	loadPerformance()
	if explorerOn() {
		explorer.initPolicy()
		go explorerWriter(ctx)
	}
	go monitor(b)
	go publishRates()
	notifyRates <- struct{}{}
	publicHandler := dashboard(b, s, key, nets, gateway(s, key, nets))
	explorerSetReplay(publicHandler, key)
	public := &http.Server{Handler: publicHandler, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 64 * 1024}
	local := &http.Server{Handler: adminHandler(b, s, bind), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second}
	result := make(chan error, 2)
	go func() {
		if tlsCert != "" {
			result <- public.ServeTLS(lan, tlsCert, tlsKey)
		} else {
			result <- public.Serve(lan)
		}
	}()
	go func() { result <- local.Serve(ctl) }()
	log.Printf("PAIR Core %s listening on %s (Strata gateway with WebUI and pairing)", version, bind)
	var exit error
	select {
	case <-ctx.Done():
	case <-b.done:
		exit = errors.New("PAIR broker exited")
	case exit = <-result:
	}
	cancel()
	s.port.Store(0)
	// Stop accepting clients before shutting down PAIR. Interrupt in-flight requests during container stop.
	_ = public.Close()
	_ = local.Close()
	explorerFlush()
	_ = persistPerformance(true)
	if errors.Is(exit, http.ErrServerClosed) {
		exit = nil
	}
	return exit
}
func ctl(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" {
		fmt.Println("pairctl status | ready | nodes | members | targets | key | admin-key | invite HOST[:PORT] | invite-status ID | pending | accept ID | decline ID")
		return nil
	}
	if args[0] == "admin-key" {
		key, err := loadSecret(adminPath(), "admin-")
		if err == nil {
			fmt.Println(key)
		}
		return err
	}
	if args[0] == "key" {
		b, err := os.ReadFile(keyPath())
		if err != nil {
			return err
		}
		fmt.Print(string(b))
		return nil
	}
	if args[0] == "accept" && len(args) == 2 {
		fmt.Fprint(os.Stderr, "Six-digit PIN: ")
		pin, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && errors.Is(err, io.EOF) == false {
			return err
		}
		args = append(args, strings.TrimSpace(pin))
	}
	b, err := json.Marshal(adminRequest{Command: args[0], Args: args[1:]})
	if err != nil {
		return err
	}
	c := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socketPath())
	}}, Timeout: 50 * time.Second}
	resp, err := c.Post("http://localhost/command", "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return err
	}
	var formatted bytes.Buffer
	if json.Indent(&formatted, body, "", "  ") == nil {
		fmt.Println(formatted.String())
	} else {
		fmt.Println(string(body))
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("command failed (%s)", resp.Status)
	}
	if args[0] == "ready" {
		var status struct {
			Ready bool `json:"ready"`
		}
		if json.Unmarshal(body, &status) != nil || !status.Ready {
			return errors.New("PAIR Strata facade is not ready")
		}
	}
	return nil
}
func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	var err error
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	} else if len(os.Args) == 2 && os.Args[1] == "--check-layout" {
		err = checkLayout()
		if err == nil {
			fmt.Println("Data and UI access OK")
		}
	} else if filepath.Base(os.Args[0]) == "pairctl" {
		err = ctl(os.Args[1:])
	} else if len(os.Args) > 1 && os.Args[1] == "ctl" {
		err = ctl(os.Args[2:])
	} else if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Printf("%s (PAIR merge %s)\n", version, merge)
		return
	} else {
		err = run()
	}
	if err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
