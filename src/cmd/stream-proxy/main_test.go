package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"lanops/obs-proxy-bridge/internal/mediamtx"
	"lanops/obs-proxy-bridge/internal/obs"

	"github.com/rs/zerolog"
)

func TestLogSyncErrors_ObsFailsMediaMTXOk(t *testing.T) {
	var buf bytes.Buffer
	l := zerolog.New(&buf)

	// Regression for issue #4: MediaMTX success (nil) + OBS failure must not panic
	// and must log the OBS error's own message.
	logSyncErrors(l, nil, &obs.ClientError{
		Err:     errors.New("obs websocket down"),
		Message: "Error pulling OBS Streams",
	})

	out := buf.String()
	if !strings.Contains(out, "Error pulling OBS Streams") {
		t.Fatalf("expected OBS error message in log, got: %q", out)
	}
	if !strings.Contains(out, "obs websocket down") {
		t.Fatalf("expected underlying OBS error in log, got: %q", out)
	}
}

func TestLogSyncErrors_BothFail(t *testing.T) {
	var buf bytes.Buffer
	l := zerolog.New(&buf)

	logSyncErrors(l,
		&mediamtx.ClientError{Err: errors.New("mtx"), Message: "Error pulling MediaMTX Proxy Streams"},
		&obs.ClientError{Err: errors.New("obs"), Message: "Error pulling OBS Streams"},
	)

	out := buf.String()
	if !strings.Contains(out, "Error pulling MediaMTX Proxy Streams") {
		t.Fatalf("expected MediaMTX message, got: %q", out)
	}
	if !strings.Contains(out, "Error pulling OBS Streams") {
		t.Fatalf("expected OBS message, got: %q", out)
	}
}

func TestLogSyncErrors_BothNil(t *testing.T) {
	var buf bytes.Buffer
	l := zerolog.New(&buf)
	logSyncErrors(l, nil, nil)
	if buf.Len() != 0 {
		t.Fatalf("expected no log output, got: %q", buf.String())
	}
}
