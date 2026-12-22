// Code generated manually for bootstrap. DO NOT EDIT by hand unless regenerating.
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// DeepCopyInto copies the receiver into out.
func (in *PacketCapture) DeepCopyInto(out *PacketCapture) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	in.Spec.DeepCopyInto(&out.Spec)
	in.Status.DeepCopyInto(&out.Status)
}

// DeepCopy creates a new PacketCapture.
func (in *PacketCapture) DeepCopy() *PacketCapture {
	if in == nil {
		return nil
	}
	out := new(PacketCapture)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject implements runtime.Object.
func (in *PacketCapture) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *PacketCaptureList) DeepCopyInto(out *PacketCaptureList) {
	*out = *in
	out.TypeMeta = in.TypeMeta
	in.ListMeta.DeepCopyInto(&out.ListMeta)
	if in.Items != nil {
		in, out := &in.Items, &out.Items
		*out = make([]PacketCapture, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
}

// DeepCopy creates a new PacketCaptureList.
func (in *PacketCaptureList) DeepCopy() *PacketCaptureList {
	if in == nil {
		return nil
	}
	out := new(PacketCaptureList)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyObject implements runtime.Object.
func (in *PacketCaptureList) DeepCopyObject() runtime.Object {
	if c := in.DeepCopy(); c != nil {
		return c
	}
	return nil
}

// DeepCopyInto copies the receiver into out.
func (in *PacketCaptureSpec) DeepCopyInto(out *PacketCaptureSpec) {
	*out = *in
	in.Target.DeepCopyInto(&out.Target)
	if in.PacketCount != nil {
		in, out := &in.PacketCount, &out.PacketCount
		*out = new(int32)
		**out = **in
	}
	if in.Interfaces != nil {
		in, out := &in.Interfaces, &out.Interfaces
		*out = make([]string, len(*in))
		copy(*out, *in)
	}
	if in.SnapLen != nil {
		in, out := &in.SnapLen, &out.SnapLen
		*out = new(int32)
		**out = **in
	}
	if in.MaxFileBytes != nil {
		in, out := &in.MaxFileBytes, &out.MaxFileBytes
		*out = new(int64)
		**out = **in
	}
	if in.TTLSecondsAfterFinished != nil {
		in, out := &in.TTLSecondsAfterFinished, &out.TTLSecondsAfterFinished
		*out = new(int32)
		**out = **in
	}
	if in.Storage != nil {
		in, out := &in.Storage, &out.Storage
		*out = new(ArtifactStorageSpec)
		(*in).DeepCopyInto(*out)
	}
}

// DeepCopyInto copies ArtifactStorageSpec.
func (in *ArtifactStorageSpec) DeepCopyInto(out *ArtifactStorageSpec) {
	*out = *in
	if in.SCP != nil {
		in, out := &in.SCP, &out.SCP
		*out = new(ArtifactSCPSpec)
		**out = **in
	}
}

// DeepCopy creates a new ArtifactStorageSpec.
func (in *ArtifactStorageSpec) DeepCopy() *ArtifactStorageSpec {
	if in == nil {
		return nil
	}
	out := new(ArtifactStorageSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies ArtifactSCPSpec.
func (in *ArtifactSCPSpec) DeepCopyInto(out *ArtifactSCPSpec) {
	*out = *in
}

// DeepCopy creates a new ArtifactSCPSpec.
func (in *ArtifactSCPSpec) DeepCopy() *ArtifactSCPSpec {
	if in == nil {
		return nil
	}
	out := new(ArtifactSCPSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopy creates a new PacketCaptureSpec.
func (in *PacketCaptureSpec) DeepCopy() *PacketCaptureSpec {
	if in == nil {
		return nil
	}
	out := new(PacketCaptureSpec)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into out.
func (in *CaptureTarget) DeepCopyInto(out *CaptureTarget) {
	*out = *in
	if in.Pod != nil {
		in, out := &in.Pod, &out.Pod
		*out = new(PodTarget)
		**out = **in
	}
}

// DeepCopy creates a new CaptureTarget.
func (in *CaptureTarget) DeepCopy() *CaptureTarget {
	if in == nil {
		return nil
	}
	out := new(CaptureTarget)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into out.
func (in *PodTarget) DeepCopyInto(out *PodTarget) {
	*out = *in
}

// DeepCopy creates a new PodTarget.
func (in *PodTarget) DeepCopy() *PodTarget {
	if in == nil {
		return nil
	}
	out := new(PodTarget)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into out.
func (in *PacketCaptureStatus) DeepCopyInto(out *PacketCaptureStatus) {
	*out = *in
	if in.StartedAt != nil {
		in, out := &in.StartedAt, &out.StartedAt
		*out = (*in).DeepCopy()
	}
	if in.CompletedAt != nil {
		in, out := &in.CompletedAt, &out.CompletedAt
		*out = (*in).DeepCopy()
	}
	if in.Pipeline != nil {
		in, out := &in.Pipeline, &out.Pipeline
		*out = make([]PipelineStep, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
	if in.Artifacts != nil {
		in, out := &in.Artifacts, &out.Artifacts
		*out = make([]CaptureArtifact, len(*in))
		copy(*out, *in)
	}
	if in.Conditions != nil {
		in, out := &in.Conditions, &out.Conditions
		*out = make([]metav1.Condition, len(*in))
		for i := range *in {
			(*in)[i].DeepCopyInto(&(*out)[i])
		}
	}
}

// DeepCopy creates a new PacketCaptureStatus.
func (in *PacketCaptureStatus) DeepCopy() *PacketCaptureStatus {
	if in == nil {
		return nil
	}
	out := new(PacketCaptureStatus)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into out.
func (in *PipelineStep) DeepCopyInto(out *PipelineStep) {
	*out = *in
	if in.StartedAt != nil {
		in, out := &in.StartedAt, &out.StartedAt
		*out = (*in).DeepCopy()
	}
	if in.FinishedAt != nil {
		in, out := &in.FinishedAt, &out.FinishedAt
		*out = (*in).DeepCopy()
	}
}

// DeepCopy creates a new PipelineStep.
func (in *PipelineStep) DeepCopy() *PipelineStep {
	if in == nil {
		return nil
	}
	out := new(PipelineStep)
	in.DeepCopyInto(out)
	return out
}

// DeepCopyInto copies the receiver into out.
func (in *CaptureArtifact) DeepCopyInto(out *CaptureArtifact) {
	*out = *in
}

// DeepCopy creates a new CaptureArtifact.
func (in *CaptureArtifact) DeepCopy() *CaptureArtifact {
	if in == nil {
		return nil
	}
	out := new(CaptureArtifact)
	in.DeepCopyInto(out)
	return out
}
