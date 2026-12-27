//go:build darwin || linux

package memory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

type nativeEmbedder struct {
	mu         sync.Mutex
	bridgePath string
	ortPath    string
	libHandle  uintptr
	sessionPtr uintptr
	loadedDir  string

	fnOpen   func(modelDir, ortPath *byte, intraThreads int32, errBuf *byte, errCap uintptr) uintptr
	fnEncode func(handle uintptr, text *byte, maxTokens int32, outVec *float32, errBuf *byte, errCap uintptr) int32
	fnClose  func(handle uintptr)
}

func newNativeEmbedder() Embedder {
	bridge, ort := locateNativeEmbeddingLibs()
	return &nativeEmbedder{
		bridgePath: bridge,
		ortPath:    ort,
	}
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
	if n.libHandle == 0 {
		lib, err := purego.Dlopen(n.bridgePath, purego.RTLD_LAZY)
		if err != nil {
			return fmt.Errorf("dlopen %s: %w", n.bridgePath, err)
		}
		purego.RegisterLibFunc(&n.fnOpen, lib, "yomitomo_embed_open")
		purego.RegisterLibFunc(&n.fnEncode, lib, "yomitomo_embed_encode")
		purego.RegisterLibFunc(&n.fnClose, lib, "yomitomo_embed_close")
		n.libHandle = lib
	}
	if n.sessionPtr != 0 {
		n.fnClose(n.sessionPtr)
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

	handle := n.fnOpen(&dirC[0], &ortC[0], 4, &errBuf[0], uintptr(len(errBuf)))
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

	rc := n.fnEncode(n.sessionPtr, &txtC[0], int32(maxTokens), &out[0], &errBuf[0], uintptr(len(errBuf)))
	if rc != 0 {
		return nil, fmt.Errorf("encode embedding: %s", cStringToGo(errBuf))
	}
	return out, nil
}

func (n *nativeEmbedder) Close() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sessionPtr != 0 && n.fnClose != nil {
		n.fnClose(n.sessionPtr)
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
	bridgeName := "libyomitomo_embed.dylib"
	ortName := "libonnxruntime.1.24.3.dylib"
	if runtime.GOOS == "linux" {
		bridgeName = "libyomitomo_embed.so"
		ortName = "libonnxruntime.so.1"
	}

	dirs := []string{}
	if resDir, err := mygo.App.Path(mygo.PathResources); err == nil && resDir != "" {
		dirs = append(dirs, resDir, filepath.Join(resDir, "native"))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs,
			exeDir,
			filepath.Join(exeDir, "..", "Resources"),
			filepath.Join(exeDir, "..", "Resources", "native"),
			filepath.Join(exeDir, "..", "Frameworks"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		cur := wd
		for i := 0; i < 6; i++ {
			dirs = append(dirs,
				filepath.Join(cur, "resources", "darwin-arm64"),
				filepath.Join(cur, "native", "yomitomo-embed", "target", "release"),
				filepath.Join(cur, "apps", "desktop", "resources", "darwin-arm64"),
				filepath.Join(cur, "apps", "desktop", "native", "yomitomo-embed", "target", "release"),
				filepath.Join(cur, "node_modules", "onnxruntime-node", "bin", "napi-v6", "darwin", "arm64"),
				filepath.Join(cur, "apps", "desktop", "node_modules", "onnxruntime-node", "bin", "napi-v6", "darwin", "arm64"),
				filepath.Join(cur, "node_modules", ".pnpm", "onnxruntime-node@1.24.3", "node_modules", "onnxruntime-node", "bin", "napi-v6", "darwin", "arm64"),
			)
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}

	for _, d := range dirs {
		if bridgePath == "" {
			if p := filepath.Join(d, bridgeName); fileExists(p) {
				bridgePath = p
			}
		}
		if ortPath == "" {
			if p := filepath.Join(d, ortName); fileExists(p) {
				ortPath = p
			}
		}
	}
	_ = unsafe.Sizeof(uintptr(0))
	return bridgePath, ortPath
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
