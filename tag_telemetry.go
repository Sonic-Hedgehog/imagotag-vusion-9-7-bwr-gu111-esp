package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

func (b *upstreamBridge) mergeTagTelemetry(payload []byte) []byte {
	if !bytes.Contains(payload, []byte(`"tags"`)) {
		return payload
	}
	var message map[string]any
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	if err := decoder.Decode(&message); err != nil {
		return payload
	}
	tags, ok := message["tags"].([]any)
	if !ok {
		return payload
	}
	b.mu.Lock()
	sample := b.lastCheckin
	b.mu.Unlock()
	if sample.At.IsZero() {
		return payload
	}
	for _, entry := range tags {
		tag, ok := entry.(map[string]any)
		if !ok || tag["mac"] != sample.TagMAC || tag["contentMode"] == json.Number("255") {
			continue
		}
		if tag["contentMode"] != json.Number("12") {
			// This tag checks in directly to this VAP. The emulated AP sees the bridge as a peer.
			tag["isexternal"] = false
		}
		tag["lastseen"] = sample.At.Unix()
		if sample.PollSeconds > 0 {
			tag["nextcheckin"] = sample.At.Unix() + int64(sample.PollSeconds)
		}
		if sample.TemperatureC != nil {
			tag["temperature"] = *sample.TemperatureC
			tag["chipTemperatureC"] = *sample.TemperatureC
		}
		if sample.WakeReason != nil {
			tag["wakeupReason"] = *sample.WakeReason
		}
		tag["batteryMv"] = sample.BatteryMV
		tag["RSSI"] = sample.RSSI
		updated, err := json.Marshal(message)
		if err == nil {
			return updated
		}
		break
	}
	return payload
}

func (b *upstreamBridge) addTelemetryToTagDB(response *http.Response) error {
	if response.Request.URL.Path != "/get_db" || response.StatusCode != http.StatusOK || response.Request.Method != http.MethodGet {
		return nil
	}
	payload, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		return err
	}
	updated := b.mergeTagTelemetry(payload)
	response.Body = io.NopCloser(bytes.NewReader(updated))
	response.ContentLength = int64(len(updated))
	response.Header.Set("Content-Length", strconv.Itoa(len(updated)))
	if !bytes.Equal(updated, payload) {
		response.Header.Del("ETag")
		response.Header.Del("Last-Modified")
	}
	return nil
}

func (b *upstreamBridge) tagWebSocket(w http.ResponseWriter, r *http.Request) {
	if !websocket.IsWebSocketUpgrade(r) {
		b.proxy.ServeHTTP(w, r)
		return
	}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second, Subprotocols: websocket.Subprotocols(r)}
	headers := http.Header{"Host": {r.Host}}
	for _, name := range []string{"Authorization", "Cookie", "Origin", "User-Agent"} {
		if values := r.Header.Values(name); len(values) > 0 {
			headers[name] = values
		}
	}
	upstreamURL := "ws" + strings.TrimPrefix(b.httpAddress, "http") + r.URL.RequestURI()
	upstream, response, err := dialer.DialContext(r.Context(), upstreamURL, headers)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		http.Error(w, "OpenEPaperLink WebSocket unavailable", http.StatusBadGateway)
		return
	}
	defer upstream.Close()

	upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
	if protocol := upstream.Subprotocol(); protocol != "" {
		upgrader.Subprotocols = []string{protocol}
	}
	client, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer client.Close()
	client.SetReadLimit(maxImage)
	upstream.SetReadLimit(maxImage)
	go func() {
		defer upstream.Close()
		copyWebSocketMessages(upstream, client, nil)
	}()
	copyWebSocketMessages(client, upstream, b.mergeTagTelemetry)
}

func copyWebSocketMessages(dst, src *websocket.Conn, rewriteText func([]byte) []byte) {
	for {
		kind, payload, err := src.ReadMessage()
		if err != nil {
			return
		}
		if kind == websocket.TextMessage && rewriteText != nil {
			payload = rewriteText(payload)
		}
		dst.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := dst.WriteMessage(kind, payload); err != nil {
			return
		}
	}
}
