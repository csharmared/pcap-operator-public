package apiserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
)

// BatchTarget is one capture endpoint with its own interface list.
type BatchTarget struct {
	Type       string   `json:"type"` // Node | Pod
	NodeName   string   `json:"nodeName,omitempty"`
	PodNS      string   `json:"podNamespace,omitempty"`
	PodName    string   `json:"podName,omitempty"`
	Interfaces []string `json:"interfaces,omitempty"`
}

// BatchRequest starts simultaneous or rolling multi-target captures.
type BatchRequest struct {
	Mode        string                           `json:"mode"` // simultaneous | rolling
	Namespace   string                           `json:"namespace"`
	Duration    string                           `json:"duration"`
	Filter      string                           `json:"filter"`
	MatchIPs    []string                         `json:"matchIPs,omitempty"`
	MaxRounds   int                              `json:"maxRounds,omitempty"`
	MinBytes    int64                            `json:"minBytes,omitempty"`
	MaxBytes    int64                            `json:"maxBytes,omitempty"`
	Targets     []BatchTarget                    `json:"targets"`
	Storage     *pcapv1alpha1.ArtifactStorageSpec `json:"storage,omitempty"`
}

// BatchSession is the live status of a multi-target run.
type BatchSession struct {
	ID            string    `json:"id"`
	Mode          string    `json:"mode"`
	Phase         string    `json:"phase"` // Pending, Running, Succeeded, Failed
	Message       string    `json:"message"`
	Namespace     string    `json:"namespace"`
	Round         int       `json:"round"`
	MaxRounds     int       `json:"maxRounds"`
	MatchIPs      []string  `json:"matchIPs,omitempty"`
	CaptureNames  []string  `json:"captureNames"`
	MatchedFiles  []string  `json:"matchedFiles,omitempty"`
	StartedAt     time.Time `json:"startedAt"`
	CompletedAt   *time.Time `json:"completedAt,omitempty"`
	LastError     string    `json:"lastError,omitempty"`
}

type batchStore struct {
	mu   sync.RWMutex
	byID map[string]*BatchSession
}

func newBatchStore() *batchStore {
	return &batchStore{byID: map[string]*BatchSession{}}
}

func (s *batchStore) put(sess *BatchSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[sess.ID] = sess
}

func (s *batchStore) get(id string) (*BatchSession, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.byID[id]
	if !ok {
		return nil, false
	}
	cp := *v
	return &cp, true
}

func (s *batchStore) update(id string, fn func(*BatchSession)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, ok := s.byID[id]; ok {
		fn(v)
	}
}

