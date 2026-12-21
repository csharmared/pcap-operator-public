package apiserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"

	"github.com/pcap-lab/pcap-operator/internal/capture"
)

// InterfaceInfo is one discoverable NIC (primary or secondary).
type InterfaceInfo struct {
	Name      string   `json:"name"`
	State     string   `json:"state,omitempty"`
	Addresses []string `json:"addresses,omitempty"`
}

// InterfaceListResponse is returned by discovery APIs.
type InterfaceListResponse struct {
	Scope      string          `json:"scope"` // node | pod
	NodeName   string          `json:"nodeName,omitempty"`
	Pod        string          `json:"pod,omitempty"`
	Namespace  string          `json:"namespace,omitempty"`
	Interfaces []InterfaceInfo `json:"interfaces"`
}

func (s *Server) handleNodeSub(w http.ResponseWriter, r *http.Request) {
	// /api/v1/nodes/{name}/interfaces
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/nodes/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		// fall through to list handler is registered separately at exact /api/v1/nodes
		http.NotFound(w, r)
		return
	}
	if len(parts) == 2 && parts[1] == "interfaces" && r.Method == http.MethodGet {
		s.listNodeInterfaces(w, r, parts[0])
		return
	}
	http.NotFound(w, r)
}

func (s *Server) listNodeInterfaces(w http.ResponseWriter, r *http.Request, nodeName string) {
	node := &corev1.Node{}
	if err := s.Client.Get(r.Context(), types.NamespacedName{Name: nodeName}, node); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	resp, err := s.discoverInterfaces(r.Context(), discoverOpts{
		NodeName:   nodeName,
		TargetType: "Node",
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) listPodInterfaces(w http.ResponseWriter, r *http.Request, ns, podName string) {
	pod := &corev1.Pod{}
	if err := s.Client.Get(r.Context(), types.NamespacedName{Namespace: ns, Name: podName}, pod); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if pod.Spec.NodeName == "" {
		http.Error(w, "pod is not scheduled yet", http.StatusConflict)
		return
	}
	resp, err := s.discoverInterfaces(r.Context(), discoverOpts{
		NodeName:     pod.Spec.NodeName,
		TargetType:   "Pod",
		PodNamespace: ns,
		PodName:      podName,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

type discoverOpts struct {
	NodeName     string
	TargetType   string
	PodNamespace string
	PodName      string
}

func (s *Server) discoverInterfaces(ctx context.Context, opt discoverOpts) (*InterfaceListResponse, error) {
	if s.Kube == nil {
		return nil, fmt.Errorf("kubernetes clientset not configured")
	}
	img := s.CaptureImage
	if img == "" {
		img = capture.DefaultCaptureImage
	}
	ns := s.OperatorNamespace
	if ns == "" {
		ns = "pcap-system"
	}

	name := fmt.Sprintf("pcap-ifaces-%d", time.Now().UnixNano()%100000000)
	if len(name) > 63 {
		name = name[:63]
	}

	privileged := true
	env := []corev1.EnvVar{
		{Name: "PCAP_MODE", Value: "list-ifaces"},
		{Name: "PCAP_TARGET_TYPE", Value: opt.TargetType},
		{Name: "HOST_ROOT", Value: capture.HostRootMountPath},
	}
	if opt.TargetType == "Pod" {
		env = append(env,
			corev1.EnvVar{Name: "PCAP_POD_NAMESPACE", Value: opt.PodNamespace},
			corev1.EnvVar{Name: "PCAP_POD_NAME", Value: opt.PodName},
		)
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: ns,
			Labels: map[string]string{
				capture.LabelManagedBy: capture.ManagedByValue,
				"pcap.io/role":         "iface-probe",
			},
		},
		Spec: corev1.PodSpec{
			ServiceAccountName: "pcap-capture",
			RestartPolicy:      corev1.RestartPolicyNever,
			NodeName:           opt.NodeName,
			HostNetwork:        true,
			HostPID:            true,
			DNSPolicy:          corev1.DNSClusterFirstWithHostNet,
			Tolerations: []corev1.Toleration{
				{Operator: corev1.TolerationOpExists},
			},
			Containers: []corev1.Container{{
				Name:            "probe",
				Image:           img,
				ImagePullPolicy: corev1.PullAlways,
				Env:             env,
				SecurityContext: &corev1.SecurityContext{
					Privileged: &privileged,
					Capabilities: &corev1.Capabilities{
						Add: []corev1.Capability{"NET_ADMIN", "NET_RAW", "SYS_ADMIN", "SYS_PTRACE"},
					},
				},
				VolumeMounts: []corev1.VolumeMount{
					{Name: "host-root", MountPath: capture.HostRootMountPath, ReadOnly: true},
				},
			}},
			Volumes: []corev1.Volume{{
				Name: "host-root",
				VolumeSource: corev1.VolumeSource{
					HostPath: &corev1.HostPathVolumeSource{
						Path: "/",
						Type: ptr.To(corev1.HostPathDirectory),
					},
				},
			}},
		},
	}

	if err := s.Client.Create(ctx, pod); err != nil {
		return nil, fmt.Errorf("create probe pod: %w", err)
	}
	defer func() {
		_ = s.Client.Delete(context.Background(), pod)
	}()

	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		var cur corev1.Pod
		if err := s.Client.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &cur); err != nil {
			if apierrors.IsNotFound(err) {
				time.Sleep(500 * time.Millisecond)
				continue
			}
			return nil, err
		}
		phase := cur.Status.Phase
		if phase == corev1.PodSucceeded || phase == corev1.PodFailed {
			logs, err := s.podLogs(ctx, ns, name, "probe")
			if err != nil {
				return nil, fmt.Errorf("read probe logs: %w", err)
			}
			if phase == corev1.PodFailed {
				return nil, fmt.Errorf("iface probe failed: %s", truncate(logs, 500))
			}
			parsed, err := parseIfaceJSON(logs)
			if err != nil {
				return nil, err
			}
			parsed.NodeName = opt.NodeName
			if opt.TargetType == "Pod" {
				parsed.Pod = opt.PodName
				parsed.Namespace = opt.PodNamespace
			}
			return parsed, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
	return nil, fmt.Errorf("timed out waiting for interface probe on node %s", opt.NodeName)
}

func (s *Server) podLogs(ctx context.Context, ns, name, container string) (string, error) {
	req := s.Kube.CoreV1().Pods(ns).GetLogs(name, &corev1.PodLogOptions{
		Container: container,
	})
	stream, err := req.Stream(ctx)
	if err != nil {
		return "", err
	}
	defer stream.Close()
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, stream); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func parseIfaceJSON(logs string) (*InterfaceListResponse, error) {
	lines := strings.Split(logs, "\n")
	var last string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "{") && strings.Contains(line, `"interfaces"`) {
			last = line
		}
	}
	if last == "" {
		return nil, fmt.Errorf("no interface JSON in probe output: %s", truncate(logs, 300))
	}
	var resp InterfaceListResponse
	if err := json.Unmarshal([]byte(last), &resp); err != nil {
		return nil, fmt.Errorf("parse iface JSON: %w (%s)", err, truncate(last, 200))
	}
	if len(resp.Interfaces) == 0 {
		resp.Interfaces = []InterfaceInfo{{Name: "any", State: "pseudo"}}
	}
	return &resp, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
