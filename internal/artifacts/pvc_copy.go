package artifacts

import (
	"context"
	"fmt"
	"os"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// CopyToPVC launches a short Job that downloads the artifact from the operator
// and writes it onto the named PVC.
func CopyToPVC(ctx context.Context, c client.Client, opts PVCCopyOptions) (string, error) {
	if opts.PVCName == "" || opts.Filename == "" || opts.Namespace == "" {
		return "", fmt.Errorf("pvc copy requires namespace, pvcName, and filename")
	}
	if opts.SourceURL == "" {
		return "", fmt.Errorf("pvc copy requires sourceURL")
	}
	if opts.Image == "" {
		opts.Image = "registry.access.redhat.com/ubi9/ubi-minimal:latest"
	}

	// Ensure PVC exists
	pvc := &corev1.PersistentVolumeClaim{}
	if err := c.Get(ctx, types.NamespacedName{Namespace: opts.Namespace, Name: opts.PVCName}, pvc); err != nil {
		return "", fmt.Errorf("pvc %s/%s: %w", opts.Namespace, opts.PVCName, err)
	}

	ref := fmt.Sprintf("pvc://%s/%s/%s", opts.Namespace, opts.PVCName, opts.Filename)

	// When the operator already stores artifacts on this PVC (same claim), the
	// upload landed on the mount — skip a second attach (RWO + SCC).
	if opts.AlreadyMountedPVC != "" && opts.AlreadyMountedPVC == opts.PVCName {
		if opts.LocalPath != "" {
			if st, err := os.Stat(opts.LocalPath); err == nil && st.Size() > 0 {
				return ref, nil
			}
		}
		return ref, nil
	}

	jobName := fmt.Sprintf("pcap-pvc-%d", time.Now().UnixNano())
	if len(jobName) > 63 {
		jobName = jobName[:63]
	}
	script := fmt.Sprintf(`set -euo pipefail
mkdir -p /dest
curl -fsS -o "/dest/%s" "%s"
ls -la "/dest/%s"
`, opts.Filename, opts.SourceURL, opts.Filename)

	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobName,
			Namespace: opts.Namespace,
			Labels: map[string]string{
				"app.kubernetes.io/name":      "pcap-pvc-export",
				"app.kubernetes.io/component": "artifact-export",
			},
		},
		Spec: batchv1.JobSpec{
			TTLSecondsAfterFinished: ptr.To[int32](600),
			BackoffLimit:            ptr.To[int32](1),
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					RestartPolicy:      corev1.RestartPolicyNever,
					ServiceAccountName: "pcap-capture",
					SecurityContext: &corev1.PodSecurityContext{
						FSGroup:             ptr.To[int64](0),
						FSGroupChangePolicy: ptr.To(corev1.FSGroupChangeOnRootMismatch),
					},
					Containers: []corev1.Container{{
						Name:    "copy",
						Image:   opts.Image,
						Command: []string{"/bin/bash", "-c"},
						Args:    []string{script},
						VolumeMounts: []corev1.VolumeMount{{
							Name:      "dest",
							MountPath: "/dest",
						}},
					}},
					Volumes: []corev1.Volume{{
						Name: "dest",
						VolumeSource: corev1.VolumeSource{
							PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
								ClaimName: opts.PVCName,
							},
						},
					}},
				},
			},
		},
	}
	if err := c.Create(ctx, job); err != nil {
		return "", err
	}

	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		cur := &batchv1.Job{}
		if err := c.Get(ctx, types.NamespacedName{Namespace: opts.Namespace, Name: jobName}, cur); err != nil {
			return "", err
		}
		for _, cond := range cur.Status.Conditions {
			if cond.Type == batchv1.JobComplete && cond.Status == corev1.ConditionTrue {
				return ref, nil
			}
			if cond.Type == batchv1.JobFailed && cond.Status == corev1.ConditionTrue {
				return "", fmt.Errorf("pvc copy job %s failed: %s", jobName, cond.Message)
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return "", fmt.Errorf("pvc copy job %s timed out", jobName)
}

// PVCCopyOptions configures CopyToPVC.
type PVCCopyOptions struct {
	Namespace string
	PVCName   string
	Filename  string
	SourceURL string
	Image     string
	// AlreadyMountedPVC is the claim currently mounted on the operator
	// (PCAP_ARTIFACT_PVC_NAME). When it matches PVCName, no Job is created.
	AlreadyMountedPVC string
	// LocalPath is the on-disk artifact path used for the already-mounted check.
	LocalPath string
}
