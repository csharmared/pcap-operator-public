package capture

import (
	"fmt"
	"strconv"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
)

const (
	LabelManagedBy   = "app.kubernetes.io/managed-by"
	LabelCaptureName = "pcap.io/capture-name"
	LabelCaptureUID  = "pcap.io/capture-uid"
	ManagedByValue   = "pcap-operator"

	DefaultCaptureImage = "image-registry.openshift-image-registry.svc:5000/pcap-system/pcap-capture:latest"
	ArtifactsMountPath  = "/artifacts"
	// HostRootMountPath mirrors oc debug node's /host mount (KB 4569211 / 5074041).
	HostRootMountPath = "/host"
	DefaultUploadURL  = "http://pcap-operator.pcap-system.svc/api/v1/upload"
)

// JobOptions configures the capture Job.
type JobOptions struct {
	Image          string
	ServiceAccount string
	NodeName       string
	Filename       string
	Duration       string
	Filter         string
	Interfaces     []string
	PacketCount    *int32
	SnapLen        int32
	MaxFileBytes   int64
	TargetType     pcapv1alpha1.TargetType
	PodNamespace   string
	PodName        string
	UploadURL      string
}

// NewCaptureJob builds a privileged Job that runs tcpdump and writes the pcap.
func NewCaptureJob(pc *pcapv1alpha1.PacketCapture, opt JobOptions) *batchv1.Job {
	if opt.Image == "" {
		opt.Image = DefaultCaptureImage
	}
	if opt.ServiceAccount == "" {
		opt.ServiceAccount = "pcap-capture"
	}
	if opt.Duration == "" {
		opt.Duration = "60s"
	}
	if opt.SnapLen <= 0 {
		opt.SnapLen = 65535
	}
	if opt.UploadURL == "" {
		opt.UploadURL = DefaultUploadURL
	}

	env := []corev1.EnvVar{
		{Name: "PCAP_FILENAME", Value: opt.Filename},
		{Name: "PCAP_DURATION", Value: opt.Duration},
		{Name: "PCAP_FILTER", Value: opt.Filter},
		{Name: "PCAP_IFACES", Value: strings.Join(opt.Interfaces, ",")},
		{Name: "PCAP_SNAPLEN", Value: strconv.Itoa(int(opt.SnapLen))},
		{Name: "PCAP_TARGET_TYPE", Value: string(opt.TargetType)},
		{Name: "PCAP_NODE_NAME", Value: opt.NodeName},
		{Name: "PCAP_ARTIFACTS_DIR", Value: ArtifactsMountPath},
		{Name: "PCAP_UPLOAD_URL", Value: opt.UploadURL},
		{Name: "HOST_ROOT", Value: HostRootMountPath},
	}
	if opt.PacketCount != nil {
		env = append(env, corev1.EnvVar{Name: "PCAP_PACKET_COUNT", Value: strconv.Itoa(int(*opt.PacketCount))})
	}
	if opt.MaxFileBytes > 0 {
		env = append(env, corev1.EnvVar{Name: "PCAP_MAX_BYTES", Value: strconv.FormatInt(opt.MaxFileBytes, 10)})
	}
	if opt.TargetType == pcapv1alpha1.TargetTypePod {
		env = append(env,
			corev1.EnvVar{Name: "PCAP_POD_NAMESPACE", Value: opt.PodNamespace},
			corev1.EnvVar{Name: "PCAP_POD_NAME", Value: opt.PodName},
		)
	}

	volumes := []corev1.Volume{
		{
			Name: "artifacts",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			},
		},
		{
			// Full host root like oc debug node → /host (needed for chroot + crictl).
			Name: "host-root",
			VolumeSource: corev1.VolumeSource{
				HostPath: &corev1.HostPathVolumeSource{
					Path: "/",
					Type: ptr.To(corev1.HostPathDirectory),
				},
			},
		},
	}

	mounts := []corev1.VolumeMount{
		{Name: "artifacts", MountPath: ArtifactsMountPath},
		{Name: "host-root", MountPath: HostRootMountPath, ReadOnly: true},
	}

	privileged := true
	jobName := fmt.Sprintf("pcap-%s", pc.Name)
	if len(jobName) > 63 {
		jobName = jobName[:63]
	}

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobName,
			Namespace: pc.Namespace,
			Labels: map[string]string{
				LabelManagedBy:   ManagedByValue,
				LabelCaptureName: pc.Name,
				LabelCaptureUID:  string(pc.UID),
			},
		},
		Spec: batchv1.JobSpec{
			BackoffLimit:            ptr.To(int32(1)),
			TTLSecondsAfterFinished: pc.Spec.TTLSecondsAfterFinished,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						LabelManagedBy:   ManagedByValue,
						LabelCaptureName: pc.Name,
					},
				},
				Spec: corev1.PodSpec{
					ServiceAccountName: opt.ServiceAccount,
					RestartPolicy:      corev1.RestartPolicyNever,
					NodeName:           opt.NodeName,
					HostNetwork:        true,
					HostPID:            true,
					// Required so hostNetwork pods can resolve cluster Services (upload URL).
					DNSPolicy: corev1.DNSClusterFirstWithHostNet,
					Tolerations: []corev1.Toleration{
						{Operator: corev1.TolerationOpExists},
					},
					Containers: []corev1.Container{
						{
							Name:            "capture",
							Image:           opt.Image,
							ImagePullPolicy: corev1.PullAlways,
							Env:             env,
							SecurityContext: &corev1.SecurityContext{
								Privileged: &privileged,
								Capabilities: &corev1.Capabilities{
									Add: []corev1.Capability{"NET_ADMIN", "NET_RAW", "SYS_ADMIN", "SYS_PTRACE"},
								},
							},
							VolumeMounts: mounts,
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("50m"),
									corev1.ResourceMemory: resource.MustParse("64Mi"),
								},
								Limits: corev1.ResourceList{
									corev1.ResourceCPU:    resource.MustParse("500m"),
									corev1.ResourceMemory: resource.MustParse("256Mi"),
								},
							},
						},
					},
					Volumes: volumes,
				},
			},
		},
	}
}
