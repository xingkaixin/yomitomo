// Package pdfium runs the desktop reader's bundled PDFium in a local
// WebAssembly runtime. Each document has its own heap and no filesystem.
package pdfium

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/emscripten"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

var code = wazero.NewCompilationCache()

func instantiate(ctx context.Context, r wazero.Runtime, data []byte) (api.Module, error) {
	compiled, err := r.CompileModule(ctx, data)
	if err != nil {
		return nil, err
	}
	wasi := r.NewHostModuleBuilder(wasi_snapshot_preview1.ModuleName)
	wasi_snapshot_preview1.NewFunctionExporter().ExportFunctions(wasi)
	// The JS build splits fd_seek's i64 into two i32s. With no filesystem
	// mounted, the only descriptors are non-seekable standard streams.
	wasi.NewFunctionBuilder().WithFunc(func(uint32, uint32, uint32, uint32, uint32) uint32 { return 70 }).Export("fd_seek")
	if _, err = wasi.Instantiate(ctx); err != nil {
		return nil, err
	}
	stubs, err := emscripten.NewFunctionExporterForModule(compiled)
	if err != nil {
		return nil, err
	}
	env := r.NewHostModuleBuilder("env")
	stubs.ExportFunctions(env)
	for _, def := range compiled.ImportedFunctions() {
		mod, name, _ := def.Import()
		if mod != "env" || strings.HasPrefix(name, "invoke_") || name == "_emscripten_throw_longjmp" {
			continue
		}
		var fn api.GoModuleFunc
		switch name {
		case "emscripten_resize_heap":
			fn = func(_ context.Context, m api.Module, stack []uint64) {
				mem := m.Memory()
				pages, _ := mem.Grow(0)
				need := uint32((stack[0] + 65535) >> 16)
				stack[0] = 1
				if need > pages {
					if _, ok := mem.Grow(need - pages); !ok {
						stack[0] = 0
					}
				}
			}
		case "_emscripten_memcpy_js":
			fn = func(_ context.Context, m api.Module, stack []uint64) {
				b, ok := m.Memory().Read(uint32(stack[1]), uint32(stack[2]))
				if !ok || !m.Memory().Write(uint32(stack[0]), b) {
					panic("invalid PDFium memcpy")
				}
			}
		case "emscripten_date_now":
			fn = func(_ context.Context, _ api.Module, stack []uint64) {
				stack[0] = math.Float64bits(float64(time.Now().UnixMilli()))
			}
		case "_abort_js", "__assert_fail":
			fn = func(context.Context, api.Module, []uint64) { panic("PDFium aborted") }
		case "_tzset_js", "_gmtime_js", "_localtime_js":
			fn = func(context.Context, api.Module, []uint64) {}
		default:
			if !strings.HasPrefix(name, "__syscall_") {
				return nil, fmt.Errorf("unknown PDFium import %s", name)
			}
			// PDF bytes are loaded from memory. Report ENOSYS for libc's
			// optional probes instead of providing paths on the host.
			fn = func(_ context.Context, _ api.Module, stack []uint64) { stack[0] = api.EncodeI32(-52) }
		}
		env.NewFunctionBuilder().WithGoModuleFunction(fn, def.ParamTypes(), def.ResultTypes()).Export(name)
	}
	if _, err = env.Instantiate(ctx); err != nil {
		return nil, err
	}
	return r.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithStartFunctions("__wasm_call_ctors"))
}

type calls struct {
	ctx       context.Context
	module    api.Module
	functions map[string]api.Function
	err       error
}

func (c *calls) call(name string, args ...uint64) uint64 {
	if c.err != nil {
		return 0
	}
	fn := c.functions[name]
	if fn == nil {
		fn = c.module.ExportedFunction(name)
		if fn == nil {
			c.err = fmt.Errorf("missing PDFium function %s", name)
			return 0
		}
		c.functions[name] = fn
	}
	results, err := fn.Call(c.ctx, args...)
	if err != nil {
		c.err = fmt.Errorf("%s: %w", name, err)
		return 0
	}
	if len(results) == 0 {
		return 0
	}
	return results[0]
}

func (c *calls) alloc(size int) uint64 {
	ptr := c.call("malloc", uint64(size))
	if ptr == 0 && c.err == nil {
		c.err = fmt.Errorf("could not allocate %d bytes for PDFium", size)
	}
	return ptr
}

func (c *calls) read(ptr uint64, size int) []byte {
	if c.err != nil {
		return nil
	}
	b, ok := c.module.Memory().Read(uint32(ptr), uint32(size))
	if !ok {
		c.err = fmt.Errorf("invalid PDFium buffer of %d bytes", size)
	}
	return b
}
