package main

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxProxyResponseBytes = 25 * 1024 * 1024 // 25 MiB

var (
	defaultProxyTransport = &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       15 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	insecureProxyTransport = &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       15 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
	}
)

func closeIdleProxyConnections() {
	defaultProxyTransport.CloseIdleConnections()
	insecureProxyTransport.CloseIdleConnections()
}

// ProxyMultipartPart describes a single multipart/form-data field or file uploaded via Scriptable's Request API.
type ProxyMultipartPart struct {
	Name        string `json:"name"`
	Value       string `json:"value,omitempty"`
	Filename    string `json:"filename,omitempty"`
	DataBase64  string `json:"dataBase64,omitempty"`
	ContentType string `json:"contentType,omitempty"`
}

// ProxyRequestPayload is sent by Scriptable's Request runtime to Go's HTTP proxy.
type ProxyRequestPayload struct {
	URL             string               `json:"url"`
	Method          string               `json:"method"`
	Headers         map[string]string    `json:"headers"`
	Body            string               `json:"body"`
	BodyBase64      string               `json:"bodyBase64"`
	Multipart       []ProxyMultipartPart `json:"multipart,omitempty"`
	TimeoutSec      float64              `json:"timeoutSec"`
	AllowInsecure   bool                 `json:"allowInsecure"`
	FollowRedirects *bool                `json:"followRedirects,omitempty"`
}

// ProxyResponsePayload is returned to Scriptable's Request runtime.
type ProxyResponsePayload struct {
	OK         bool              `json:"ok"`
	StatusCode int               `json:"statusCode"`
	URL        string            `json:"url"`
	MimeType   string            `json:"mimeType"`
	Headers    map[string]string `json:"headers"`
	BodyBase64 string            `json:"bodyBase64"`
	Error      string            `json:"error,omitempty"`
}

