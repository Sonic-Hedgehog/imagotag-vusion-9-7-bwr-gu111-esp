package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestNativeFrameStaysCurrentAfterQueueDrains(t *testing.T) {
	var queued atomic.Bool
	queued.Store(true)
	raw := make([]byte, 2*planeBytes)
	raw[0] = 0x80
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !queued.Load() {
			http.NotFound(w, r)
			return
		}
		w.Write(raw)
	}))
	t.Cleanup(server.Close)

	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { udp.Close() })
	bridge, err := newUpstreamBridge(server.URL, udp.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	bridge.mirrorFrame = make([]byte, 4*planeBytes)
	bridge.mirrorETag = `"old-upload"`

	request := httptest.NewRequest(http.MethodGet, "/device/frame", nil)
	first := httptest.NewRecorder()
	if err := bridge.deviceFrame(first, request, 0); err != nil {
		t.Fatal(err)
	}
	queued.Store(false)

	after := httptest.NewRecorder()
	if err := bridge.deviceFrame(after, request, 0); err != nil {
		t.Fatal(err)
	}
	if first.Code != http.StatusOK || after.Code != http.StatusOK ||
		first.Header().Get("ETag") == `"old-upload"` ||
		first.Header().Get("ETag") != after.Header().Get("ETag") ||
		!bytes.Equal(first.Body.Bytes(), after.Body.Bytes()) {
		t.Fatal("the current AP frame changed when its queue drained")
	}
}
