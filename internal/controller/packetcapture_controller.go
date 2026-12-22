package controller

import (
	"context"
	"fmt"
	"os"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	pcapv1alpha1 "github.com/pcap-lab/pcap-operator/api/v1alpha1"
	"github.com/pcap-lab/pcap-operator/internal/capture"
)

const (
	finalizerName   = "pcap.io/finalizer"
	defaultDuration = "60s"
	downloadPathFmt = "/api/v1/captures/%s/%s/download"
)

// PacketCaptureReconciler reconciles PacketCapture objects.
type PacketCaptureReconciler struct {
	client.Client
	Scheme         *runtime.Scheme
	CaptureImage   string
	DownloadBaseURL string
}

// +kubebuilder:rbac:groups=network.pcap.io,resources=packetcaptures,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=network.pcap.io,resources=packetcaptures/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=network.pcap.io,resources=packetcaptures/finalizers,verbs=update
// +kubebuilder:rbac:groups=batch,resources=jobs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=pods;nodes;persistentvolumeclaims,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups="",resources=pods/log,verbs=get;list

func (r *PacketCaptureReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	pc := &pcapv1alpha1.PacketCapture{}
	if err := r.Get(ctx, req.NamespacedName, pc); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	if !pc.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(pc, finalizerName) {
			controllerutil.RemoveFinalizer(pc, finalizerName)
			if err := r.Update(ctx, pc); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	if !controllerutil.ContainsFinalizer(pc, finalizerName) {
		controllerutil.AddFinalizer(pc, finalizerName)
		if err := r.Update(ctx, pc); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	if pc.Status.Phase == pcapv1alpha1.PhaseSucceeded || pc.Status.Phase == pcapv1alpha1.PhaseFailed {
		return ctrl.Result{}, nil
	}

	nodeName, err := r.resolveNode(ctx, pc)
	if err != nil {
		return ctrl.Result{}, r.fail(ctx, pc, err.Error())
	}

	if pc.Status.Phase == "" || pc.Status.Phase == pcapv1alpha1.PhasePending {
		now := metav1.Now()
		podName, podNS := filenamePodParts(pc)
		filename := capture.BuildFilename(nodeName, podName, podNS, pc.Spec.Target.Type, now.Time)
		pc.Status.Phase = pcapv1alpha1.PhasePending
		pc.Status.NodeName = nodeName
		pc.Status.Filename = filename
		pc.Status.Message = "Validating and scheduling capture"
		pc.Status.Pipeline = initialPipeline()
		setStep(&pc.Status, pcapv1alpha1.StepValidate, "Succeeded", "Target resolved to node "+nodeName)
		setStep(&pc.Status, pcapv1alpha1.StepSchedule, "Running", "Creating capture Job")
		if err := r.Status().Update(ctx, pc); err != nil {
			return ctrl.Result{}, err
		}
	}

	job, err := r.ensureJob(ctx, pc, nodeName)
	if err != nil {
		return ctrl.Result{}, r.fail(ctx, pc, "Failed to create capture Job: "+err.Error())
	}

	pc.Status.JobName = job.Name
	setStep(&pc.Status, pcapv1alpha1.StepSchedule, "Succeeded", "Job "+job.Name+" created")
	setStep(&pc.Status, pcapv1alpha1.StepCapture, "Running", "Capturing traffic")
	pc.Status.Phase = pcapv1alpha1.PhaseRunning
	if pc.Status.StartedAt == nil {
		now := metav1.Now()
		pc.Status.StartedAt = &now
	}
	pc.Status.Message = "Capture in progress"

	finished, succeeded := jobFinished(job)
	if !finished {
		if err := r.Status().Update(ctx, pc); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}

	now := metav1.Now()
	pc.Status.CompletedAt = &now

	if !succeeded {
		setStep(&pc.Status, pcapv1alpha1.StepCapture, "Failed", "Capture Job failed")
		pc.Status.Phase = pcapv1alpha1.PhaseFailed
		pc.Status.Message = "Capture Job failed"
		logger.Info("capture job failed", "job", job.Name)
		return ctrl.Result{}, r.Status().Update(ctx, pc)
	}

	setStep(&pc.Status, pcapv1alpha1.StepCapture, "Succeeded", "tcpdump finished")
	setStep(&pc.Status, pcapv1alpha1.StepUpload, "Succeeded", "Artifact written to PVC")
	setStep(&pc.Status, pcapv1alpha1.StepReady, "Succeeded", "Download ready")

	base := r.DownloadBaseURL
	if base == "" {
		base = os.Getenv("PCAP_DOWNLOAD_BASE_URL")
	}
	downloadURL := fmt.Sprintf("%s"+downloadPathFmt, base, pc.Namespace, pc.Name)

	scope := "node"
	if pc.Spec.Target.Type == pcapv1alpha1.TargetTypePod {
		scope = "pod"
	}

	pc.Status.Phase = pcapv1alpha1.PhaseSucceeded
	pc.Status.Message = "Capture completed"
	exportedTo := ""
	if len(pc.Status.Artifacts) > 0 {
		exportedTo = pc.Status.Artifacts[0].ExportedTo
	}
	pc.Status.Artifacts = []pcapv1alpha1.CaptureArtifact{{
		Filename:    pc.Status.Filename,
		DownloadURL: downloadURL,
		Ready:       true,
		Scope:       scope,
		ExportedTo:  exportedTo,
	}}

	if err := r.Status().Update(ctx, pc); err != nil {
		return ctrl.Result{}, err
	}
	logger.Info("capture succeeded", "filename", pc.Status.Filename)
	return ctrl.Result{}, nil
}

func (r *PacketCaptureReconciler) ensureJob(ctx context.Context, pc *pcapv1alpha1.PacketCapture, nodeName string) (*batchv1.Job, error) {
	jobName := fmt.Sprintf("pcap-%s", pc.Name)
	if len(jobName) > 63 {
		jobName = jobName[:63]
	}

	existing := &batchv1.Job{}
	err := r.Get(ctx, types.NamespacedName{Name: jobName, Namespace: pc.Namespace}, existing)
	if err == nil {
		return existing, nil
	}
	if !apierrors.IsNotFound(err) {
		return nil, err
	}

	duration := pc.Spec.Duration
	if duration == "" {
		duration = defaultDuration
	}
	snapLen := int32(65535)
	if pc.Spec.SnapLen != nil {
		snapLen = *pc.Spec.SnapLen
	}

	opt := capture.JobOptions{
		Image:        r.CaptureImage,
		NodeName:     nodeName,
		Filename:     pc.Status.Filename,
		Duration:     duration,
		Filter:       pc.Spec.Filter,
		Interfaces:   pc.Spec.Interfaces,
		PacketCount:  pc.Spec.PacketCount,
		SnapLen:      snapLen,
		TargetType:   pc.Spec.Target.Type,
		UploadURL:    "http://pcap-operator.pcap-system.svc/api/v1/upload",
	}
	if pc.Spec.MaxFileBytes != nil && *pc.Spec.MaxFileBytes > 0 {
		opt.MaxFileBytes = *pc.Spec.MaxFileBytes
	}
	if pc.Spec.Target.Type == pcapv1alpha1.TargetTypePod && pc.Spec.Target.Pod != nil {
		opt.PodNamespace = pc.Spec.Target.Pod.Namespace
		opt.PodName = pc.Spec.Target.Pod.Name
	}
	if opt.Filename == "" {
		podName, podNS := filenamePodParts(pc)
		opt.Filename = capture.BuildFilename(nodeName, podName, podNS, pc.Spec.Target.Type, time.Now())
		pc.Status.Filename = opt.Filename
	}

	job := capture.NewCaptureJob(pc, opt)
	if err := controllerutil.SetControllerReference(pc, job, r.Scheme); err != nil {
		return nil, err
	}
	if err := r.Create(ctx, job); err != nil {
		return nil, err
	}
	return job, nil
}

// filenamePodParts returns pod name and namespace for the artifact filename.
// Node captures use "-" for both segments.
func filenamePodParts(pc *pcapv1alpha1.PacketCapture) (podName, namespace string) {
	if pc.Spec.Target.Type == pcapv1alpha1.TargetTypePod && pc.Spec.Target.Pod != nil {
		return pc.Spec.Target.Pod.Name, pc.Spec.Target.Pod.Namespace
	}
	return "-", "-"
}

func (r *PacketCaptureReconciler) resolveNode(ctx context.Context, pc *pcapv1alpha1.PacketCapture) (string, error) {
	switch pc.Spec.Target.Type {
	case pcapv1alpha1.TargetTypeNode:
		if pc.Spec.Target.NodeName == "" {
			return "", fmt.Errorf("spec.target.nodeName is required for Node captures")
		}
		node := &corev1.Node{}
		if err := r.Get(ctx, types.NamespacedName{Name: pc.Spec.Target.NodeName}, node); err != nil {
			return "", fmt.Errorf("node %q not found: %w", pc.Spec.Target.NodeName, err)
		}
		return node.Name, nil
	case pcapv1alpha1.TargetTypePod:
		if pc.Spec.Target.Pod == nil || pc.Spec.Target.Pod.Name == "" || pc.Spec.Target.Pod.Namespace == "" {
			return "", fmt.Errorf("spec.target.pod.namespace and name are required for Pod captures")
		}
		pod := &corev1.Pod{}
		if err := r.Get(ctx, types.NamespacedName{
			Name:      pc.Spec.Target.Pod.Name,
			Namespace: pc.Spec.Target.Pod.Namespace,
		}, pod); err != nil {
			return "", fmt.Errorf("pod %s/%s not found: %w", pc.Spec.Target.Pod.Namespace, pc.Spec.Target.Pod.Name, err)
		}
		if pod.Spec.NodeName == "" {
			return "", fmt.Errorf("pod %s/%s is not scheduled yet", pc.Spec.Target.Pod.Namespace, pc.Spec.Target.Pod.Name)
		}
		return pod.Spec.NodeName, nil
	default:
		return "", fmt.Errorf("unsupported target type %q", pc.Spec.Target.Type)
	}
}

func (r *PacketCaptureReconciler) fail(ctx context.Context, pc *pcapv1alpha1.PacketCapture, msg string) error {
	pc.Status.Phase = pcapv1alpha1.PhaseFailed
	pc.Status.Message = msg
	now := metav1.Now()
	pc.Status.CompletedAt = &now
	_ = r.Status().Update(ctx, pc)
	return fmt.Errorf("%s", msg)
}

func initialPipeline() []pcapv1alpha1.PipelineStep {
	names := []pcapv1alpha1.PipelineStepName{
		pcapv1alpha1.StepValidate,
		pcapv1alpha1.StepSchedule,
		pcapv1alpha1.StepCapture,
		pcapv1alpha1.StepUpload,
		pcapv1alpha1.StepReady,
	}
	steps := make([]pcapv1alpha1.PipelineStep, len(names))
	for i, n := range names {
		steps[i] = pcapv1alpha1.PipelineStep{Name: n, Status: "Pending"}
	}
	return steps
}

func setStep(status *pcapv1alpha1.PacketCaptureStatus, name pcapv1alpha1.PipelineStepName, state, msg string) {
	now := metav1.Now()
	for i := range status.Pipeline {
		if status.Pipeline[i].Name == name {
			if status.Pipeline[i].StartedAt == nil && state != "Pending" {
				status.Pipeline[i].StartedAt = &now
			}
			status.Pipeline[i].Status = state
			status.Pipeline[i].Message = msg
			if state == "Succeeded" || state == "Failed" {
				status.Pipeline[i].FinishedAt = &now
			}
			return
		}
	}
	status.Pipeline = append(status.Pipeline, pcapv1alpha1.PipelineStep{
		Name:      name,
		Status:    state,
		Message:   msg,
		StartedAt: &now,
	})
}

func jobFinished(job *batchv1.Job) (finished bool, succeeded bool) {
	for _, c := range job.Status.Conditions {
		if c.Type == batchv1.JobComplete && c.Status == corev1.ConditionTrue {
			return true, true
		}
		if c.Type == batchv1.JobFailed && c.Status == corev1.ConditionTrue {
			return true, false
		}
	}
	return false, false
}

// SetupWithManager wires the controller.
func (r *PacketCaptureReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&pcapv1alpha1.PacketCapture{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}
