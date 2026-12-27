//go:build windows

package memory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

type nativeEmbedder struct {
	mu         sync.Mutex
	bridgePath string
	ortPath    string
	dll        *syscall.LazyDLL
	procOpen   *syscall.LazyProc
	procEncode *syscall.LazyProc
	procClose  *syscall.LazyProc
	sessionPtr uintptr
	loadedDir  string
}

func newNativeEmbedder() Embedder {
	bridge, ort := locateNativeEmbeddingLibs()
	return &nativeEmbedder{bridgePath: bridge, ortPath: ort}
}

func (n *nativeEmbedder) Available() bool {
	return n.bridgePath != "" && n.ortPath != ""
}

func (n *nativeEmbedder) ensureLoaded(modelDir string) error {
	if n.sessionPtr != 0 && n.loadedDir == modelDir {
		return nil
	}
	if !n.Available() {
		return fmt.Errorf("native embedding library not bundled")
	}
	if n.dll == nil {
		n.dll = syscall.NewLazyDLL(n.bridgePath)
		n.procOpen = n.dll.NewProc("yomitomo_embed_open")
		n.procEncode = n.dll.NewProc("yomitomo_embed_encode")
		n.procClose = n.dll.NewProc("yomitomo_embed_close")
	}
	if n.sessionPtr != 0 {
		_, _, _ = n.procClose.Call(n.sessionPtr)
		n.sessionPtr = 0
	}
	dirC := append([]byte(modelDir), 0)
	ortC := append([]byte(n.ortPath), 0)
	errBuf := make([]byte, 512)
	var pinner runtime.Pinner
	pinner.Pin(&dirC[0])
	pinner.Pin(&ortC[0])
	pinner.Pin(&errBuf[0])
	defer pinner.Unpin()

	handle, _, _ := n.procOpen.Call(
		uintptr(unsafe.Pointer(&dirC[0])),
		uintptr(unsafe.Pointer(&ortC[0])),
		4,
		uintptr(unsafe.Pointer(&errBuf[0])),
		uintptr(len(errBuf)),
	)
	if handle == 0 {
		return fmt.Errorf("open embedding model: %s", cStringToGo(errBuf))
	}
	n.sessionPtr = handle
	n.loadedDir = modelDir
	return nil
}

func (n *nativeEmbedder) Encode(ctx context.Context, modelDir, text string, maxTokens int) ([]float32, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.ensureLoaded(modelDir); err != nil {
		return nil, err
	}
	txtC := append([]byte(text), 0)
	out := make([]float32, ModelVectorDimension)
	errBuf := make([]byte, 512)
	var pinner runtime.Pinner
	pinner.Pin(&txtC[0])
	pinner.Pin(&out[0])
	pinner.Pin(&errBuf[0])
	defer pinner.Unpin()

	rc, _, _ := n.procEncode.Call(
		n.sessionPtr,
		uintptr(unsafe.Pointer(&txtC[0])),
		uintptr(int32(maxTokens)),
		uintptr(unsafe.Pointer(&out[0])),
		uintptr(unsafe.Pointer(&errBuf[0])),
		uintptr(len(errBuf)),
	)
	if int32(rc) != 0 {
		return nil, fmt.Errorf("encode embedding: %s", cStringToGo(errBuf))
	}
	return out, nil
}

func (n *nativeEmbedder) Close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sessionPtr != 0 && n.procClose != nil {
		_, _, _ = n.procClose.Call(n.sessionPtr)
		n.sessionPtr = 0
		n.loadedDir = ""
	}
}

func cStringToGo(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

func locateNativeEmbeddingLibs() (bridgePath, ortPath string) {
	dirs := []string{}
	if resDir, err := mygo.App.Path(mygo.PathResources); err == nil && resDir != "" {
		dirs = append(dirs, resDir, filepath.Join(resDir, "native"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs, exeDir, filepath.Join(exeDir, "native"))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs,
			filepath.Join(wd, "resources", "windows-amd64"),
			filepath.Join(wd, "native", "yomitomo-embed", "target", "release"),
			filepath.Join(wd, "node_modules", "onnxruntime-node", "bin", "napi-v6", "win32", "x64"),
		)
	}
	for _, d := range dirs {
		if bridgePath == "" {
			if p := filepath.Join(d, "yomitomo_embed.dll"); fileExists(p) {
				bridgePath = p
			}
		}
		if ortPath == "" {
			if p := filepath.Join(d, "onnxruntime.dll"); fileExists(p) {
				ortPath = p
			}
		}
	}
	return bridgePath, ortPath
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
