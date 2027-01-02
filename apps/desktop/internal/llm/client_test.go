package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientPreHeaderStallRetryAndFailFast(t *testing.T) {
	t.Run("retries once after header timeout before first token and succeeds", func(t *testing.T) {
		var attempts atomic.Int32
		done := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) == 1 {
				select {
				case <-r.Context().Done():
				case <-done:
				}
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"recovered\"}}]}\n\ndata: [DONE]\n\n")
		}))
		defer srv.Close()
		defer close(done)

		c := NewClientWithOptions(ClientOptions{
			ResponseHeaderTimeout: 80 * time.Millisecond,
			StreamIdleTimeout:     200 * time.Millisecond,
			RetryBackoff:          20 * time.Millisecond,
		})

		t0 := time.Now()
		res, err := c.StreamTurn(t.Context(), Request{
			ProviderType: "openai-chat",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "hi"}},
		}, nil)
		elapsed := time.Since(t0)

		if err != nil {
			t.Fatalf("expected retry to succeed, got err=%v", err)
		}
		if res.Text != "recovered" || attempts.Load() != 2 {
			t.Fatalf("unexpected result: text=%q attempts=%d", res.Text, attempts.Load())
		}
		if elapsed > 600*time.Millisecond {
			t.Fatalf("retry took too long: %v", elapsed)
		}
	})

	t.Run("fails fast on persistent header stall after 1 retry", func(t *testing.T) {
		var attempts atomic.Int32
		done := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			select {
			case <-r.Context().Done():
			case <-done:
			}
		}))
		defer srv.Close()
		defer close(done)

		c := NewClientWithOptions(ClientOptions{
			ResponseHeaderTimeout: 60 * time.Millisecond,
			StreamIdleTimeout:     200 * time.Millisecond,
			RetryBackoff:          15 * time.Millisecond,
		})

		t0 := time.Now()
		_, err := c.StreamTurn(t.Context(), Request{
			ProviderType: "openai-chat",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "hi"}},
		}, nil)
		elapsed := time.Since(t0)

		if err == nil {
			t.Fatal("expected header timeout error")
		}
		if attempts.Load() != 2 {
			t.Fatalf("expected 2 attempts (1 initial + 1 retry), got %d", attempts.Load())
		}
		if elapsed > 500*time.Millisecond {
			t.Fatalf("persistent header stall did not fail fast: %v", elapsed)
		}
	})

	t.Run("retries pre-token abrupt EOF and succeeds", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) == 1 {
				hj, ok := w.(http.Hijacker)
				if !ok {
					t.Error("hijacker unsupported")
					return
				}
				conn, buf, err := hj.Hijack()
				if err != nil {
					return
				}
				_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nTransfer-Encoding: chunked\r\n\r\n")
				_ = buf.Flush()
				_ = conn.Close()
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"after-eof\"}}]}\n\ndata: [DONE]\n\n")
		}))
		defer srv.Close()

		c := NewClientWithOptions(ClientOptions{
			ResponseHeaderTimeout: time.Second,
			StreamIdleTimeout:     time.Second,
			RetryBackoff:          15 * time.Millisecond,
		})
		res, err := c.StreamTurn(t.Context(), Request{
			ProviderType: "openai-chat",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "hi"}},
		}, nil)
		if err != nil || res.Text != "after-eof" || attempts.Load() != 2 {
			t.Fatalf("unexpected pre-token EOF recovery: text=%q attempts=%d err=%v", res.Text, attempts.Load(), err)
		}
	})

	t.Run("does not retry HTTP status errors or after context cancel in backoff", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		c := NewClientWithOptions(ClientOptions{
			ResponseHeaderTimeout: time.Second,
			StreamIdleTimeout:     time.Second,
			RetryBackoff:          10 * time.Millisecond,
		})
		_, err := c.StreamTurn(t.Context(), Request{
			ProviderType: "openai-chat",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "hi"}},
		}, nil)
		if err == nil || !strings.Contains(err.Error(), "HTTP 503") || attempts.Load() != 1 {
			t.Fatalf("expected single 503 failure without retry, got attempts=%d err=%v", attempts.Load(), err)
		}

		// Cancel during backoff on header timeout.
		var cancelAttempts atomic.Int32
		done := make(chan struct{})
		stallSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cancelAttempts.Add(1)
			select {
			case <-r.Context().Done():
			case <-done:
			}
		}))
		defer stallSrv.Close()
		defer close(done)

		c2 := NewClientWithOptions(ClientOptions{
			ResponseHeaderTimeout: 40 * time.Millisecond,
			StreamIdleTimeout:     time.Second,
			RetryBackoff:          500 * time.Millisecond,
		})
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		t0 := time.Now()
		_, err = c2.StreamTurn(ctx, Request{
			ProviderType: "openai-chat",
			BaseURL:      stallSrv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "hi"}},
		}, nil)
		if !errors.Is(err, context.DeadlineExceeded) || cancelAttempts.Load() != 1 || time.Since(t0) < 85*time.Millisecond {
			t.Fatalf("expected cancel during backoff after 1 attempt, got attempts=%d dur=%v err=%v", cancelAttempts.Load(), time.Since(t0), err)
		}
	})
}

