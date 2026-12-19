package main

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/kubevirt/device-plugin-manager/pkg/dpm"
	"golang.org/x/net/context"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

type RockchipDevicePlugin struct {
	pluginapi.UnimplementedDevicePluginServer
	name string
}

func (dp *RockchipDevicePlugin) Start() error {
	return nil
}

// FindNPUs returns the accel device nodes of Rockchip NPUs driven by the
// upstream "rocket" driver (RK3588). The driver binds to the individual NPU
// cores and exposes them through a single accel device whose parent is the
// virtual "rknn" platform device.
func FindNPUs() []string {
	devices := []string{}
	if _, err := os.Stat("/sys/bus/platform/drivers/rocket"); err != nil {
		return devices
	}
	accels, _ := filepath.Glob("/sys/class/accel/accel*")
	for _, path := range accels {
		parent, err := filepath.EvalSymlinks(path + "/device")
		if err != nil {
			continue
		}
		if filepath.Base(parent) == "rknn" {
			devices = append(devices, "/dev/accel/"+filepath.Base(path))
		}
	}
	return devices
}

func (dp *RockchipDevicePlugin) ListAndWatch(e *pluginapi.Empty, s pluginapi.DevicePlugin_ListAndWatchServer) error {
	for {
		devs := []*pluginapi.Device{}
		for _, id := range FindNPUs() {
			dev := &pluginapi.Device{
				ID:     id,
				Health: pluginapi.Healthy,
			}
			devs = append(devs, dev)
		}
		if err := s.Send(&pluginapi.ListAndWatchResponse{Devices: devs}); err != nil {
			return err
		}
		time.Sleep(5 * time.Second)
	}
}

func (dp *RockchipDevicePlugin) Allocate(ctx context.Context, r *pluginapi.AllocateRequest) (*pluginapi.AllocateResponse, error) {
	responses := pluginapi.AllocateResponse{}
	for _, req := range r.ContainerRequests {
		response := pluginapi.ContainerAllocateResponse{}
		for _, id := range req.DevicesIds {
			log.Println("Allocating device: ", id)
			dev := &pluginapi.DeviceSpec{
				HostPath:      id,
				ContainerPath: id,
				Permissions:   "rw",
			}
			response.Devices = append(response.Devices, dev)
		}
		responses.ContainerResponses = append(responses.ContainerResponses, &response)
	}
	return &responses, nil
}

func (RockchipDevicePlugin) GetDevicePluginOptions(context.Context, *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{PreStartRequired: false, GetPreferredAllocationAvailable: false}, nil
}

func (RockchipDevicePlugin) PreStartContainer(context.Context, *pluginapi.PreStartContainerRequest) (*pluginapi.PreStartContainerResponse, error) {
	return nil, nil
}

func (dp *RockchipDevicePlugin) GetPreferredAllocation(ctx context.Context, r *pluginapi.PreferredAllocationRequest) (*pluginapi.PreferredAllocationResponse, error) {
	return nil, nil
}

type RockchipLister struct {
}

func (l RockchipLister) GetResourceNamespace() string {
	return "rockchip.com"
}

func (l RockchipLister) Discover(pluginListCh chan dpm.PluginNameList) {
	plugins := make(dpm.PluginNameList, 0)
	plugins = append(plugins, "npu")
	pluginListCh <- plugins
}

func (l RockchipLister) NewPlugin(name string) dpm.PluginInterface {
	return &RockchipDevicePlugin{
		name: name,
	}
}
