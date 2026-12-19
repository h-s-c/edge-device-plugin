package main

import (
	"log"
	"path/filepath"
	"strings"
	"time"

	"github.com/kubevirt/device-plugin-manager/pkg/dpm"
	"golang.org/x/net/context"
	pluginapi "k8s.io/kubelet/pkg/apis/deviceplugin/v1beta1"
)

// DRMResource is a resource backed by DRM render nodes whose kernel driver
// satisfies Match. Match is given the resolved sysfs path of the driver the
// render node's parent device is bound to.
type DRMResource struct {
	Namespace string
	Name      string
	Match     func(driver string) bool
}

func matchDriverName(names ...string) func(string) bool {
	return func(driver string) bool {
		for _, name := range names {
			if filepath.Base(driver) == name {
				return true
			}
		}
		return false
	}
}

var DRMResources = []DRMResource{
	// ARM Mali GPUs: Utgard (lima), Midgard/Bifrost (panfrost), Valhall CSF (panthor)
	{Namespace: "arm.com", Name: "gpu", Match: matchDriverName("lima", "panfrost", "panthor")},
}

// FindDRMDevices returns the render nodes whose driver matches.
func FindDRMDevices(match func(string) bool) []string {
	devices := []string{}
	nodes, _ := filepath.Glob("/sys/class/drm/renderD*")
	for _, path := range nodes {
		driver, err := filepath.EvalSymlinks(path + "/device/driver")
		if err != nil {
			continue
		}
		if match(driver) {
			devices = append(devices, "/dev/dri/"+filepath.Base(path))
		}
	}
	return devices
}

// DRMDeviceNodes returns the render node and the card nodes of the same device.
func DRMDeviceNodes(renderNode string) []string {
	nodes := []string{renderNode}
	cards, _ := filepath.Glob("/sys/class/drm/" + filepath.Base(renderNode) + "/device/drm/card*")
	for _, card := range cards {
		if !strings.Contains(filepath.Base(card), "-") {
			nodes = append(nodes, "/dev/dri/"+filepath.Base(card))
		}
	}
	return nodes
}

type DRMDevicePlugin struct {
	pluginapi.UnimplementedDevicePluginServer
	resource DRMResource
}

func (dp *DRMDevicePlugin) Start() error {
	return nil
}

func (dp *DRMDevicePlugin) ListAndWatch(e *pluginapi.Empty, s pluginapi.DevicePlugin_ListAndWatchServer) error {
	for {
		devs := []*pluginapi.Device{}
		for _, id := range FindDRMDevices(dp.resource.Match) {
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

func (dp *DRMDevicePlugin) Allocate(ctx context.Context, r *pluginapi.AllocateRequest) (*pluginapi.AllocateResponse, error) {
	responses := pluginapi.AllocateResponse{}
	for _, req := range r.ContainerRequests {
		response := pluginapi.ContainerAllocateResponse{}
		for _, id := range req.DevicesIds {
			log.Println("Allocating device: ", id)
			for _, node := range DRMDeviceNodes(id) {
				dev := &pluginapi.DeviceSpec{
					HostPath:      node,
					ContainerPath: node,
					Permissions:   "rw",
				}
				response.Devices = append(response.Devices, dev)
			}
		}
		responses.ContainerResponses = append(responses.ContainerResponses, &response)
	}
	return &responses, nil
}

func (DRMDevicePlugin) GetDevicePluginOptions(context.Context, *pluginapi.Empty) (*pluginapi.DevicePluginOptions, error) {
	return &pluginapi.DevicePluginOptions{PreStartRequired: false, GetPreferredAllocationAvailable: false}, nil
}

func (DRMDevicePlugin) PreStartContainer(context.Context, *pluginapi.PreStartContainerRequest) (*pluginapi.PreStartContainerResponse, error) {
	return nil, nil
}

func (dp *DRMDevicePlugin) GetPreferredAllocation(ctx context.Context, r *pluginapi.PreferredAllocationRequest) (*pluginapi.PreferredAllocationResponse, error) {
	return nil, nil
}

// DRMLister serves every DRMResource of one namespace.
type DRMLister struct {
	namespace string
}

func (l DRMLister) GetResourceNamespace() string {
	return l.namespace
}

func (l DRMLister) Discover(pluginListCh chan dpm.PluginNameList) {
	plugins := make(dpm.PluginNameList, 0)
	for _, res := range DRMResources {
		if res.Namespace == l.namespace {
			plugins = append(plugins, res.Name)
		}
	}
	pluginListCh <- plugins
}

func (l DRMLister) NewPlugin(name string) dpm.PluginInterface {
	for _, res := range DRMResources {
		if res.Namespace == l.namespace && res.Name == name {
			return &DRMDevicePlugin{resource: res}
		}
	}
	return nil
}

// DRMNamespaces returns the distinct namespaces of DRMResources.
func DRMNamespaces() []string {
	namespaces := []string{}
	seen := map[string]bool{}
	for _, res := range DRMResources {
		if !seen[res.Namespace] {
			seen[res.Namespace] = true
			namespaces = append(namespaces, res.Namespace)
		}
	}
	return namespaces
}
