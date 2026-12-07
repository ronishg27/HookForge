package http

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestNewServer_InvalidPort(t *testing.T) {
	tests := []struct {
		name string
		port int
	}{
		{name: "zero", port: 0},
		{name: "negative", port: -1},
		{name: "too high", port: 65536},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, err := NewServer(tt.port, gin.New())

			if err == nil {
				t.Fatal("expected an error")
			}
			if server != nil {
				t.Fatal("expected nil server")
			}
		})
	}
}

func TestNewServer_NilRouter(t *testing.T) {
	server, err := NewServer(8080, nil)

	if err == nil {
		t.Fatal("expected an error")
	}
	if server != nil {
		t.Fatal("expected nil server")
	}
}

func TestServer_StartAndShutdown(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve test port: %v", err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("release test port: %v", err)
	}

	router := gin.New()
	router.GET("/health", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	server, err := NewServer(port, router)
	if err != nil {
		t.Fatalf("create server: %v", err)
	}

	startErr := make(chan error, 1)
	go func() {
		startErr <- server.Start()
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/health", port)
	deadline := time.Now().Add(3 * time.Second)

	for {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("unexpected status: %d", resp.StatusCode)
			}
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("server did not become ready: %v", err)
		}

		select {
		case startErr := <-startErr:
			t.Fatalf("server stopped before becoming ready: %v", startErr)
		case <-time.After(20 * time.Millisecond):
		}
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("shutdown server: %v", err)
	}

	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("server returned an error after shutdown: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not stop after shutdown")
	}
}
