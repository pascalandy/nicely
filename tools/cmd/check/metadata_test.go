package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func metadataGo(t *testing.T, root, mode string) string {
	t.Helper()
	bin, events := t.TempDir(), t.TempDir()
	program := `#!/bin/sh
set -eu
case "$PWD" in
  "$NCLY_METADATA_ROOT") slot=0 ;;
  "$NCLY_METADATA_ROOT/tools") slot=1 ;;
  "$NCLY_METADATA_ROOT/testdata/providers/standalone") slot=2 ;;
  "$NCLY_METADATA_ROOT/testdata/providers/standalone-named") slot=3 ;;
  *) exit 91 ;;
esac
printf '%s\n' "$$" > "$NCLY_METADATA_EVENTS/$slot"
if [ "$NCLY_METADATA_MODE" = cancel ]; then exec sleep 30; fi
case "$slot" in 0) sleep .12 ;; 1) sleep .08 ;; 2) sleep .04 ;; esac
if [ "$NCLY_METADATA_MODE" = failure ]; then
  case "$slot" in 1) exit 19 ;; 2) exit 23 ;; esac
fi
dir="$PWD"
if [ "$slot" = 1 ]; then dir="$PWD/cmd/probe"; fi
printf '{"Dir":"%s","ImportPath":"example.com/metadata/module%s","Imports":["a"],"TestImports":["b"],"XTestImports":["c"],"GoFiles":["a.go"],"CgoFiles":["b.go"],"TestGoFiles":["c.go"],"XTestGoFiles":["d.go"]}\n' "$dir" "$slot"
`
	file := filepath.Join(bin, "go")
	if err := os.WriteFile(file, []byte(program), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NCLY_METADATA_ROOT", root)
	t.Setenv("NCLY_METADATA_EVENTS", events)
	t.Setenv("NCLY_METADATA_MODE", mode)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return events
}

func TestMetadataModuleOrder(t *testing.T) {
	root := fixture(t)
	metadataGo(t, root, "order")
	got, err := packages(t.Context(), root)
	if err != nil || len(got) != len(modules()) {
		t.Fatalf("metadata: %+v, %v", got, err)
	}
	for i, m := range modules() {
		p := got[i]
		if p.module != m.dir || p.name != "example.com/metadata/module"+strconv.Itoa(i) {
			t.Fatalf("module %d decoded out of order: %+v", i, p)
		}
		if strings.Join(p.imports, ",") != "a,b,c" || strings.Join(p.files, ",") != "a.go,b.go,c.go,d.go" {
			t.Fatalf("metadata fields lost: %+v", p)
		}
	}
}

func TestMetadataFailureOrder(t *testing.T) {
	root := fixture(t)
	events := metadataGo(t, root, "failure")
	got, err := packages(t.Context(), root)
	if got != nil || err == nil || !strings.Contains(err.Error(), filepath.Join(root, "tools")+": exit status 19") {
		t.Fatalf("parallel failure escaped or error order changed: %+v, %v", got, err)
	}
	for i := range modules() {
		if _, err := os.ReadFile(filepath.Join(events, strconv.Itoa(i))); err != nil {
			t.Fatalf("module %d was not collected: %v", i, err)
		}
	}
}

func TestMetadataPreCanceled(t *testing.T) {
	root := fixture(t)
	events := metadataGo(t, root, "cancel")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := packages(ctx, root)
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled discovery succeeded: %+v, %v", got, err)
	}
	entries, err := os.ReadDir(events)
	if err != nil || len(entries) != 0 {
		t.Fatalf("pre-canceled discovery started children: %v, %v", entries, err)
	}
}

func TestMetadataCancellationReapsChildren(t *testing.T) {
	root := fixture(t)
	events := metadataGo(t, root, "cancel")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := packages(ctx, root)
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		entries, err := os.ReadDir(events)
		if err != nil {
			cancel()
			<-done
			t.Fatal(err)
		}
		if len(entries) == len(modules()) {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			<-done
			t.Fatal("metadata children did not all start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled discovery succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("metadata children did not settle after cancellation")
	}
	for i := range modules() {
		data, err := os.ReadFile(filepath.Join(events, strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			t.Fatalf("metadata child %d still exists: %v", pid, err)
		}
	}
}
