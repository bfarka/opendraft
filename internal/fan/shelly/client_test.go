package shelly

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/logging"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestClientGen1SetSpeedAndOff(t *testing.T) {
	var gotURLs []string

	c := NewClient(domain.FanDevice{ID: "shellydimmer2-1", IP: "192.168.1.80", Port: 80, Model: "shelly"})
	c.http = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotURLs = append(gotURLs, r.URL.RequestURI())
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(`{"ison":true,"brightness":55}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	if err := c.SetSpeed(context.Background(), 55); err != nil {
		t.Fatalf("SetSpeed(55) failed: %v", err)
	}
	if err := c.Off(context.Background()); err != nil {
		t.Fatalf("Off() failed: %v", err)
	}

	if len(gotURLs) != 2 || gotURLs[0] != "/light/0?turn=on&brightness=55" || gotURLs[1] != "/light/0?turn=off" {
		t.Fatalf("unexpected URLs: %v", gotURLs)
	}
}

func TestClientGen2Fallback(t *testing.T) {
	var gotURLs []string

	c := NewClient(domain.FanDevice{ID: "shellyplusdimmer-1", IP: "192.168.1.81", Port: 80, Model: "shelly"})
	c.http = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotURLs = append(gotURLs, r.URL.RequestURI())
			if r.URL.Path == "/light/0" {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(bytes.NewBufferString(`Not Found`)),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(`{}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	if err := c.SetSpeed(context.Background(), 80); err != nil {
		t.Fatalf("SetSpeed(80) failed: %v", err)
	}
	if len(gotURLs) != 2 || gotURLs[1] != "/rpc/Light.Set?id=0&on=true&brightness=80" {
		t.Fatalf("expected Gen2 RPC fallback, got %v", gotURLs)
	}
}

func TestClientLogsErrorsWithCooldownAndRecovery(t *testing.T) {
	var logBuf bytes.Buffer
	logging.SetOutput(&logBuf, slog.LevelInfo)
	t.Cleanup(func() { logging.SetOutput(nil, slog.LevelInfo) })

	fail := true
	c := NewClient(domain.FanDevice{ID: "shelly-1", Name: "Fan", IP: "192.168.2.129", Port: 80})
	c.http = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if fail {
				return nil, errors.New("connect: no route to host")
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString(`{"ison":false}`)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	if err := c.Off(context.Background()); err == nil {
		t.Fatal("expected error when shelly unreachable")
	}
	if err := c.Off(context.Background()); err == nil {
		t.Fatal("expected second error when shelly unreachable")
	}
	if count := strings.Count(logBuf.String(), "shelly HTTP command failed"); count != 1 {
		t.Fatalf("expected 1 deduplicated error log, got %d: %q", count, logBuf.String())
	}

	fail = false
	if err := c.Off(context.Background()); err != nil {
		t.Fatalf("expected recovery, got %v", err)
	}
	if !strings.Contains(logBuf.String(), "shelly HTTP connection recovered") {
		t.Fatalf("expected recovery log, got %q", logBuf.String())
	}
}