func executeProxyRequest(p ProxyRequestPayload) ProxyResponsePayload {
	rawURL := strings.TrimSpace(p.URL)
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ProxyResponsePayload{OK: false, Error: "invalid URL scheme (only http/https supported)"}
	}

	method := strings.ToUpper(strings.TrimSpace(p.Method))
	if method == "" {
		method = http.MethodGet
	}

	var bodyReader io.Reader
	multipartContentType := ""
	if len(p.Multipart) > 0 {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for _, part := range p.Multipart {
			if part.Filename != "" || part.DataBase64 != "" {
				var raw []byte
				if part.DataBase64 != "" {
					b, err := base64.StdEncoding.DecodeString(part.DataBase64)
					if err != nil {
						return ProxyResponsePayload{OK: false, Error: fmt.Sprintf("invalid base64 multipart field %q: %v", part.Name, err)}
					}
					raw = b
				} else {
					raw = []byte(part.Value)
				}
				fname := part.Filename
				if fname == "" {
					fname = "file"
				}
				var pw io.Writer
				var err error
				if strings.TrimSpace(part.ContentType) != "" {
					hdr := make(textproto.MIMEHeader)
					escName := strings.NewReplacer("\\", "\\\\", `"`, `\"`).Replace(part.Name)
					escFile := strings.NewReplacer("\\", "\\\\", `"`, `\"`).Replace(fname)
					hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escName, escFile))
					hdr.Set("Content-Type", strings.TrimSpace(part.ContentType))
					pw, err = mw.CreatePart(hdr)
				} else {
					pw, err = mw.CreateFormFile(part.Name, fname)
				}
				if err != nil {
					return ProxyResponsePayload{OK: false, Error: err.Error()}
				}
				if _, err := pw.Write(raw); err != nil {
					return ProxyResponsePayload{OK: false, Error: err.Error()}
				}
			} else {
				if err := mw.WriteField(part.Name, part.Value); err != nil {
					return ProxyResponsePayload{OK: false, Error: err.Error()}
				}
			}
		}
		if err := mw.Close(); err != nil {
			return ProxyResponsePayload{OK: false, Error: err.Error()}
		}
		multipartContentType = mw.FormDataContentType()
		bodyReader = &buf
	} else if p.BodyBase64 != "" {
		b, err := base64.StdEncoding.DecodeString(p.BodyBase64)
		if err != nil {
			return ProxyResponsePayload{OK: false, Error: fmt.Sprintf("invalid base64 body: %v", err)}
		}
		bodyReader = bytes.NewReader(b)
	} else if p.Body != "" {
		bodyReader = strings.NewReader(p.Body)
	}

	timeout := 30 * time.Second
	if p.TimeoutSec > 0 {
		timeout = time.Duration(p.TimeoutSec * float64(time.Second))
		if timeout < time.Second {
			timeout = time.Second
		}
		if timeout > 120*time.Second {
			timeout = 120 * time.Second
		}
	}

	transport := defaultProxyTransport
	if p.AllowInsecure {
		transport = insecureProxyTransport
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
	if p.FollowRedirects != nil && !*p.FollowRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	req, err := http.NewRequest(method, rawURL, bodyReader)
	if err != nil {
		return ProxyResponsePayload{OK: false, Error: err.Error()}
	}
	hasUA := false
	hasCT := false
	for k, v := range p.Headers {
		if strings.EqualFold(k, "User-Agent") {
			hasUA = true
		}
		if strings.EqualFold(k, "Content-Type") {
			hasCT = true
		}
		req.Header.Set(k, v)
	}
	if multipartContentType != "" && !hasCT {
		req.Header.Set("Content-Type", multipartContentType)
	}
	if !hasUA {
		req.Header.Set("User-Agent", "Scripted/"+appVersion+" (Windows; Scriptable-Compatible)")
	}

	resp, err := client.Do(req)
	if err != nil {
		return ProxyResponsePayload{OK: false, Error: err.Error()}
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, maxProxyResponseBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return ProxyResponsePayload{OK: false, Error: err.Error()}
	}
	if len(data) > maxProxyResponseBytes {
		return ProxyResponsePayload{OK: false, Error: "response exceeded 25 MiB limit"}
	}

	hdrs := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		hdrs[k] = strings.Join(vals, ", ")
	}
	mt := resp.Header.Get("Content-Type")
	if parsedMT, _, err := mime.ParseMediaType(mt); err == nil {
		mt = parsedMT
	}

	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return ProxyResponsePayload{
		OK:         true,
		StatusCode: resp.StatusCode,
		URL:        finalURL,
		MimeType:   mt,
		Headers:    hdrs,
		BodyBase64: base64.StdEncoding.EncodeToString(data),
	}
}

// FSRequest represents a synchronous FileManager operation from a Scriptable script.
type FSRequest struct {
	Op      string `json:"op"`
	Path    string `json:"path"`
	DstPath string `json:"dstPath,omitempty"`
	Content string `json:"content,omitempty"` // string or base64 depending on op
	Interm  bool   `json:"interm,omitempty"`
}

// FSResponse is returned for FileManager operations.
type FSResponse struct {
	OK          bool     `json:"ok"`
	Exists      bool     `json:"exists,omitempty"`
	IsDir       bool     `json:"isDir,omitempty"`
	Content     string   `json:"content,omitempty"`
	Entries     []string `json:"entries,omitempty"`
	Size        int64    `json:"size,omitempty"`
	ModTimeUnix int64    `json:"modTimeUnix,omitempty"`
	Error       string   `json:"error,omitempty"`
}

// resolveSandboxedPath maps a virtual Scriptable path (e.g. "/documents/cache.json")
// onto a real path inside rootDir, rejecting any path traversal attempts.
func resolveSandboxedPath(rootDir, vpath string) (string, error) {
	vpath = strings.ReplaceAll(strings.TrimSpace(vpath), "\\", "/")
	if vpath == "" {
		return "", errors.New("empty path")
	}
	cleaned := path.Clean("/" + vpath)
	rel := strings.TrimPrefix(cleaned, "/")
	if rel == "" || rel == "." {
		return filepath.Clean(rootDir), nil
	}
	full := filepath.Clean(filepath.Join(rootDir, filepath.FromSlash(rel)))
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	if absFull != absRoot && !strings.HasPrefix(absFull, absRoot+string(os.PathSeparator)) {
		return "", errors.New("path escapes sandbox")
	}
	return absFull, nil
}