func (s *Server) handleBatches(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.batches.mu.RLock()
		list := make([]*BatchSession, 0, len(s.batches.byID))
		for _, v := range s.batches.byID {
			cp := *v
			list = append(list, &cp)
		}
		s.batches.mu.RUnlock()
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req BatchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		sess, err := s.startBatch(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, http.StatusAccepted, sess)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleBatchSub(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/batches/")
	id = strings.Trim(id, "/")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sess, ok := s.batches.get(id)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) startBatch(ctx context.Context, req BatchRequest) (*BatchSession, error) {
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "simultaneous" && mode != "rolling" {
		return nil, fmt.Errorf("mode must be simultaneous or rolling")
	}
	if len(req.Targets) == 0 {
		return nil, fmt.Errorf("at least one target is required")
	}
	for i, t := range req.Targets {
		if t.Type != "Node" && t.Type != "Pod" {
			return nil, fmt.Errorf("target[%d]: type must be Node or Pod", i)
		}
		if t.Type == "Node" && t.NodeName == "" {
			return nil, fmt.Errorf("target[%d]: nodeName required", i)
		}
		if t.Type == "Pod" && (t.PodNS == "" || t.PodName == "") {
			return nil, fmt.Errorf("target[%d]: podNamespace and podName required", i)
		}
	}
	ns := req.Namespace
	if ns == "" {
		ns = "pcap-system"
	}
	dur := req.Duration
	if dur == "" {
		dur = "30s"
	}
	maxRounds := req.MaxRounds
	if mode == "simultaneous" {
		maxRounds = 1
	} else if maxRounds <= 0 {
		maxRounds = 5
	}
	minBytes := req.MinBytes
	if minBytes <= 0 {
		minBytes = 64
	}

	id := fmt.Sprintf("batch-%d", time.Now().UnixNano())
	sess := &BatchSession{
		ID:        id,
		Mode:      mode,
		Phase:     "Running",
		Message:   "Starting captures",
		Namespace: ns,
		Round:     0,
		MaxRounds: maxRounds,
		MatchIPs:  sanitizeIPs(req.MatchIPs),
		StartedAt: time.Now().UTC(),
	}
	s.batches.put(sess)

	go s.runBatch(context.Background(), id, req, dur, minBytes)
	return sess, nil
}

func sanitizeIPs(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (s *Server) runBatch(ctx context.Context, id string, req BatchRequest, duration string, minBytes int64) {
	mode := strings.ToLower(req.Mode)
	ns := req.Namespace
	if ns == "" {
		ns = "pcap-system"
	}
	maxRounds := req.MaxRounds
	if mode == "simultaneous" {
		maxRounds = 1
	} else if maxRounds <= 0 {
		maxRounds = 5
	}

	for round := 1; round <= maxRounds; round++ {
		s.batches.update(id, func(sess *BatchSession) {
			sess.Round = round
			sess.Phase = "Running"
			sess.Message = fmt.Sprintf("Round %d/%d: capturing", round, maxRounds)
			sess.LastError = ""
		})

		names, err := s.createRoundCaptures(ctx, id, round, req, duration)
		if err != nil {
			s.batches.update(id, func(sess *BatchSession) {
				sess.Phase = "Failed"
				sess.Message = "Failed to create captures"
				sess.LastError = err.Error()
				now := time.Now().UTC()
				sess.CompletedAt = &now
			})
			return
		}
		s.batches.update(id, func(sess *BatchSession) {
			sess.CaptureNames = names
		})

		pcs, err := s.waitCaptures(ctx, ns, names, duration)
		if err != nil {
			s.batches.update(id, func(sess *BatchSession) {
				sess.LastError = err.Error()
				sess.Message = fmt.Sprintf("Round %d: wait error: %v", round, err)
			})
		}

		if mode == "simultaneous" {
			s.batches.update(id, func(sess *BatchSession) {
				sess.Phase = "Succeeded"
				sess.Message = fmt.Sprintf("Simultaneous batch complete (%d captures)", len(names))
				now := time.Now().UTC()
				sess.CompletedAt = &now
			})
			return
		}

		// Rolling: analyze for match IPs / meaningful size.
		matched, files := s.analyzeRound(pcs, req.MatchIPs, minBytes)
		if matched {
			s.batches.update(id, func(sess *BatchSession) {
				sess.Phase = "Succeeded"
				sess.MatchedFiles = files
				sess.Message = fmt.Sprintf("Meaningful traffic found in round %d; stopping", round)
				now := time.Now().UTC()
				sess.CompletedAt = &now
			})
			return
		}

		// No match — delete this round's captures + artifacts and continue.
		s.batches.update(id, func(sess *BatchSession) {
			sess.Message = fmt.Sprintf("Round %d: no matching IP traffic; pruning and retrying", round)
		})
		s.pruneRound(ctx, ns, pcs)

		if round == maxRounds {
			s.batches.update(id, func(sess *BatchSession) {
				sess.Phase = "Failed"
				sess.Message = fmt.Sprintf("No meaningful pcap after %d rounds", maxRounds)
				now := time.Now().UTC()
				sess.CompletedAt = &now
			})
			return
		}
	}
}

func (s *Server) createRoundCaptures(ctx context.Context, batchID string, round int, req BatchRequest, duration string) ([]string, error) {
	ns := req.Namespace
	if ns == "" {
		ns = "pcap-system"
	}
	filter := strings.TrimSpace(req.Filter)
	ipBPF := buildHostBPF(req.MatchIPs)
	if ipBPF != "" {
		if filter != "" {
			filter = "(" + filter + ") and (" + ipBPF + ")"
		} else {
			filter = ipBPF
		}
	}

	names := make([]string, 0, len(req.Targets))
	for i, t := range req.Targets {
		name := fmt.Sprintf("%s-r%d-t%d", batchID, round, i)
		if len(name) > 63 {
			name = name[:63]
		}
		spec := pcapv1alpha1.PacketCaptureSpec{
			Duration:                duration,
			Filter:                  filter,
			TTLSecondsAfterFinished: int32Ptr(7200),
		}
		ifaces := t.Interfaces
		if len(ifaces) == 0 {
			ifaces = []string{"any"}
		}
		if !(len(ifaces) == 1 && ifaces[0] == "any") {
			spec.Interfaces = ifaces
		}
		if req.MaxBytes > 0 {
			mb := req.MaxBytes
			spec.MaxFileBytes = &mb
		}
		if req.Storage != nil {
			spec.Storage = req.Storage.DeepCopy()
		}
		if err := s.prepareStorageSpec(ctx, ns, name, spec.Storage); err != nil {
			return names, err
		}
		switch t.Type {
		case "Node":
			spec.Target = pcapv1alpha1.CaptureTarget{Type: pcapv1alpha1.TargetTypeNode, NodeName: t.NodeName}
		case "Pod":
			spec.Target = pcapv1alpha1.CaptureTarget{
				Type: pcapv1alpha1.TargetTypePod,
				Pod:  &pcapv1alpha1.PodTarget{Namespace: t.PodNS, Name: t.PodName},
			}
		}
		pc := &pcapv1alpha1.PacketCapture{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: ns,
				Labels: map[string]string{
					"pcap.io/batch": batchID,
					"pcap.io/mode":  req.Mode,
					"pcap.io/round": fmt.Sprintf("%d", round),
				},
			},
			Spec: spec,
		}
		if err := s.Client.Create(ctx, pc); err != nil {
			return names, fmt.Errorf("create %s: %w", name, err)
		}
		names = append(names, name)
	}
	return names, nil
}

func (s *Server) waitCaptures(ctx context.Context, ns string, names []string, duration string) ([]*pcapv1alpha1.PacketCapture, error) {
	deadline := time.Now().Add(parseDurationOr(duration, 30*time.Second) + 3*time.Minute)
	out := make([]*pcapv1alpha1.PacketCapture, 0, len(names))
	for {
		allDone := true
		out = out[:0]
		for _, name := range names {
			pc := &pcapv1alpha1.PacketCapture{}
			if err := s.Client.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, pc); err != nil {
				allDone = false
				continue
			}
			out = append(out, pc.DeepCopy())
			phase := pc.Status.Phase
			if phase != pcapv1alpha1.PhaseSucceeded && phase != pcapv1alpha1.PhaseFailed {
				allDone = false
			}
		}
		if allDone && len(out) == len(names) {
			return out, nil
		}
		if time.Now().After(deadline) {
			return out, fmt.Errorf("timeout waiting for captures to finish")
		}
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

func (s *Server) analyzeRound(pcs []*pcapv1alpha1.PacketCapture, matchIPs []string, minBytes int64) (bool, []string) {
	matched := make([]string, 0)
	for _, pc := range pcs {
		if pc == nil || pc.Status.Phase != pcapv1alpha1.PhaseSucceeded || pc.Status.Filename == "" {
			continue
		}
		path := filepath.Join(s.ArtifactsDir, pc.Status.Filename)
		if len(matchIPs) == 0 {
			info, err := os.Stat(path)
			if err == nil && info.Size() >= minBytes {
				matched = append(matched, pc.Status.Filename)
			}
			continue
		}
		ok, size, err := pcapContainsIP(path, matchIPs)
		if err != nil {
			log.Error(err, "analyze pcap", "file", pc.Status.Filename)
			continue
		}
		if ok && size >= minBytes {
			matched = append(matched, pc.Status.Filename)
		}
	}
	return len(matched) > 0, matched
}

func (s *Server) pruneRound(ctx context.Context, ns string, pcs []*pcapv1alpha1.PacketCapture) {
	for _, pc := range pcs {
		if pc == nil {
			continue
		}
		if pc.Status.Filename != "" {
			_ = os.Remove(filepath.Join(s.ArtifactsDir, pc.Status.Filename))
		}
		_ = s.Client.Delete(ctx, pc)
	}
}

func parseDurationOr(s string, def time.Duration) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return def
	}
	return d
}

func int32Ptr(v int32) *int32 { return &v }
