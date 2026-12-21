package capture

import (
	"testing"
	"time"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
)

func TestBuildFilenameNode(t *testing.T) {
	ts := time.Date(2026, 12, 20, 16, 30, 45, 0, time.UTC)
	got := BuildFilename("worker-0", "-", "-", pcapv1alpha1.TargetTypeNode, ts)
	want := "worker-0_-_-_20261220T163045Z_node.pcap"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestBuildFilenameNodeEmptyPodNS(t *testing.T) {
	ts := time.Date(2026, 12, 20, 16, 30, 45, 0, time.UTC)
	got := BuildFilename("worker-0", "", "", pcapv1alpha1.TargetTypeNode, ts)
	want := "worker-0_-_-_20261220T163045Z_node.pcap"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestBuildFilenamePod(t *testing.T) {
	ts := time.Date(2026, 12, 20, 16, 30, 45, 0, time.UTC)
	got := BuildFilename("worker-0", "frontend", "bookinfo", pcapv1alpha1.TargetTypePod, ts)
	want := "worker-0_frontend_bookinfo_20261220T163045Z_pod.pcap"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