func executeFSOp(rootDir string, req FSRequest) FSResponse {
	target, err := resolveSandboxedPath(rootDir, req.Path)
	if err != nil {
		return FSResponse{OK: false, Error: err.Error()}
	}

	switch req.Op {
	case "fileExists":
		info, err := os.Stat(target)
		if err != nil {
			return FSResponse{OK: true, Exists: false}
		}
		return FSResponse{OK: true, Exists: true, IsDir: info.IsDir()}

	case "isDirectory":
		info, err := os.Stat(target)
		if err != nil {
			return FSResponse{OK: true, IsDir: false}
		}
		return FSResponse{OK: true, IsDir: info.IsDir()}

	case "readString":
		b, err := os.ReadFile(target)
		if err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{OK: true, Content: string(b)}

	case "writeString":
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		if err := os.WriteFile(target, []byte(req.Content), 0o644); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{OK: true}

	case "readBase64":
		b, err := os.ReadFile(target)
		if err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{OK: true, Content: base64.StdEncoding.EncodeToString(b)}

	case "writeBase64":
		b, err := base64.StdEncoding.DecodeString(req.Content)
		if err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		if err := os.WriteFile(target, b, 0o644); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{OK: true}

	case "listContents":
		entries, err := os.ReadDir(target)
		if err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return FSResponse{OK: true, Entries: names}

	case "createDirectory":
		if req.Interm {
			err = os.MkdirAll(target, 0o755)
		} else {
			err = os.Mkdir(target, 0o755)
		}
		if err != nil && !os.IsExist(err) {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{OK: true}

	case "remove":
		if target == filepath.Clean(rootDir) {
			return FSResponse{OK: false, Error: "cannot remove sandbox root"}
		}
		if err := os.RemoveAll(target); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{OK: true}

	case "copy":
		dst, err := resolveSandboxedPath(rootDir, req.DstPath)
		if err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		b, err := os.ReadFile(target)
		if err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{OK: true}

	case "move":
		dst, err := resolveSandboxedPath(rootDir, req.DstPath)
		if err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		if err := os.Rename(target, dst); err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{OK: true}

	case "stat":
		info, err := os.Stat(target)
		if err != nil {
			return FSResponse{OK: false, Error: err.Error()}
		}
		return FSResponse{
			OK:          true,
			Exists:      true,
			IsDir:       info.IsDir(),
			Size:        info.Size(),
			ModTimeUnix: info.ModTime().Unix(),
		}

	default:
		return FSResponse{OK: false, Error: fmt.Sprintf("unknown fs op %q", req.Op)}
	}
}

// KeychainStore provides Scriptable-compatible Keychain persistence with OS encryption.
type KeychainStore struct {
	mu   sync.Mutex
	path string
	data map[string]string // key -> base64(protected bytes)
}

func NewKeychainStore(path string) *KeychainStore {
	ks := &KeychainStore{
		path: path,
		data: make(map[string]string),
	}
	ks.Reload()
	return ks
}

func (k *KeychainStore) Reload() {
	k.mu.Lock()
	defer k.mu.Unlock()
	fresh := make(map[string]string)
	if b, err := os.ReadFile(k.path); err == nil {
		_ = json.Unmarshal(b, &fresh)
	}
	k.data = fresh
}

func (k *KeychainStore) Contains(key string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	_, ok := k.data[key]
	return ok
}

func (k *KeychainStore) Get(key string) (string, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	enc, ok := k.data[key]
	if !ok {
		return "", false
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", false
	}
	plain, err := unprotectSecret(raw)
	if err != nil {
		return "", false
	}
	return string(plain), true
}

func (k *KeychainStore) Set(key, value string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	enc, err := protectSecret([]byte(value))
	if err != nil {
		return err
	}
	k.data[key] = base64.StdEncoding.EncodeToString(enc)
	return writeJSONAtomic(k.path, k.data)
}

func (k *KeychainStore) Remove(key string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.data, key)
	return writeJSONAtomic(k.path, k.data)
}

// ListKeys returns all stored Keychain key names sorted alphabetically.
func (k *KeychainStore) ListKeys() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	keys := make([]string, 0, len(k.data))
	for key := range k.data {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
