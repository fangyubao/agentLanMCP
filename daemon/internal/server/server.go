package server

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lan-agent-mesh/lan-agent-mesh/daemon/internal/config"
	"github.com/lan-agent-mesh/lan-agent-mesh/daemon/internal/model"
	"github.com/lan-agent-mesh/lan-agent-mesh/daemon/internal/store"
	"github.com/lan-agent-mesh/lan-agent-mesh/daemon/internal/transfer"
)

type Server struct {
	cfg         *config.Config
	store       *store.Store
	mux         *http.ServeMux
	client      *http.Client
	snapshotDir string
}

func New(cfg *config.Config) (*Server, error) {
	if err := os.MkdirAll(cfg.StateDir, 0700); err != nil {
		return nil, err
	}
	st, err := store.Open(filepath.Join(cfg.StateDir, "state.json"))
	if err != nil {
		return nil, fmt.Errorf("open state store: %w", err)
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.TLSCAFile != "" {
		pem, readErr := os.ReadFile(cfg.TLSCAFile)
		if readErr != nil {
			return nil, fmt.Errorf("read TLS CA file: %w", readErr)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("TLS CA file contains no valid certificates")
		}
		tlsConfig.RootCAs = roots
	}
	transport := &http.Transport{TLSClientConfig: tlsConfig, ResponseHeaderTimeout: 35 * time.Second, IdleConnTimeout: 90 * time.Second, MaxIdleConnsPerHost: 16}
	s := &Server{
		cfg:         cfg,
		store:       st,
		mux:         http.NewServeMux(),
		client:      &http.Client{Transport: transport},
		snapshotDir: filepath.Join(cfg.StateDir, "snapshots"),
	}
	if err := os.MkdirAll(s.snapshotDir, 0700); err != nil {
		return nil, err
	}
	s.routes()
	return s, nil
}

func (s *Server) Handler() http.Handler { return s.recoverMiddleware(s.mux) }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.Handle("GET /v1/node", s.localAuth(http.HandlerFunc(s.handleNode)))
	s.mux.Handle("GET /v1/peers", s.localAuth(http.HandlerFunc(s.handlePeers)))
	s.mux.Handle("POST /v1/agents/heartbeat", s.localAuth(http.HandlerFunc(s.handleAgentHeartbeat)))
	s.mux.Handle("GET /v1/agents", s.localAuth(http.HandlerFunc(s.handleAgents)))
	s.mux.Handle("GET /v1/agents/discover", s.localAuth(http.HandlerFunc(s.handleAgentDiscover)))
	s.mux.Handle("POST /v1/messages/send", s.localAuth(http.HandlerFunc(s.handleMessageSend)))
	s.mux.Handle("POST /v1/messages/broadcast", s.localAuth(http.HandlerFunc(s.handleMessageBroadcast)))
	s.mux.Handle("GET /v1/messages/inbox", s.localAuth(http.HandlerFunc(s.handleMessageInbox)))
	s.mux.Handle("POST /v1/context/publish", s.localAuth(http.HandlerFunc(s.handleContextPublish)))
	s.mux.Handle("GET /v1/context/search", s.localAuth(http.HandlerFunc(s.handleContextSearch)))
	s.mux.Handle("POST /v1/messages/{id}/ack", s.localAuth(http.HandlerFunc(s.handleMessageAck)))
	s.mux.Handle("POST /v1/transfers/request", s.localAuth(http.HandlerFunc(s.handleTransferRequest)))
	s.mux.Handle("GET /v1/transfers/inbox", s.localAuth(http.HandlerFunc(s.handleTransferInbox)))
	s.mux.Handle("POST /v1/transfers/{id}/decision", s.localAuth(http.HandlerFunc(s.handleTransferDecision)))
	s.mux.Handle("GET /v1/transfers/{id}/status", s.localAuth(http.HandlerFunc(s.handleTransferStatus)))
	s.mux.Handle("POST /v1/transfers/{id}/download", s.localAuth(http.HandlerFunc(s.handleTransferDownload)))
	s.mux.Handle("GET /v1/fs/shares", s.localAuth(http.HandlerFunc(s.handleShares)))
	s.mux.Handle("GET /v1/fs/list", s.localAuth(http.HandlerFunc(s.handleFSList)))
	s.mux.Handle("GET /v1/fs/read", s.localAuth(http.HandlerFunc(s.handleFSRead)))
	s.mux.Handle("POST /v1/threads/start", s.localAuth(http.HandlerFunc(s.handleThreadStart)))
	s.mux.Handle("GET /v1/threads", s.localAuth(http.HandlerFunc(s.handleThreadList)))
	s.mux.Handle("GET /v1/threads/{id}", s.localAuth(http.HandlerFunc(s.handleThreadStatus)))
	s.mux.Handle("GET /v1/threads/{id}/next", s.localAuth(http.HandlerFunc(s.handleThreadNext)))
	s.mux.Handle("GET /v1/threads/{id}/history", s.localAuth(http.HandlerFunc(s.handleThreadHistory)))
	s.mux.Handle("POST /v1/threads/{id}/messages", s.localAuth(http.HandlerFunc(s.handleThreadSend)))
	s.mux.Handle("POST /v1/threads/{id}/ack", s.localAuth(http.HandlerFunc(s.handleThreadAck)))
	s.mux.Handle("POST /v1/threads/{id}/control", s.localAuth(http.HandlerFunc(s.handleThreadControl)))
	s.mux.Handle("POST /v1/threads/{id}/invite", s.localAuth(http.HandlerFunc(s.handleThreadInvite)))

	s.mux.Handle("POST /v1/peer/messages", s.peerAuth(http.HandlerFunc(s.handlePeerMessage)))
	s.mux.Handle("GET /v1/peer/agents", s.peerAuth(http.HandlerFunc(s.handlePeerAgents)))
	s.mux.Handle("POST /v1/peer/context/publish", s.peerAuth(http.HandlerFunc(s.handlePeerContextPublish)))
	s.mux.Handle("GET /v1/peer/context/search", s.peerAuth(http.HandlerFunc(s.handlePeerContextSearch)))
	s.mux.Handle("POST /v1/peer/transfers/requests", s.peerAuth(http.HandlerFunc(s.handlePeerTransferRequest)))
	s.mux.Handle("GET /v1/peer/transfers/{id}", s.peerAuth(http.HandlerFunc(s.handlePeerTransferStatus)))
	s.mux.Handle("GET /v1/peer/transfers/{id}/content", s.peerAuth(http.HandlerFunc(s.handlePeerTransferContent)))
	s.mux.Handle("POST /v1/peer/threads/invite", s.peerAuth(http.HandlerFunc(s.handlePeerThreadInvite)))
	s.mux.Handle("GET /v1/peer/threads/{id}", s.peerAuth(http.HandlerFunc(s.handlePeerThreadStatus)))
	s.mux.Handle("GET /v1/peer/threads/{id}/next", s.peerAuth(http.HandlerFunc(s.handlePeerThreadNext)))
	s.mux.Handle("GET /v1/peer/threads/{id}/history", s.peerAuth(http.HandlerFunc(s.handlePeerThreadHistory)))
	s.mux.Handle("POST /v1/peer/threads/{id}/messages", s.peerAuth(http.HandlerFunc(s.handlePeerThreadMessage)))
	s.mux.Handle("POST /v1/peer/threads/{id}/ack", s.peerAuth(http.HandlerFunc(s.handlePeerThreadAck)))
	s.mux.Handle("POST /v1/peer/threads/{id}/control", s.peerAuth(http.HandlerFunc(s.handlePeerThreadControl)))
}

