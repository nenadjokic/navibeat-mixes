// Command enginetest runs a WASM file in wazero's compiler, the engine and
// mode Navidrome runs plugins in, and fails when the program does.
//
// WHY (#504184): Go tests run natively and never see that engine. On arm64
// wazero 1.12.0 compiles some valid code wrongly, and 0.9.35 and 0.9.36 hit
// it in State.Rebucket: "index out of range" for an index that cannot be out
// of range, so no mix was refreshed on an arm64 server outside UTC. The same
// file ran correctly in wazero's interpreter, in Node, and on amd64. So this
// check proves something only on an arm64 machine.
package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

func main() {
	code, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler().WithCloseOnContextDone(true))
	wasi_snapshot_preview1.MustInstantiate(ctx, r)
	cfg := wazero.NewModuleConfig().WithStdout(os.Stdout).WithStderr(os.Stderr)
	if _, err := r.InstantiateWithConfig(ctx, code, cfg); err != nil {
		fmt.Println("engine check FAILED on", runtime.GOARCH+":", err)
		os.Exit(1)
	}
	fmt.Println("engine check ok on", runtime.GOARCH)
	if runtime.GOARCH != "arm64" {
		fmt.Println("note: the fault this looks for shows only on arm64")
	}
}
