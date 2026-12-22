package apiserver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
	"github.com/pcap-lab/pcap-operator/internal/artifacts"
)

var log = ctrl.Log.WithName("apiserver")

// Server serves the dashboard API and static UI, and streams pcap downloads.
type Server struct {
	Client            client.Client
	Kube              kubernetes.Interface
	ArtifactsDir      string
	UIDir             string
	Addr              string
	CaptureImage      string
	OperatorNamespace string
	// Exporter optionally copies artifacts off-cluster (SCP). Nil = local only.
	Exporter artifacts.Exporter

	batches *batchStore
}

// Start implements manager.Runnable.
func (s *Server) Start(ctx context.Context) error {
	if s.batches == nil {
		s.batches = newBatchStore()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/nodes", s.handleNodes)
	mux.HandleFunc("/api/v1/nodes/", s.handleNodeSub)
	mux.HandleFunc("/api/v1/namespaces", s.handleNamespaces)
	mux.HandleFunc("/api/v1/namespaces/", s.handleNamespaceSub)
	mux.HandleFunc("/api/v1/captures", s.handleCaptures)
	mux.HandleFunc("/api/v1/captures/", s.handleCaptureSub)
	mux.HandleFunc("/api/v1/batches", s.handleBatches)
	mux.HandleFunc("/api/v1/batches/", s.handleBatchSub)
	mux.HandleFunc("/api/v1/upload/", s.handleUpload)

	if s.UIDir != "" {
		if st, err := os.Stat(s.UIDir); err == nil && st.IsDir() {
			mux.Handle("/", spaHandler(s.UIDir))
		}
	}

	srv := &http.Server{
		Addr:              s.Addr,
		Handler:           withCORS(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Info("API/UI server listening", "addr", s.Addr)
	err := srv.ListenAndServe()
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	list := &corev1.NodeList{}
	if err := s.Client.List(r.Context(), list); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := make([]map[string]any, 0, len(list.Items))
	for _, n := range list.Items {
		ready := false
		for _, c := range n.Status.Conditions {
			if c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue {
				ready = true
				break
			}
		}
		out = append(out, map[string]any{
			"name":   n.Name,
			"ready":  ready,
			"roles":  nodeRoles(&n),
			"labels": n.Labels,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleNamespaces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	list := &corev1.NamespaceList{}
	if err := s.Client.List(r.Context(), list); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	names := make([]string, 0, len(list.Items))
	for _, ns := range list.Items {
		names = append(names, ns.Name)
	}
	writeJSON(w, http.StatusOK, names)
}

func (s *Server) handleNamespaceSub(w http.ResponseWriter, r *http.Request) {
	// /api/v1/namespaces/{ns}/pods
	// /api/v1/namespaces/{ns}/pods/{name}/interfaces
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/namespaces/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if len(parts) == 4 && parts[1] == "pods" && parts[3] == "interfaces" {
		s.listPodInterfaces(w, r, parts[0], parts[2])
		return
	}
	if len(parts) != 2 || parts[1] != "pods" {
		http.NotFound(w, r)
		return
	}
	ns := parts[0]
	list := &corev1.PodList{}
	if err := s.Client.List(r.Context(), list, client.InNamespace(ns)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := make([]map[string]any, 0, len(list.Items))
	for _, p := range list.Items {
		out = append(out, map[string]any{
			"name":      p.Name,
			"namespace": p.Namespace,
			"nodeName":  p.Spec.NodeName,
			"phase":     p.Status.Phase,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCaptures(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		ns := r.URL.Query().Get("namespace")
		list := &pcapv1alpha1.PacketCaptureList{}
		var opts []client.ListOption
		if ns != "" {
			opts = append(opts, client.InNamespace(ns))
		}
		if err := s.Client.List(r.Context(), list, opts...); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, list.Items)
	case http.MethodPost:
		var body struct {
			Name      string                        `json:"name"`
			Namespace string                        `json:"namespace"`
			Labels    map[string]string             `json:"labels,omitempty"`
			Spec      pcapv1alpha1.PacketCaptureSpec `json:"spec"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		if body.Namespace == "" {
			body.Namespace = "pcap-system"
		}
		if body.Name == "" {
			body.Name = fmt.Sprintf("capture-%d", time.Now().UnixNano())
		}
		pc := &pcapv1alpha1.PacketCapture{
			ObjectMeta: metav1.ObjectMeta{
				Name:      body.Name,
				Namespace: body.Namespace,
				Labels:    body.Labels,
			},
			Spec: body.Spec,
		}
		if err := s.Client.Create(r.Context(), pc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusCreated, pc)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleCaptureSub(w http.ResponseWriter, r *http.Request) {
	// /api/v1/captures/{ns}/{name} or .../download
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/captures/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	ns, name := parts[0], parts[1]
	action := ""
	if len(parts) >= 3 {
		action = parts[2]
	}

	pc := &pcapv1alpha1.PacketCapture{}
	if err := s.Client.Get(r.Context(), types.NamespacedName{Namespace: ns, Name: name}, pc); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	switch {
	case action == "" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, pc)
	case action == "" && r.Method == http.MethodDelete:
		if err := s.Client.Delete(r.Context(), pc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case action == "download" && r.Method == http.MethodGet:
		s.serveDownload(w, r, pc)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) serveDownload(w http.ResponseWriter, r *http.Request, pc *pcapv1alpha1.PacketCapture) {
	if pc.Status.Filename == "" {
		http.Error(w, "filename not ready", http.StatusConflict)
		return
	}
	path := filepath.Join(s.ArtifactsDir, pc.Status.Filename)
	f, err := os.Open(path)
	if err != nil {
		http.Error(w, "artifact not found on disk: "+err.Error(), http.StatusNotFound)
		return
	}
	defer f.Close()

	stat, _ := f.Stat()
	w.Header().Set("Content-Type", "application/vnd.tcpdump.pcap")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", pc.Status.Filename))
	if stat != nil {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", stat.Size()))
	}
	_, _ = io.Copy(w, f)
}

// handleUpload accepts POST /api/v1/upload/{filename} with raw pcap body from capture Jobs.
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/v1/upload/")
	name = filepath.Base(name)
	if name == "" || name == "." || name == "/" || !strings.HasSuffix(name, ".pcap") {
		http.Error(w, "invalid filename", http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(s.ArtifactsDir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	dst := filepath.Join(s.ArtifactsDir, name)
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	n, copyErr := io.Copy(f, r.Body)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		http.Error(w, "failed to write artifact", http.StatusInternalServerError)
		return
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	log.Info("artifact uploaded", "filename", name, "bytes", n)

	resp := map[string]any{"filename": name, "bytes": n}
	if s.Exporter != nil && s.Exporter.Method() != artifacts.ExportNone {
		remote, expErr := s.Exporter.Export(r.Context(), dst, name)
		if expErr != nil {
			log.Error(expErr, "artifact remote export failed", "filename", name, "method", s.Exporter.Method())
			resp["exportError"] = expErr.Error()
			resp["exportMethod"] = string(s.Exporter.Method())
		} else {
			log.Info("artifact exported", "filename", name, "remote", remote, "method", s.Exporter.Method())
			resp["exportedTo"] = remote
			resp["exportMethod"] = string(s.Exporter.Method())
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func nodeRoles(n *corev1.Node) []string {
	var roles []string
	for k := range n.Labels {
		if strings.HasPrefix(k, "node-role.kubernetes.io/") {
			roles = append(roles, strings.TrimPrefix(k, "node-role.kubernetes.io/"))
		}
	}
	return roles
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func spaHandler(uiDir string) http.Handler {
	fs := http.FileServer(http.Dir(uiDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		path := filepath.Join(uiDir, filepath.Clean(r.URL.Path))
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(uiDir, "index.html"))
	})
}
