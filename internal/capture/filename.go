package capture

import (
	"fmt"
	"strings"
	"time"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
)

// BuildFilename returns <nodename>_<podname>_<namespace>_<timestamp>_<node|pod>.pcap
// For Node captures, podName and namespace should be "-" (empty values are coerced to "-").
func BuildFilename(nodeName, podName, namespace string, targetType pcapv1alpha1.TargetType, at time.Time) string {
	node := sanitizeOrDash(nodeName)
	if node == "-" {
		node = "unknown"
	}
	pod := sanitizeOrDash(podName)
	ns := sanitizeOrDash(namespace)
	ts := at.UTC().Format("20060102T150405Z")
	scope := "node"
	if targetType == pcapv1alpha1.TargetTypePod {
		scope = "pod"
	}
	return fmt.Sprintf("%s_%s_%s_%s_%s.pcap", node, pod, ns, ts, scope)
}

func sanitizeOrDash(s string) string {
	s = sanitize(s)
	if s == "" {
		return "-"
	}
	return s
}

func sanitize(s string) string {
	s = strings.TrimSpace(s)
	replacer := strings.NewReplacer("/", "-", " ", "-", ":", "-")
	return replacer.Replace(s)
}
