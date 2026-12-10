package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Chansovisoth/Bonghos/internal/authorization"
	"github.com/Chansovisoth/Bonghos/internal/operations"
)

type steppedDownload struct {
	ctx   context.Context
	reads chan struct{}
	steps chan string
}

func (body *steppedDownload) Read(p []byte) (int, error) {
	select {
	case body.reads <- struct{}{}:
	case <-body.ctx.Done():
		return 0, body.ctx.Err()
	}
	select {
	case step, open := <-body.steps:
		if !open {
			return 0, io.EOF
		}
		return copy(p, step), nil
	case <-body.ctx.Done():
		return 0, body.ctx.Err()
	}
}

func (body *steppedDownload) Close() error { return nil }

func TestDownloadControlsPauseResumeAndCancel(t *testing.T) {
	env := newTestEnv(t)
	const password = "correct horse battery"
	secret := env.createUser("owner", password, authorization.RoleOwner)
	client := env.newClient()
	client.mustLogin("owner", password, secret)

	for _, cancelPaused := range []bool{false, true} {
		name := "resume"
		if cancelPaused {
			name = "cancel while paused"
		}
		t.Run(name, func(t *testing.T) {
			ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			body := &steppedDownload{ctx: ctx, reads: make(chan struct{}, 3), steps: make(chan string, 2)}
			previous := mojangHTTP
			defer func() { mojangHTTP = previous }()
			mojangHTTP = &http.Client{Transport: officialTestTransport(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, ContentLength: 6, Body: body, Request: req}, nil
			})}
			op, err := env.app.Operations.Create("install-vanilla-java", 0, 0, map[string]string{"display_name": "Download test"})
			if err != nil {
				t.Fatal(err)
			}
			unregister := env.app.Operations.RegisterCancel(op.ID, stop)
			defer unregister()
			file := filepath.Join(t.TempDir(), "server.jar")
			finished := make(chan struct{})
			var downloadErr error
			go func() {
				defer close(finished)
				downloadErr = env.app.downloadOfficial(ctx, op.ID, officialArtifact{
					URL: "https://piston-data.mojang.com/test.jar", Version: "test",
				}, file)
			}()
			defer func() { stop(); <-finished }()
			waitForRead := func() {
				t.Helper()
				select {
				case <-body.reads:
				case <-ctx.Done():
					t.Fatal("download did not read another chunk")
				}
			}
			waitForRead()
			var state operations.Operation
			if status, response := client.do(http.MethodPut, "/api/operations/"+op.ID+"/download", map[string]bool{"paused": true}, &state); status != http.StatusOK || !state.DownloadPaused || !state.CanPause || !state.Cancellable || state.DisplayName != "Download test" {
				t.Fatalf("pause: %d %s", status, response)
			}
			body.steps <- "abc"
			select {
			case <-body.reads:
				t.Fatal("paused download read another chunk")
			case <-time.After(120 * time.Millisecond):
			}
			if info, err := os.Stat(file); err != nil || info.Size() != 0 {
				t.Fatalf("paused chunk reached disk: %v %v", info, err)
			}
			if cancelPaused {
				if status, response := client.do(http.MethodPost, "/api/operations/"+op.ID+"/cancel", nil, nil); status != http.StatusOK {
					t.Fatalf("cancel: %d %s", status, response)
				}
				<-finished
				if !errors.Is(downloadErr, context.Canceled) {
					t.Fatalf("cancel did not wake the paused download: %v", downloadErr)
				}
				return
			}
			state = operations.Operation{}
			if status, response := client.do(http.MethodPut, "/api/operations/"+op.ID+"/download", map[string]bool{"paused": false}, &state); status != http.StatusOK || state.DownloadPaused {
				t.Fatalf("resume: %d %s", status, response)
			}
			waitForRead()
			time.Sleep(550 * time.Millisecond)
			body.steps <- "def"
			waitForRead()
			progress, err := env.app.Operations.Get(op.ID)
			if err != nil || progress.BytesProcessed != 6 || progress.CurrentSpeedBps <= 0 {
				t.Fatalf("download rate was not reported: %+v %v", progress, err)
			}
			close(body.steps)
			<-finished
			if downloadErr != nil {
				t.Fatal(downloadErr)
			}
			if data, err := os.ReadFile(file); err != nil || string(data) != "abcdef" {
				t.Fatalf("resumed file: %q %v", data, err)
			}
		})
	}
}
