package memory

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	modelDialTimeout           = 15 * time.Second
	modelTLSHandshakeTimeout   = 15 * time.Second
	modelResponseHeaderTimeout = 30 * time.Second
	modelIdleReadTimeout       = 30 * time.Second
	modelMaxDownloadAttempts   = 3
	modelRetryBaseDelay        = 500 * time.Millisecond
	modelURLBuilder            = modelArtifactURL
	modelURLTrustChecker       = isTrustedModelURL
	modelFullVerifyFn          = verifyModelDirFull
)

//go:embed legal/NOTICE legal/GEMMA_TERMS_OF_USE.txt legal/MODIFICATIONS
var embeddedLegalFS embed.FS

const (
	ModelInternalID             = "reading-memory-embedding-v1"
	ModelManifestSHA256         = "bbba7946e491ad2b88e7111e16f99df370b9aedc39f2a02c37bce299c89870ce"
	ModelDistributionTotalBytes = 218_736_459
	ModelVectorDimension        = 768
	ModelMaxTokens              = 2048
	ModelQueryPrefix            = "task: search result | query: "
	ModelDocumentPrefix         = "title: none | text: "

	modelScopeRevision = "8a5a38f48e040757f2ccca1782d11c4279e0a34b"
	huggingFaceRev     = "5090578d9565bb06545b4552f76e6bc2c93e4a66"
)

type modelFileSpec struct {
	Path      string
	SizeBytes int64
	SHA256    string
}

var artifactFileSpecs = []modelFileSpec{
	{Path: "config.json", SizeBytes: 1765, SHA256: "6e1f06404b7163e0325ed2ea3e6781cde50f4a50b31780a95ad0d30e8404d77b"},
	{Path: "tokenizer.json", SizeBytes: 20323312, SHA256: "4dda02faaf32bc91031dc8c88457ac272b00c1016cc679757d1c441b248b9c47"},
	{Path: "tokenizer_config.json", SizeBytes: 1156830, SHA256: "3ca953eea6c3c9fcda9cf3df22949ff18b216f7c74bd6459230f3f1013953f3a"},
	{Path: "onnx/model_q4.onnx", SizeBytes: 519322, SHA256: "ad1dfee81a70f7944b9b9d1cc6e48075b832881cf33fab2f2b248be78f3f0043"},
	{Path: "onnx/model_q4.onnx_data", SizeBytes: 196725760, SHA256: "599962c3143b040de2dd05e5975be3e9091dd067cacc6a8f7186e3203bab9e02"},
}

var legalFileSpecs = []modelFileSpec{
	{Path: "NOTICE", SizeBytes: 97, SHA256: "66f856d7da72797f528fca46b7c80634ab481f917bfe020960e123d84b19f75f"},
	{Path: "GEMMA_TERMS_OF_USE.txt", SizeBytes: 8950, SHA256: "42bf787a62bff11421e6fc0af964e502eec706d98dde1fda175a86c3256e7762"},
	{Path: "MODIFICATIONS", SizeBytes: 423, SHA256: "2217581188fecd078fecd8dd19d64af276a72b7ef550b25d8e6f0d0051cb90ba"},
}

type ModelStatus struct {
	Status            string  `json:"status"` // checking | not-installed | downloading | available | failed
	InternalID        string  `json:"internalId"`
	DownloadSizeBytes int64   `json:"downloadSizeBytes"`
	DownloadedBytes   int64   `json:"downloadedBytes"`
	Source            *string `json:"source"`
	Directory         string  `json:"directory"`
	Failure           *string `json:"failure"` // integrity | network | storage | timeout | unsupported-platform | null
}

type ModelManager struct {
	modelsRoot string
	finalDir   string
	partialDir string
	supported  bool
	onReady    func()

	mu              sync.Mutex
	status          string
	downloadedBytes int64
	source          *string
	failure         *string
	cancelDownload  context.CancelFunc
}

func NewModelManager(userDataDir string, runtimeSupported bool, onReady func()) *ModelManager {
	root := filepath.Join(userDataDir, "models")
	m := &ModelManager{
		modelsRoot: root,
		finalDir:   filepath.Join(root, ModelInternalID),
		partialDir: filepath.Join(root, "."+ModelInternalID+".partial"),
		supported:  runtimeSupported && isSupportedModelPlatform(),
		onReady:    onReady,
		status:     "checking",
	}
	go m.VerifyInstalled()
	return m
}

func isSupportedModelPlatform() bool {
	return (runtime.GOOS == "darwin" && runtime.GOARCH == "arm64") ||
		(runtime.GOOS == "windows" && runtime.GOARCH == "amd64")
}

