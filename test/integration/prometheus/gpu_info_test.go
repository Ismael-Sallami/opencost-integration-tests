package prometheus

// Description - Assert GPU Information

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/opencost/opencost-integration-tests/pkg/api"
	"github.com/opencost/opencost-integration-tests/pkg/prometheus"
)

// gpuInfo is one GPU seen for a container, either a DCGM series in
// Prometheus or an entry in /allocation.
type gpuInfo struct {
	Namespace string
	Pod       string
	Container string
	Device    string
	ModelName string
	UUID      string
}

func (g gpuInfo) key() string {
	return g.Namespace + "/" + g.Pod + "/" + g.Container
}

// compareGPUInfo checks that Prometheus and /allocation report the same
// containers, keyed by namespace, pod and container, and that the GPU in
// each allocation is one of the devices Prometheus saw for that container,
// with the same model. A container can have several DCGM series (one per
// GPU), so the Prometheus side keeps every device instead of the last row.
// It returns one message per problem, sorted so the output is stable.
func compareGPUInfo(promGPUs, allocGPUs []gpuInfo) []string {
	promByContainer := make(map[string]map[string]gpuInfo)
	for _, g := range promGPUs {
		if promByContainer[g.key()] == nil {
			promByContainer[g.key()] = make(map[string]gpuInfo)
		}
		promByContainer[g.key()][g.UUID] = g
	}
	allocByContainer := make(map[string]gpuInfo)
	for _, g := range allocGPUs {
		allocByContainer[g.key()] = g
	}

	var problems []string
	for key := range promByContainer {
		if _, ok := allocByContainer[key]; !ok {
			problems = append(problems, fmt.Sprintf("container %s is in Prometheus but not in /allocation", key))
		}
	}
	for key, alloc := range allocByContainer {
		devices, ok := promByContainer[key]
		if !ok {
			problems = append(problems, fmt.Sprintf("container %s is in /allocation but not in Prometheus", key))
			continue
		}
		device, ok := devices[alloc.UUID]
		if !ok {
			problems = append(problems, fmt.Sprintf("container %s: /allocation UUID %s is not among its Prometheus devices", key, alloc.UUID))
			continue
		}
		if device.ModelName != alloc.ModelName {
			problems = append(problems, fmt.Sprintf("container %s: Prometheus model %s != /allocation model %s", key, device.ModelName, alloc.ModelName))
		}
	}
	sort.Strings(problems)
	return problems
}

func TestGPUInfo(t *testing.T) {
	apiObj := api.NewAPI()

	testCases := []struct {
		name       string
		window     string
		aggregate  string
		accumulate string
	}{
		{
			name:       "Yesterday",
			window:     "24h",
			aggregate:  "namespace,pod,container",
			accumulate: "false",
		},
	}

	t.Logf("testCases: %v", testCases)

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {

			client := prometheus.NewClient()

			queryEnd := time.Now().UTC().Truncate(time.Hour).Add(time.Hour)
			endTime := queryEnd.Unix()

			////////////////////////////////////////////////////////////////////////////
			// GPU Info
			// avg(<avg_over_time of the decoder metric under either name>)
			// by
			// (container, pod, namespace, device, modelName, UUID)
			// See prometheus.DCGMDecoderAvgOverTime.
			////////////////////////////////////////////////////////////////////////////
			promQuery := fmt.Sprintf(`avg(%s) by (container, pod, namespace, device, modelName, UUID)`, prometheus.DCGMDecoderAvgOverTime(`{container!=""}`, tc.window))

			promResponse, err := client.RunRawPromQLQuery(promQuery, &endTime, t)
			if err != nil {
				t.Fatalf("Error while calling Prometheus API %v", err)
			}

			var promGPUs []gpuInfo
			for _, promResponseItem := range promResponse.Data.Result {
				promGPUs = append(promGPUs, gpuInfo{
					Namespace: promResponseItem.Metric.Namespace,
					Pod:       promResponseItem.Metric.Pod,
					Container: promResponseItem.Metric.Container,
					Device:    promResponseItem.Metric.Device,
					ModelName: promResponseItem.Metric.ModelName,
					UUID:      promResponseItem.Metric.UUID,
				})
			}

			/////////////////////////////////////////////
			// API Client
			/////////////////////////////////////////////

			apiResponse, err := apiObj.GetAllocation(api.AllocationRequest{
				Window:     tc.window,
				Aggregate:  tc.aggregate,
				Accumulate: tc.accumulate,
			})

			if err != nil {
				t.Fatalf("Error while calling Allocation API %v", err)
			}
			if apiResponse.Code != 200 {
				t.Errorf("API returned non-200 code")
			}

			var allocGPUs []gpuInfo
			for _, allocationResponseItem := range apiResponse.Data[0] {
				_, ok := allocationResponseItem.Properties.Labels["nvidia_com_gpu_count"]
				if !ok {
					continue
				}
				// Is there a better way to check if GPU's were assigned to a pod?
				if allocationResponseItem.GPUAllocation.GPUDevice == "" {
					continue
				}
				allocGPUs = append(allocGPUs, gpuInfo{
					Namespace: allocationResponseItem.Properties.Namespace,
					Pod:       allocationResponseItem.Properties.Pod,
					Container: allocationResponseItem.Properties.Container,
					Device:    allocationResponseItem.GPUAllocation.GPUDevice,
					ModelName: allocationResponseItem.GPUAllocation.GPUModel,
					UUID:      allocationResponseItem.GPUAllocation.GPUUUID,
				})
			}

			if len(promGPUs) == 0 && len(allocGPUs) == 0 {
				t.Skipf("No DCGM series in Prometheus and no GPU containers in /allocation for window %s", tc.window)
			}

			for _, problem := range compareGPUInfo(promGPUs, allocGPUs) {
				t.Errorf("  - [Fail] %s", problem)
			}
		})
	}
}
