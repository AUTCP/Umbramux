package contract

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var (
	ErrComponentNotInstalled = errors.New("umbramux component not installed")
	ErrContractMismatch      = errors.New("umbramux component contract version mismatch")
)

type RPCRequest struct {
	Action  string          `json:"action"`
	DataDir string          `json:"data_dir,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type RPCResponse struct {
	OK              bool            `json:"ok"`
	Data            json.RawMessage `json:"data,omitempty"`
	Error           string          `json:"error,omitempty"`
	Version         string          `json:"version,omitempty"`
	ContractVersion string          `json:"contract_version,omitempty"`
}

func EncodePayload(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	if raw, ok := v.(json.RawMessage); ok {
		return raw, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encode rpc payload: %w", err)
	}
	return json.RawMessage(b), nil
}

func DecodeData(raw json.RawMessage, dst any) error {
	if dst == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode rpc data: %w", err)
	}
	return nil
}

func WriteRPCJSON(w http.ResponseWriter, status int, data any) {
	if status == 0 {
		status = http.StatusOK
	}
	raw, err := EncodePayload(data)
	if err != nil {
		WriteRPCError(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := RPCResponse{
		OK:              true,
		Data:            raw,
		Version:         Master,
		ContractVersion: ContractVersion,
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func WriteRPCError(w http.ResponseWriter, status int, msg string) {
	if status == 0 {
		status = http.StatusInternalServerError
	}
	resp := RPCResponse{
		OK:              false,
		Error:           msg,
		Version:         Master,
		ContractVersion: ContractVersion,
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func ParseEndpoint(endpoint string) (network, addr string) {
	ep := strings.TrimSpace(endpoint)
	switch {
	case strings.HasPrefix(ep, "tcp://"):
		return "tcp", strings.TrimPrefix(ep, "tcp://")
	case strings.HasPrefix(ep, "http://"):
		return "tcp", strings.TrimPrefix(ep, "http://")
	case strings.HasPrefix(ep, "unix://"):
		return "unix", strings.TrimPrefix(ep, "unix://")
	default:
		return "unix", ep
	}
}

func ListenIPC(endpoint string) (net.Listener, error) {
	network, addr := ParseEndpoint(endpoint)
	if addr == "" {
		return nil, fmt.Errorf("empty IPC endpoint")
	}
	if network == "unix" {
		if err := os.MkdirAll(filepath.Dir(addr), 0o755); err != nil {
			return nil, fmt.Errorf("create socket dir: %w", err)
		}
		if fi, err := os.Stat(addr); err == nil {
			if fi.IsDir() {
				return nil, fmt.Errorf("socket path is a directory: %s", addr)
			}

			if probeConn, dErr := net.DialTimeout("unix", addr, 200*time.Millisecond); dErr == nil {
				_ = probeConn.Close()
				return nil, fmt.Errorf("IPC endpoint %s already in use by active daemon", addr)
			}
			_ = os.Remove(addr)
		}
		ln, err := net.Listen("unix", addr)
		if err != nil {
			return nil, fmt.Errorf("listen unix %s: %w", addr, err)
		}
		if runtime.GOOS != "windows" {
			_ = os.Chmod(addr, 0o600)
		}
		return ln, nil
	}
	ln, err := net.Listen(network, addr)
	if err != nil {
		return nil, fmt.Errorf("listen %s %s: %w", network, addr, err)
	}
	return ln, nil
}

type IPCClient struct {
	mu       sync.RWMutex
	Endpoint string
	Token    string
	HTTP     *http.Client
}

func (c *IPCClient) SetToken(token string) {
	c.mu.Lock()
	c.Token = strings.TrimSpace(token)
	c.mu.Unlock()
}

func (c *IPCClient) GetToken() string {
	c.mu.RLock()
	tok := c.Token
	c.mu.RUnlock()
	return tok
}

func NewIPCClient(endpoint string, timeout time.Duration, token string) *IPCClient {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	network, addr := ParseEndpoint(endpoint)
	dialer := &net.Dialer{Timeout: timeout}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	return &IPCClient{
		Endpoint: endpoint,
		Token:    strings.TrimSpace(token),
		HTTP: &http.Client{
			Transport: tr,
			Timeout:   timeout,
		},
	}
}

func (c *IPCClient) buildURL(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return "http://umbramux-ipc" + path
}

func (c *IPCClient) DoJSON(ctx context.Context, method, path string, reqBody any, dst any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal ipc request: %w", err)
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.buildURL(path), bodyReader)
	if err != nil {
		return err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if tok := c.GetToken(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("ipc %s %s (%s): %w", method, path, c.Endpoint, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read ipc response: %w", err)
	}
	if resp.StatusCode >= 400 {
		var env RPCResponse
		if json.Unmarshal(raw, &env) == nil && env.Error != "" {
			return fmt.Errorf("ipc %s %s failed (%d): %s", method, path, resp.StatusCode, env.Error)
		}
		return fmt.Errorf("ipc %s %s failed (%d): %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if dst != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, dst); err != nil {
			return fmt.Errorf("decode ipc json (%s): %w", path, err)
		}
	}
	return nil
}

func (c *IPCClient) GetJSON(ctx context.Context, path string, dst any) error {
	return c.DoJSON(ctx, http.MethodGet, path, nil, dst)
}

func (c *IPCClient) PostJSON(ctx context.Context, path string, reqBody any, dst any) error {
	return c.DoJSON(ctx, http.MethodPost, path, reqBody, dst)
}

func (c *IPCClient) CallRPC(ctx context.Context, path string, req RPCRequest, dst any) error {
	var env RPCResponse
	if err := c.PostJSON(ctx, path, req, &env); err != nil {
		return err
	}
	if env.ContractVersion != "" && env.ContractVersion != ContractVersion {
		return fmt.Errorf("%w: remote v%s, expected v%s", ErrContractMismatch, env.ContractVersion, ContractVersion)
	}
	if !env.OK {
		if env.Error == "" {
			return fmt.Errorf("ipc rpc %s returned ok=false", req.Action)
		}
		return errors.New(env.Error)
	}
	return DecodeData(env.Data, dst)
}

func InvokeSubprocess(ctx context.Context, binPath string, args []string, req RPCRequest, dst any) error {
	inBytes, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal subprocess rpc request: %w", err)
	}
	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Stdin = bytes.NewReader(inBytes)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	outTrim := bytes.TrimSpace(stdout.Bytes())
	if len(outTrim) == 0 {
		if runErr != nil {
			errMsg := strings.TrimSpace(stderr.String())
			if errMsg != "" {
				return fmt.Errorf("component %s failed: %v (%s)", filepath.Base(binPath), runErr, errMsg)
			}
			return fmt.Errorf("component %s failed: %w", filepath.Base(binPath), runErr)
		}
		return fmt.Errorf("component %s returned empty stdout", filepath.Base(binPath))
	}

	var env RPCResponse
	if uErr := json.Unmarshal(outTrim, &env); uErr != nil {
		if runErr != nil {
			return fmt.Errorf("component %s failed (%v): stdout=%q stderr=%q", filepath.Base(binPath), runErr, string(outTrim), strings.TrimSpace(stderr.String()))
		}
		return fmt.Errorf("parse component %s response: %w", filepath.Base(binPath), uErr)
	}
	if env.ContractVersion != "" && env.ContractVersion != ContractVersion {
		return fmt.Errorf("%w: component %s v%s, expected v%s", ErrContractMismatch, filepath.Base(binPath), env.ContractVersion, ContractVersion)
	}
	if !env.OK {
		if env.Error == "" {
			return fmt.Errorf("component %s action %q failed", filepath.Base(binPath), req.Action)
		}
		return errors.New(env.Error)
	}
	return DecodeData(env.Data, dst)
}

func RunSubprocessHandler(stdin io.Reader, stdout io.Writer, handler func(req RPCRequest) (any, error)) int {
	var req RPCRequest
	if err := json.NewDecoder(stdin).Decode(&req); err != nil {
		_ = json.NewEncoder(stdout).Encode(RPCResponse{
			OK:              false,
			Error:           fmt.Sprintf("decode rpc request: %v", err),
			Version:         Master,
			ContractVersion: ContractVersion,
		})
		return 1
	}
	res, err := handler(req)
	if err != nil {
		_ = json.NewEncoder(stdout).Encode(RPCResponse{
			OK:              false,
			Error:           err.Error(),
			Version:         Master,
			ContractVersion: ContractVersion,
		})
		return 1
	}
	raw, err := EncodePayload(res)
	if err != nil {
		_ = json.NewEncoder(stdout).Encode(RPCResponse{
			OK:              false,
			Error:           err.Error(),
			Version:         Master,
			ContractVersion: ContractVersion,
		})
		return 1
	}
	_ = json.NewEncoder(stdout).Encode(RPCResponse{
		OK:              true,
		Data:            raw,
		Version:         Master,
		ContractVersion: ContractVersion,
	})
	return 0
}