func (m *ModelManager) FinalDir() string { return m.finalDir }
func (m *ModelManager) Supported() bool  { return m.supported }

func (m *ModelManager) IsAvailable() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status == "available" && m.supported
}

func (m *ModelManager) Status() ModelStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return ModelStatus{
		Status:            m.status,
		InternalID:        ModelInternalID,
		DownloadSizeBytes: ModelDistributionTotalBytes,
		DownloadedBytes:   m.downloadedBytes,
		Source:            m.source,
		Directory:         m.finalDir,
		Failure:           m.failure,
	}
}

func (m *ModelManager) VerifyInstalled() {
	if !m.supported {
		m.mu.Lock()
		m.status = "not-installed"
		m.downloadedBytes = 0
		m.mu.Unlock()
		return
	}
	if verifyModelDirFast(m.finalDir) {
		m.mu.Lock()
		m.status = "available"
		m.downloadedBytes = ModelDistributionTotalBytes
		m.failure = nil
		m.mu.Unlock()
		if m.onReady != nil {
			m.onReady()
		}
		return
	}
	if verifyModelDirFull(m.finalDir) {
		writeVerifiedStamp(m.finalDir)
		m.mu.Lock()
		m.status = "available"
		m.downloadedBytes = ModelDistributionTotalBytes
		m.failure = nil
		m.mu.Unlock()
		if m.onReady != nil {
			m.onReady()
		}
		return
	}
	m.mu.Lock()
	if m.status == "checking" {
		m.status = "not-installed"
		m.downloadedBytes = sumPartialBytes(m.partialDir)
	}
	m.mu.Unlock()
}

func (m *ModelManager) StartDownload(source string) ModelStatus {
	if source != "huggingface" {
		source = "modelscope"
	}
	m.mu.Lock()
	if !m.supported {
		fail := "unsupported-platform"
		m.status = "failed"
		m.failure = &fail
		m.mu.Unlock()
		return m.Status()
	}
	if m.status == "available" || m.status == "downloading" {
		m.mu.Unlock()
		return m.Status()
	}
	ctx, cancel := context.WithCancel(context.Background())
	srcCopy := source
	m.cancelDownload = cancel
	m.source = &srcCopy
	m.status = "downloading"
	m.failure = nil
	m.downloadedBytes = sumPartialBytes(m.partialDir)
	m.mu.Unlock()

	go m.runDownload(ctx, source)
	return m.Status()
}

func (m *ModelManager) CancelDownload() ModelStatus {
	m.mu.Lock()
	cancel := m.cancelDownload
	m.cancelDownload = nil
	if m.status == "downloading" {
		m.status = "not-installed"
		m.failure = nil
	}
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return m.Status()
}

func (m *ModelManager) Remove() ModelStatus {
	m.CancelDownload()
	_ = os.RemoveAll(m.finalDir)
	_ = os.RemoveAll(m.partialDir)
	m.mu.Lock()
	m.status = "not-installed"
	m.downloadedBytes = 0
	m.failure = nil
	m.source = nil
	m.mu.Unlock()
	return m.Status()
}

func (m *ModelManager) runDownload(ctx context.Context, source string) {
	defer func() {
		m.mu.Lock()
		m.cancelDownload = nil
		m.mu.Unlock()
	}()

	if err := os.MkdirAll(m.partialDir, 0o755); err != nil {
		m.setFailure("storage")
		return
	}

	// Write bundled legal files first and verify SHA-256.
	verified := make(map[string]bool, len(legalFileSpecs)+len(artifactFileSpecs))
	var completedBytes int64
	for _, lf := range legalFileSpecs {
		raw, err := embeddedLegalFS.ReadFile("legal/" + lf.Path)
		if err != nil || int64(len(raw)) != lf.SizeBytes || sha256Hex(raw) != lf.SHA256 {
			m.setFailure("integrity")
			return
		}
		dst := filepath.Join(m.partialDir, filepath.FromSlash(lf.Path))
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			m.setFailure("storage")
			return
		}
		verified[lf.Path] = true
		completedBytes += lf.SizeBytes
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: modelDialTimeout, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   modelTLSHandshakeTimeout,
		ResponseHeaderTimeout: modelResponseHeaderTimeout,
		IdleConnTimeout:       60 * time.Second,
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   0, // ResponseHeaderTimeout + per-read idle stall watchdog bound stalls without capping slow transfers
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if !modelURLTrustChecker(req.URL) {
				return fmt.Errorf("untrusted redirect host: %s", req.URL.Hostname())
			}
			return nil
		},
	}

	for _, spec := range artifactFileSpecs {
		if ctx.Err() != nil {
			return
		}
		dst := filepath.Join(m.partialDir, filepath.FromSlash(spec.Path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			m.setFailure("storage")
			return
		}
		if fileMatchesSpec(dst, spec) {
			verified[spec.Path] = true
			completedBytes += spec.SizeBytes
			m.setDownloaded(completedBytes)
			continue
		}
		failCode := m.downloadFileWithResume(ctx, client, source, spec, dst, completedBytes)
		if ctx.Err() != nil {
			return
		}
		if failCode != "" {
			m.setFailure(failCode)
			return
		}
		verified[spec.Path] = true
		completedBytes += spec.SizeBytes
		m.setDownloaded(completedBytes)
	}

	// Skip the redundant ~208 MiB full disk re-hash when every required file was
	// streaming-verified in this pass and its on-disk size still matches.
	if !allVerifiedInPass(m.partialDir, verified) && !modelFullVerifyFn(m.partialDir) {
		m.setFailure("integrity")
		return
	}
	writeVerifiedStamp(m.partialDir)
	_ = os.RemoveAll(m.finalDir)
	if err := os.Rename(m.partialDir, m.finalDir); err != nil {
		m.setFailure("storage")
		return
	}

	m.mu.Lock()
	m.status = "available"
	m.downloadedBytes = ModelDistributionTotalBytes
	m.failure = nil
	m.mu.Unlock()

	if m.onReady != nil {
		m.onReady()
	}
}