func TestClientMidStreamIdleWatchdogAndHealthySlowStreamSurvival(t *testing.T) {
	t.Run("mid-stream stall after 3 tokens triggers idle timeout with zero retries", func(t *testing.T) {
		var attempts atomic.Int32
		done := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			fl, _ := w.(http.Flusher)
			w.Header().Set("Content-Type", "text/event-stream")
			for _, tok := range []string{"one ", "two ", "three"} {
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", tok)
				if fl != nil {
					fl.Flush()
				}
			}
			select {
			case <-r.Context().Done():
			case <-done:
			}
		}))
		defer srv.Close()
		defer close(done)

		c := NewClientWithOptions(ClientOptions{
			ResponseHeaderTimeout: time.Second,
			StreamIdleTimeout:     100 * time.Millisecond,
			RetryBackoff:          10 * time.Millisecond,
		})
		var deltas []string
		t0 := time.Now()
		_, err := c.StreamTurn(t.Context(), Request{
			ProviderType: "openai-chat",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "hi"}},
		}, func(d string) {
			deltas = append(deltas, d)
		})
		elapsed := time.Since(t0)

		if !errors.Is(err, ErrStreamIdleTimeout) {
			t.Fatalf("expected ErrStreamIdleTimeout, got %v", err)
		}
		if attempts.Load() != 1 {
			t.Fatalf("mid-stream stall after tokens must not retry, got attempts=%d", attempts.Load())
		}
		if strings.Join(deltas, "") != "one two three" {
			t.Fatalf("expected 3 emitted tokens before stall, got %q", strings.Join(deltas, ""))
		}
		if elapsed > 500*time.Millisecond {
			t.Fatalf("idle watchdog took too long: %v", elapsed)
		}
	})

	t.Run("healthy slow stream exceeding idle timeout survives to completion", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fl, _ := w.(http.Flusher)
			w.Header().Set("Content-Type", "text/event-stream")
			for i := 0; i < 8; i++ {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(45 * time.Millisecond):
				}
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"t%d \"}}]}\n\n", i)
				if fl != nil {
					fl.Flush()
				}
			}
			fmt.Fprint(w, "data: [DONE]\n\n")
			if fl != nil {
				fl.Flush()
			}
		}))
		defer srv.Close()

		// Total stream duration (~360ms) is 3x the 120ms idle timeout, but each chunk arrives in 45ms.
		c := NewClientWithOptions(ClientOptions{
			ResponseHeaderTimeout: time.Second,
			StreamIdleTimeout:     120 * time.Millisecond,
			RetryBackoff:          10 * time.Millisecond,
		})
		res, err := c.StreamTurn(t.Context(), Request{
			ProviderType: "openai-chat",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "slow"}},
		}, nil)
		if err != nil {
			t.Fatalf("healthy slow stream should survive idle timeout, got err=%v", err)
		}
		if want := "t0 t1 t2 t3 t4 t5 t6 t7 "; res.Text != want {
			t.Fatalf("got %q, want %q", res.Text, want)
		}
	})
}

func TestStreamToolCallBuilderAcrossProviders(t *testing.T) {
	t.Run("openai-chat", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"function\":{\"name\":\"read_\",\"arguments\":\"{\\\"a\\\":\"}}]}}]}\n\n")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"name\":\"article\",\"arguments\":\"123}\"}}]}}]}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		}))
		defer srv.Close()

		res, err := NewClient().StreamTurn(t.Context(), Request{
			ProviderType: "openai-chat",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "tool"}},
		}, nil)
		if err != nil || len(res.ToolCalls) != 1 || res.ToolCalls[0].ID != "c1" || res.ToolCalls[0].Name != "read_article" || res.ToolCalls[0].Arguments != `{"a":123}` {
			t.Fatalf("unexpected openai-chat tool call: %+v err=%v", res.ToolCalls, err)
		}
	})

	t.Run("openai-responses", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"type\":\"response.output_item.added\",\"item\":{\"id\":\"item1\",\"type\":\"function_call\",\"call_id\":\"call1\",\"name\":\"search\",\"arguments\":\"\"}}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"response.function_call_arguments.delta\",\"item_id\":\"item1\",\"delta\":\"{\\\"q\\\":\"}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"response.function_call_arguments.delta\",\"item_id\":\"item1\",\"delta\":\"\\\"go\\\"}\"}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		}))
		defer srv.Close()

		res, err := NewClient().StreamTurn(t.Context(), Request{
			ProviderType: "openai-responses",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "tool"}},
		}, nil)
		if err != nil || len(res.ToolCalls) != 1 || res.ToolCalls[0].ID != "call1" || res.ToolCalls[0].Name != "search" || res.ToolCalls[0].Arguments != `{"q":"go"}` {
			t.Fatalf("unexpected openai-responses tool call: %+v err=%v", res.ToolCalls, err)
		}
	})

	t.Run("anthropic", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"tool_use\",\"id\":\"tu1\",\"name\":\"lookup\"}}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"k\\\":\"}}\n\n")
			fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"true}\"}}\n\n")
		}))
		defer srv.Close()

		res, err := NewClient().StreamTurn(t.Context(), Request{
			ProviderType: "anthropic",
			BaseURL:      srv.URL + "/v1",
			Model:        "m",
			Messages:     []Message{{Role: "user", Content: "tool"}},
		}, nil)
		if err != nil || len(res.ToolCalls) != 1 || res.ToolCalls[0].ID != "tu1" || res.ToolCalls[0].Name != "lookup" || res.ToolCalls[0].Arguments != `{"k":true}` {
			t.Fatalf("unexpected anthropic tool call: %+v err=%v", res.ToolCalls, err)
		}
	})
}
