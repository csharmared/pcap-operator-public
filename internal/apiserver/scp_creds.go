package apiserver

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
	"github.com/pcap-lab/pcap-operator/internal/artifacts"
)

const ephemeralSCPLabel = "pcap.io/ephemeral-scp"

// prepareStorageSpec validates storage and converts inline SCP passwords into
// ephemeral Secrets so plaintext passwords are not stored on the PacketCapture CR.
func (s *Server) prepareStorageSpec(ctx context.Context, ns, captureName string, store *pcapv1alpha1.ArtifactStorageSpec) error {
	if store == nil {
		return nil
	}
	norm := artifacts.NormalizeStorage(store)
	*store = *norm
	switch store.Type {
	case pcapv1alpha1.ArtifactStorageDefault, "":
		store.Type = pcapv1alpha1.ArtifactStorageDefault
		store.PVCName = ""
		store.SCP = nil
		return nil
	case pcapv1alpha1.ArtifactStoragePVC:
		if strings.TrimSpace(store.PVCName) == "" {
			return fmt.Errorf("storage.pvc requires pvcName")
		}
		store.SCP = nil
		return nil
	case pcapv1alpha1.ArtifactStorageSCP:
		if store.SCP == nil || strings.TrimSpace(store.SCP.Host) == "" {
			return fmt.Errorf("storage.scp requires host")
		}
		pw := strings.TrimSpace(store.SCP.Password)
		store.SCP.Password = "" // never persist on the CR
		if store.SCP.SecretName != "" {
			return nil
		}
		if pw == "" {
			return fmt.Errorf("storage.scp requires secretName or password")
		}
		secName, err := s.ensureEphemeralSCPPasswordSecret(ctx, ns, captureName, pw)
		if err != nil {
			return err
		}
		store.SCP.SecretName = secName
		return nil
	default:
		return fmt.Errorf("unknown storage type %q", store.Type)
	}
}

func (s *Server) ensureEphemeralSCPPasswordSecret(ctx context.Context, ns, captureName, password string) (string, error) {
	base := "pcap-scp-pw-" + captureName
	if len(base) > 63 {
		base = base[:63]
		base = strings.TrimRight(base, "-")
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      base,
			Namespace: ns,
			Labels: map[string]string{
				"app.kubernetes.io/name":       "pcap-operator",
				"app.kubernetes.io/component":  "artifact-export",
				ephemeralSCPLabel:              "true",
				"pcap.io/capture":              captureName,
			},
		},
		Type: corev1.SecretTypeOpaque,
		StringData: map[string]string{
			"password": password,
		},
	}
	existing := &corev1.Secret{}
	err := s.Client.Get(ctx, types.NamespacedName{Namespace: ns, Name: base}, existing)
	if apierrors.IsNotFound(err) {
		if err := s.Client.Create(ctx, sec); err != nil {
			return "", fmt.Errorf("create ephemeral scp secret: %w", err)
		}
		return base, nil
	}
	if err != nil {
		return "", err
	}
	existing.StringData = map[string]string{"password": password}
	if existing.Labels == nil {
		existing.Labels = map[string]string{}
	}
	existing.Labels[ephemeralSCPLabel] = "true"
	existing.Labels["app.kubernetes.io/name"] = "pcap-operator"
	existing.Labels["pcap.io/capture"] = captureName
	if err := s.Client.Update(ctx, existing); err != nil {
		return "", fmt.Errorf("update ephemeral scp secret: %w", err)
	}
	return base, nil
}