func (m *ModelManager) downloadFileWithResume(ctx context.Context, client *http.Client, source string, spec modelFileSpec, dst string, baseCompleted int64) string {
	maxAttempts := modelMaxDownloadAttempts
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	lastFail := ""
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return ""
		}
		if attempt > 0 && modelRetryBaseDelay > 0 {
			delay := modelRetryBaseDelay * time.Duration(1<<(attempt-1))
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return ""
			}
		}
		failCode, retryable := m.downloadFileAttempt(ctx, client, source, spec, dst, baseCompleted)
		if failCode == "" || ctx.Err() != nil {
			return ""
		}
		lastFail = failCode
		if !retryable {
			return failCode
		}
	}
	return lastFail
}

func (m *ModelManager) downloadFileAttempt(ctx context.Context, client *http.Client, source string, spec modelFileSpec, dst string, baseCompleted int64) (failCode string, retryable bool) {
	var offset int64
	if info, err := os.Lstat(dst); err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() < spec.SizeBytes {
		offset = info.Size()
	}

	reqCtx, reqCancel := context.WithCancel(ctx)
	defer reqCancel()

	rawURL := modelURLBuilder(source, spec.Path)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "network", false
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "Yomitomo")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", false
		}
		if isTimeoutError(err) {
			return "timeout", true
		}
		return "network", true
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		_ = os.Remove(dst)
		return "network", true
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		retry := resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout
		return "network", retry
	}

	resuming := false
	if resp.StatusCode == http.StatusPartialContent && offset > 0 {
		expectedRange := fmt.Sprintf("bytes %d-%d/%d", offset, spec.SizeBytes-1, spec.SizeBytes)
		if strings.TrimSpace(resp.Header.Get("Content-Range")) == expectedRange {
			resuming = true
		}
	}

	var f *os.File
	hasher := sha256.New()
	var written int64
	if resuming {
		existing, err := os.Open(dst)
		if err == nil {
			n, copyErr := io.Copy(hasher, existing)
			existing.Close()
			if copyErr == nil && n == offset {
				f, err = os.OpenFile(dst, os.O_WRONLY|os.O_APPEND, 0o644)
				if err == nil {
					written = offset
				}
			}
		}
	}
	if f == nil {
		hasher.Reset()
		f, err = os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return "storage", false
		}
		written = 0
	}
	fileClosed := false
	closeFile := func() error {
		if fileClosed {
			return nil
		}
		fileClosed = true
		return f.Close()
	}
	defer func() { _ = closeFile() }()

	var stalled atomic.Bool
	var stallTimer *time.Timer
	idleTimeout := modelIdleReadTimeout
	if idleTimeout > 0 {
		stallTimer = time.AfterFunc(idleTimeout, func() {
			stalled.Store(true)
			reqCancel()
		})
		defer stallTimer.Stop()
	}

	buf := make([]byte, 64*1024)
	lastReport := time.Now()
	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if stallTimer != nil {
				stallTimer.Reset(idleTimeout)
			}
			written += int64(n)
			if written > spec.SizeBytes {
				_ = closeFile()
				_ = os.Remove(dst)
				return "integrity", false
			}
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				return "storage", false
			}
			_, _ = hasher.Write(buf[:n])
			if time.Since(lastReport) > 200*time.Millisecond {
				lastReport = time.Now()
				m.setDownloaded(baseCompleted + written)
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			_ = closeFile()
			if ctx.Err() != nil {
				return "", false
			}
			if stalled.Load() || isTimeoutError(rErr) {
				return "timeout", true
			}
			return "network", true
		}
	}
	if err := closeFile(); err != nil {
		return "storage", false
	}
	if written < spec.SizeBytes {
		return "network", true
	}
	if written != spec.SizeBytes || hex.EncodeToString(hasher.Sum(nil)) != spec.SHA256 {
		_ = os.Remove(dst)
		return "integrity", false
	}
	return "", false
}

func isTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func allVerifiedInPass(dir string, verified map[string]bool) bool {
	for _, spec := range allModelSpecs() {
		if !verified[spec.Path] {
			return false
		}
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(spec.Path)))
		if err != nil || !info.Mode().IsRegular() || info.Size() != spec.SizeBytes {
			return false
		}
	}
	return true
}

func (m *ModelManager) setDownloaded(n int64) {
	m.mu.Lock()
	m.downloadedBytes = n
	m.mu.Unlock()
}

func (m *ModelManager) setFailure(code string) {
	m.mu.Lock()
	m.status = "failed"
	m.failure = &code
	m.mu.Unlock()
}

func modelArtifactURL(source, relPath string) string {
	if source == "huggingface" {
		parts := strings.Split(relPath, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		return fmt.Sprintf("https://huggingface.co/onnx-community/embeddinggemma-300m-ONNX/resolve/%s/%s", huggingFaceRev, strings.Join(parts, "/"))
	}
	return fmt.Sprintf("https://modelscope.cn/api/v1/models/onnx-community/embeddinggemma-300m-ONNX/repo?Revision=%s&FilePath=%s", modelScopeRevision, url.QueryEscape(relPath))
}

func isTrustedModelURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, root := range []string{"huggingface.co", "hf.co", "modelscope.cn"} {
		if host == root || strings.HasSuffix(host, "."+root) {
			return true
		}
	}
	return false
}

func allModelSpecs() []modelFileSpec {
	out := make([]modelFileSpec, 0, len(artifactFileSpecs)+len(legalFileSpecs))
	out = append(out, artifactFileSpecs...)
	out = append(out, legalFileSpecs...)
	return out
}

func fileMatchesSpec(diskPath string, spec modelFileSpec) bool {
	info, err := os.Lstat(diskPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() != spec.SizeBytes {
		return false
	}
	f, err := os.Open(diskPath)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == spec.SHA256
}

func verifyModelDirFull(dir string) bool {
	for _, spec := range allModelSpecs() {
		if !fileMatchesSpec(filepath.Join(dir, filepath.FromSlash(spec.Path)), spec) {
			return false
		}
	}
	return true
}

type verifiedStamp struct {
	ManifestSHA256 string  `json:"manifestSha256"`
	Files          [][]any `json:"files"`
}

func verifyModelDirFast(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, ".verified"))
	if err != nil {
		return false
	}
	var st verifiedStamp
	if json.Unmarshal(raw, &st) != nil || st.ManifestSHA256 != ModelManifestSHA256 {
		return false
	}
	specs := allModelSpecs()
	if len(st.Files) != len(specs) {
		return false
	}
	for i, spec := range specs {
		row := st.Files[i]
		if len(row) < 3 {
			return false
		}
		p, _ := row[0].(string)
		sz := int64FromAny(row[1])
		if p != spec.Path || sz != spec.SizeBytes {
			return false
		}
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(spec.Path)))
		if err != nil || !info.Mode().IsRegular() || info.Size() != spec.SizeBytes {
			return false
		}
	}
	return true
}

func writeVerifiedStamp(dir string) {
	specs := allModelSpecs()
	rows := make([][]any, 0, len(specs))
	for _, spec := range specs {
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(spec.Path)))
		if err != nil {
			return
		}
		rows = append(rows, []any{spec.Path, info.Size(), info.ModTime().UnixMilli(), 0})
	}
	b, err := json.Marshal(verifiedStamp{ManifestSHA256: ModelManifestSHA256, Files: rows})
	if err == nil {
		_ = os.WriteFile(filepath.Join(dir, ".verified"), b, 0o644)
	}
}

func sumPartialBytes(dir string) int64 {
	var total int64
	for _, spec := range allModelSpecs() {
		if info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(spec.Path))); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
	}
	return total
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func int64FromAny(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	default:
		return 0
	}
}
