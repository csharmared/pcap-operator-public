package artifacts

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
)

// ResolveExporter builds a one-shot exporter for a capture's storage spec.
// default / empty → noop. scp → SSH exporter from Secret. pvc → handled separately.
func ResolveExporter(ctx context.Context, c client.Client, ns string, store *pcapv1alpha1.ArtifactStorageSpec) (Exporter, error) {
	if store == nil || store.Type == "" || store.Type == pcapv1alpha1.ArtifactStorageDefault {
		return noopExporter{}, nil
	}
	switch store.Type {
	case pcapv1alpha1.ArtifactStorageSCP:
		if store.SCP == nil || store.SCP.Host == "" {
			return nil, fmt.Errorf("storage.scp requires host")
		}
		port := "22"
		if store.SCP.Port > 0 {
			port = fmt.Sprintf("%d", store.SCP.Port)
		}
		remote := store.SCP.RemoteDir
		if remote == "" {
			remote = "/tmp/pcaps"
		}
		cfg := Config{
			Export:       ExportSCP,
			SCPHost:      store.SCP.Host,
			SCPUser:      store.SCP.User,
			SCPPort:      port,
			SCPRemoteDir: remote,
		}

		// Prefer Secret credentials; fall back to inline password (API materializes Secrets).
		if store.SCP.SecretName != "" {
			sec := &corev1.Secret{}
			if err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: store.SCP.SecretName}, sec); err != nil {
				return nil, fmt.Errorf("load scp secret %s/%s: %w", ns, store.SCP.SecretName, err)
			}
			keyBytes := sec.Data["ssh-privatekey"]
			pwBytes := sec.Data["password"]
			if len(keyBytes) == 0 && len(pwBytes) == 0 {
				return nil, fmt.Errorf("secret %s needs ssh-privatekey and/or password data keys", store.SCP.SecretName)
			}
			dir, err := os.MkdirTemp("", "pcap-scp-*")
			if err != nil {
				return nil, err
			}
			if len(keyBytes) > 0 {
				keyPath := filepath.Join(dir, "ssh-privatekey")
				if err := os.WriteFile(keyPath, keyBytes, 0o600); err != nil {
					_ = os.RemoveAll(dir)
					return nil, err
				}
				cfg.SCPPrivateKey = keyPath
			}
			if len(pwBytes) > 0 {
				cfg.SCPPassword = string(pwBytes)
			}
			if kh, ok := sec.Data["known_hosts"]; ok && len(kh) > 0 {
				khPath := filepath.Join(dir, "known_hosts")
				if err := os.WriteFile(khPath, kh, 0o600); err != nil {
					_ = os.RemoveAll(dir)
					return nil, err
				}
				cfg.SCPKnownHosts = khPath
			}
			exp, err := NewExporter(cfg)
			if err != nil {
				_ = os.RemoveAll(dir)
				return nil, err
			}
			return &tempKeyExporter{Exporter: exp, cleanup: dir}, nil
		}

		if pw := strings.TrimSpace(store.SCP.Password); pw != "" {
			cfg.SCPPassword = pw
			return NewExporter(cfg)
		}
		return nil, fmt.Errorf("storage.scp requires secretName or password")
	case pcapv1alpha1.ArtifactStoragePVC:
		return nil, fmt.Errorf("pvc export is handled by the API server job path")
	default:
		return nil, fmt.Errorf("unknown storage type %q", store.Type)
	}
}

type tempKeyExporter struct {
	Exporter
	cleanup string
}

func (t *tempKeyExporter) Export(ctx context.Context, localFile, remoteName string) (string, error) {
	defer func() { _ = os.RemoveAll(t.cleanup) }()
	return t.Exporter.Export(ctx, localFile, remoteName)
}

// FindCaptureByFilename returns the PacketCapture whose status.filename matches.
func FindCaptureByFilename(ctx context.Context, c client.Client, filename string) (*pcapv1alpha1.PacketCapture, error) {
	list := &pcapv1alpha1.PacketCaptureList{}
	if err := c.List(ctx, list); err != nil {
		return nil, err
	}
	base := filepath.Base(filename)
	for i := range list.Items {
		pc := &list.Items[i]
		if pc.Status.Filename == base || pc.Status.Filename == filename {
			return pc, nil
		}
	}
	return nil, fmt.Errorf("no capture found for filename %s", filename)
}

// NormalizeStorage fills defaults.
func NormalizeStorage(s *pcapv1alpha1.ArtifactStorageSpec) *pcapv1alpha1.ArtifactStorageSpec {
	if s == nil {
		return &pcapv1alpha1.ArtifactStorageSpec{Type: pcapv1alpha1.ArtifactStorageDefault}
	}
	out := s.DeepCopy()
	if out.Type == "" {
		out.Type = pcapv1alpha1.ArtifactStorageDefault
	}
	out.Type = pcapv1alpha1.ArtifactStorageType(strings.ToLower(string(out.Type)))
	return out
}
