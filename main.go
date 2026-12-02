package main

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	demoMAC  = "0200000000000097"
	maxImage = 4 << 20
)

type simulator struct {
	mu        sync.RWMutex
	image     []byte
	imageType string
	frame     []byte
	hash      string
	updated   int64
	updates   int
	batteryMv int
}

func newHandler() http.Handler {
	sim := &simulator{hash: strings.Repeat("0", 32)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/get_db", http.StatusFound)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /sysinfo", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"alias": "Virtual AP", "version": "0.2.0", "simulated": true})
	})
	mux.HandleFunc("GET /get_db", sim.getDB)
	mux.HandleFunc("POST /imgupload", sim.upload)
	mux.HandleFunc("GET /sim/image", sim.preview)
	mux.HandleFunc("GET /device/frame", sim.deviceFrame)
	return mux
}

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (s *simulator) getDB(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	mac := query.Get("mac")
	pos, err := strconv.Atoi(query.Get("pos"))
	if mac == "" && query.Has("pos") && (err != nil || pos < 0) {
		http.Error(w, "invalid pos", http.StatusBadRequest)
		return
	}
	tags := []map[string]any{}
	if (mac == "" && pos == 0) || strings.EqualFold(mac, demoMAC) {
		s.mu.RLock()
		now := time.Now().Unix()
		tags = append(tags, map[string]any{
			"mac": demoMAC, "alias": "Lidl 9.7 (simulated)", "hash": s.hash,
			"lastseen": now, "nextcheckin": now + 60, "hwType": 0,
			"pending": 0, "contentMode": 0, "updatecount": s.updates, "updatelast": s.updated,
			"batteryMv": s.batteryMv,
		})
		s.mu.RUnlock()
	}
	writeJSON(w, map[string]any{"tags": tags})
}

func (s *simulator) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImage+(64<<10))
	if err := r.ParseMultipartForm(maxImage + (64 << 10)); err != nil {
		http.Error(w, "invalid or oversized multipart body", http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()
	if !strings.EqualFold(r.FormValue("mac"), demoMAC) {
		http.Error(w, "unknown MAC", http.StatusNotFound)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxImage+1))
	if err != nil || len(data) > maxImage {
		http.Error(w, "image exceeds limit or could not be read", http.StatusBadRequest)
		return
	}
	imageType := http.DetectContentType(data)
	switch imageType {
	case "image/bmp", "image/jpeg", "image/png":
	default:
		http.Error(w, "expected BMP, JPEG or PNG", http.StatusUnsupportedMediaType)
		return
	}
	frame, err := makeFrame(data, imageType)
	if err != nil {
		http.Error(w, "invalid image or unsupported bitmap encoding", http.StatusUnprocessableEntity)
		return
	}
	s.mu.Lock()
	s.image = data
	s.imageType = imageType
	s.frame = frame
	s.hash = fmt.Sprintf("%x", md5.Sum(data))
	s.updated = time.Now().Unix()
	s.updates++
	s.mu.Unlock()
	w.Write([]byte("Ok, saved"))
}

func (s *simulator) preview(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	data, imageType := s.image, s.imageType
	s.mu.RUnlock()
	if len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", imageType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}

func (s *simulator) deviceFrame(w http.ResponseWriter, r *http.Request) {
	if mv, err := strconv.Atoi(r.URL.Query().Get("batteryMv")); err == nil && mv >= 0 && mv <= 7000 {
		s.mu.Lock()
		s.batteryMv = mv
		s.mu.Unlock()
	}
	s.mu.RLock()
	frame, etag := s.frame, "\"" + s.hash + "\""
	s.mu.RUnlock()
	w.Header().Set("X-OEPL-VAP", "1")
	if len(frame) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(frame)))
	w.Write(frame)
}

func serveDiscovery(socket *net.UDPConn, advertisedPort string) {
	var packet [64]byte
	for {
		length, peer, err := socket.ReadFromUDP(packet[:])
		if err != nil {
			log.Printf("UDP discovery stopped: %v", err)
			return
		}
		if string(packet[:length]) == "OEPL-VAP DISCOVER 1" {
			socket.WriteToUDP([]byte("OEPL-VAP HERE 1 " + advertisedPort), peer)
		}
	}
}

func main() {
	discovery, err := net.ListenUDP("udp4", &net.UDPAddr{Port: 37020})
	if err != nil {
		log.Fatal(err)
	}
	defer discovery.Close()
	port := os.Getenv("VAP_ADVERTISE_PORT")
	if port == "" {
		port = "8080"
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		log.Fatal("invalid VAP_ADVERTISE_PORT")
	}
	go serveDiscovery(discovery, port)

	server := &http.Server{
		Addr: ":8080", Handler: newHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	log.Printf("OpenEPaperLink VAP on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
