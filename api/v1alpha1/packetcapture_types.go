package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TargetType is the capture scope.
// +kubebuilder:validation:Enum=Node;Pod
type TargetType string

const (
	TargetTypeNode TargetType = "Node"
	TargetTypePod  TargetType = "Pod"
)

// PacketCapturePhase is the high-level lifecycle phase.
type PacketCapturePhase string

const (
	PhasePending   PacketCapturePhase = "Pending"
	PhaseRunning   PacketCapturePhase = "Running"
	PhaseSucceeded PacketCapturePhase = "Succeeded"
	PhaseFailed    PacketCapturePhase = "Failed"
)

// PipelineStepName identifies a workflow step.
type PipelineStepName string

const (
	StepValidate PipelineStepName = "Validate"
	StepSchedule PipelineStepName = "Schedule"
	StepCapture  PipelineStepName = "Capture"
	StepUpload   PipelineStepName = "Upload"
	StepReady    PipelineStepName = "Ready"
)

// PacketCaptureSpec defines the desired capture.
type PacketCaptureSpec struct {
	// Target selects what to capture (node or pod).
	Target CaptureTarget `json:"target"`

	// Duration of the capture (e.g. "30s", "5m"). Defaults to 60s.
	// +optional
	Duration string `json:"duration,omitempty"`

	// PacketCount stops after N packets if set (overrides or combines with duration).
	// +optional
	PacketCount *int32 `json:"packetCount,omitempty"`

	// Filter is a BPF expression (tcpdump -f).
	// +optional
	Filter string `json:"filter,omitempty"`

	// Interfaces limits capture to named interfaces. Empty = default primary.
	// +optional
	Interfaces []string `json:"interfaces,omitempty"`

	// SnapLen is max bytes per packet (tcpdump -s). Default 65535.
	// +optional
	SnapLen *int32 `json:"snapLen,omitempty"`

	// MaxFileBytes stops the capture early when the pcap file reaches this size.
	// Combined with Duration (whichever comes first).
	// +optional
	MaxFileBytes *int64 `json:"maxFileBytes,omitempty"`

	// TTLSecondsAfterFinished cleans up Job/artifacts after success. Default 3600.
	// +optional
	TTLSecondsAfterFinished *int32 `json:"ttlSecondsAfterFinished,omitempty"`

	// Storage selects where the finished pcap should be kept / exported.
	// default = operator local /artifacts; pvc = copy into a PVC; scp = copy to a remote host.
	// +optional
	Storage *ArtifactStorageSpec `json:"storage,omitempty"`
}

// ArtifactStorageType is the capture artifact destination.
// +kubebuilder:validation:Enum=default;pvc;scp
type ArtifactStorageType string

const (
	ArtifactStorageDefault ArtifactStorageType = "default"
	ArtifactStoragePVC     ArtifactStorageType = "pvc"
	ArtifactStorageSCP     ArtifactStorageType = "scp"
)

// ArtifactStorageSpec configures per-capture artifact destination.
type ArtifactStorageSpec struct {
	// Type is default, pvc, or scp. Empty means default.
	// +optional
	Type ArtifactStorageType `json:"type,omitempty"`

	// PVCName is required when Type=pvc (PVC in the same namespace as the capture).
	// +optional
	PVCName string `json:"pvcName,omitempty"`

	// SCP is required when Type=scp.
	// +optional
	SCP *ArtifactSCPSpec `json:"scp,omitempty"`
}

// ArtifactSCPSpec copies the pcap to a remote host over SCP.
// Prefer SecretName (keys: ssh-privatekey and/or password, optional known_hosts).
// Password may be sent via the dashboard API for temporary access; the API
// materializes an ephemeral Secret and clears Password before persisting the CR.
type ArtifactSCPSpec struct {
	Host string `json:"host"`
	// +optional
	User string `json:"user,omitempty"`
	// +optional
	Port int32 `json:"port,omitempty"`
	// RemoteDir is the destination directory on the remote host.
	// +optional
	RemoteDir string `json:"remoteDir,omitempty"`
	// SecretName references a Secret in the capture namespace (ssh-privatekey and/or password).
	// +optional
	SecretName string `json:"secretName,omitempty"`
	// Password is API-only temporary SSH auth when SecretName is empty.
	// Never leave this set on a persisted CR — the dashboard strips it.
	// +optional
	Password string `json:"password,omitempty"`
}

// CaptureTarget identifies a node or pod.
type CaptureTarget struct {
	// Type is Node or Pod.
	Type TargetType `json:"type"`

	// NodeName is required for Node captures; for Pod captures it is resolved from the pod.
	// +optional
	NodeName string `json:"nodeName,omitempty"`

	// Pod identifies a pod target (required when type=Pod).
	// +optional
	Pod *PodTarget `json:"pod,omitempty"`
}

// PodTarget selects a single pod.
type PodTarget struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

// PacketCaptureStatus is the observed state.
type PacketCaptureStatus struct {
	// Phase is Pending, Running, Succeeded, or Failed.
	// +optional
	Phase PacketCapturePhase `json:"phase,omitempty"`

	// Message is a human-readable summary.
	// +optional
	Message string `json:"message,omitempty"`

	// NodeName is the node where capture ran.
	// +optional
	NodeName string `json:"nodeName,omitempty"`

	// JobName is the capture Job created for this CR.
	// +optional
	JobName string `json:"jobName,omitempty"`

	// Filename is the primary artifact name:
	// <nodename>_<podname>_<namespace>_<timestamp>_<node|pod>.pcap
	// Node captures use "-" for podname and namespace.
	// +optional
	Filename string `json:"filename,omitempty"`

	// StartedAt is when capture began.
	// +optional
	StartedAt *metav1.Time `json:"startedAt,omitempty"`

	// CompletedAt is when capture finished.
	// +optional
	CompletedAt *metav1.Time `json:"completedAt,omitempty"`

	// Pipeline reports step-by-step progress.
	// +optional
	Pipeline []PipelineStep `json:"pipeline,omitempty"`

	// Artifacts lists downloadable pcaps.
	// +optional
	Artifacts []CaptureArtifact `json:"artifacts,omitempty"`

	// Conditions follow standard Kubernetes conventions.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// PipelineStep is one stage of the capture workflow.
type PipelineStep struct {
	Name       PipelineStepName   `json:"name"`
	Status     string             `json:"status"` // Pending, Running, Succeeded, Failed, Skipped
	Message    string             `json:"message,omitempty"`
	StartedAt  *metav1.Time       `json:"startedAt,omitempty"`
	FinishedAt *metav1.Time       `json:"finishedAt,omitempty"`
}

// CaptureArtifact is a downloadable pcap file.
type CaptureArtifact struct {
	Filename    string `json:"filename"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
	DownloadURL string `json:"downloadURL,omitempty"`
	Ready       bool   `json:"ready"`
	// Scope is "node" or "pod" (matches filename suffix).
	Scope string `json:"scope,omitempty"`
	// ExportedTo is a remote/PVC location when storage export succeeded.
	// +optional
	ExportedTo string `json:"exportedTo,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=pcap;pcaps
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Node",type=string,JSONPath=`.status.nodeName`
// +kubebuilder:printcolumn:name="Filename",type=string,JSONPath=`.status.filename`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// PacketCapture is the Schema for the packetcaptures API.
type PacketCapture struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   PacketCaptureSpec   `json:"spec,omitempty"`
	Status PacketCaptureStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// PacketCaptureList contains a list of PacketCapture.
type PacketCaptureList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []PacketCapture `json:"items"`
}

func init() {
	SchemeBuilder.Register(&PacketCapture{}, &PacketCaptureList{})
}
