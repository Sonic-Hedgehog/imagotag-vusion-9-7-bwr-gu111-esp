package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWiFiTelemetryUsesRealCheckinAndPreservesAPSchedule(t *testing.T) {
	temp := 38.6
	wake := uint8(1)
	bridge := &upstreamBridge{lastCheckin: wifiCheckin{
		TagMAC: demoMAC, At: time.Unix(1800000000, 0), TemperatureC: &temp,
		PollSeconds: 60, WakeReason: &wake, BatteryMV: 2890, RSSI: -67,
	}}
	payload := []byte(`{"tags":[{"mac":"0200000000000097","temperature":0,"isexternal":true,"lastseen":1799999900,"nextcheckin":1800000600,"contentMode":8,"nextupdate":1800004400}]}`)
	want := `{"tags":[{"RSSI":-67,"batteryMv":2890,"contentMode":8,"isexternal":false,"lastseen":1800000000,"mac":"0200000000000097","nextcheckin":1800000060,"nextupdate":1800004400,"temperature":38.6,"wakeupReason":1}]}`
	if got := string(bridge.mergeTagTelemetry(payload)); got != want {
		t.Fatalf("merged telemetry = %s, want %s", got, want)
	}
}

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