func (s *Server) localAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !bearerMatches(r.Header.Get("Authorization"), s.cfg.LocalAPIToken) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "valid local API token required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) peerAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nodeID := r.Header.Get("X-Mesh-Node-ID")
		peer, ok := s.peer(nodeID)
		if !ok || !bearerMatches(r.Header.Get("Authorization"), peer.Token) {
			writeError(w, http.StatusUnauthorized, "unauthorized_peer", "peer is not paired or token is invalid")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearerMatches(header, expected string) bool {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	got := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if len(got) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func (s *Server) peer(nodeID string) (config.Peer, bool) {
	for _, p := range s.cfg.Peers {
		if p.NodeID == nodeID {
			return p, true
		}
	}
	return config.Peer{}, false
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "unexpected server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) peerRequest(r *http.Request, peer config.Peer, method, path string, body []byte) (*http.Response, error) {
	url := strings.TrimRight(peer.BaseURL, "/") + path
	req, err := http.NewRequestWithContext(r.Context(), method, url, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+peer.Token)
	req.Header.Set("X-Mesh-Node-ID", s.cfg.NodeID)
	return s.client.Do(req)
}

func (s *Server) share(name string) (config.Share, bool) {
	for _, sh := range s.cfg.Shares {
		if sh.Name == name {
			return sh, true
		}
	}
	return config.Share{}, false
}

func (s *Server) sharePath(name, rel string, needRead, needWrite, needSend bool) (string, error) {
	sh, ok := s.share(name)
	if !ok {
		return "", errors.New("unknown share")
	}
	if needRead && !sh.Read {
		return "", errors.New("share is not readable")
	}
	if needWrite && !sh.Write {
		return "", errors.New("share is not writable")
	}
	if needSend && !sh.AllowSend {
		return "", errors.New("share is not approved for outbound sharing")
	}
	return transfer.SafeJoin(sh.Path, rel)
}

func (s *Server) nodeInfo() map[string]any {
	advertise := s.cfg.AdvertiseURL
	if advertise == "" {
		advertise = "http://" + s.cfg.ListenAddr
	}
	return map[string]any{"node_id": s.cfg.NodeID, "node_name": s.cfg.NodeName, "advertise_url": advertise, "version": "0.2.0-beta.1"}
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, (2<<20)+1))
	if err != nil {
		return err
	}
	if len(raw) > 2<<20 {
		return errors.New("request body exceeds 2 MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("request body must contain exactly one JSON value")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func now() time.Time { return time.Now().UTC() }

func statusOf(t model.Transfer) model.TransferStatus {
	return model.TransferStatus{ID: t.ID, ThreadID: t.ThreadID, State: t.State, Kind: t.Kind, FileName: t.FileName, SHA256: t.SHA256, Size: t.Size, Token: t.TransferToken, Error: t.Error, UpdatedAt: t.UpdatedAt, ExpiresAt: t.ExpiresAt}
}
