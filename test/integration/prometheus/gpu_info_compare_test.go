package prometheus

import (
	"slices"
	"testing"
)

func TestCompareGPUInfo(t *testing.T) {
	live := gpuInfo{Namespace: "video", Pod: "live", Container: "worker", ModelName: "NVIDIA L4", UUID: "GPU-a"}
	batch := gpuInfo{Namespace: "video", Pod: "batch", Container: "worker", ModelName: "NVIDIA L4", UUID: "GPU-b"}
	inferA := gpuInfo{Namespace: "team-a", Pod: "infer", Container: "worker", ModelName: "NVIDIA L4", UUID: "GPU-c"}
	inferB := gpuInfo{Namespace: "team-b", Pod: "infer", Container: "worker", ModelName: "NVIDIA L4", UUID: "GPU-d"}
	second := gpuInfo{Namespace: "video", Pod: "batch", Container: "worker", ModelName: "NVIDIA L4", UUID: "GPU-e"}
	otherModel := batch
	otherModel.ModelName = "NVIDIA A100"
	otherUUID := batch
	otherUUID.UUID = "GPU-z"

	tests := []struct {
		name  string
		prom  []gpuInfo
		alloc []gpuInfo
		want  int
	}{
		{"all match", []gpuInfo{live, batch}, []gpuInfo{live, batch}, 0},
		// Same container name in two pods: a missing pod must be caught
		// whatever order Prometheus returns the rows in.
		{"missing pod, prometheus order 1", []gpuInfo{live, batch}, []gpuInfo{batch}, 1},
		{"missing pod, prometheus order 2", []gpuInfo{batch, live}, []gpuInfo{batch}, 1},
		// Same pod and container name in two namespaces.
		{"missing namespace", []gpuInfo{inferA, inferB}, []gpuInfo{inferB}, 1},
		{"only in allocation", []gpuInfo{batch}, []gpuInfo{live, batch}, 1},
		// A container with two GPUs has two series; /allocation reports one.
		{"two devices, allocation reports first", []gpuInfo{batch, second}, []gpuInfo{batch}, 0},
		{"two devices, allocation reports second", []gpuInfo{batch, second}, []gpuInfo{second}, 0},
		{"model mismatch", []gpuInfo{batch}, []gpuInfo{otherModel}, 1},
		{"uuid not among devices", []gpuInfo{batch}, []gpuInfo{otherUUID}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compareGPUInfo(tt.prom, tt.alloc)
			if len(got) != tt.want {
				t.Fatalf("compareGPUInfo() = %q, want %d problems", got, tt.want)
			}
			if !slices.IsSorted(got) {
				t.Fatalf("problems not sorted: %q", got)
			}
		})
	}
}
