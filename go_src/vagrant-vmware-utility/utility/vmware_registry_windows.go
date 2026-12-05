// Copyright IBM Corp. 2021, 2025
// SPDX-License-Identifier: MPL-2.0

package utility

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"
)

// Root registry path for VMware products
const VMWARE_REGISTRY_PATH = `SOFTWARE\VMware, Inc.`

// Product used when the registry does not provide a Core value
const VMWARE_DEFAULT_PRODUCT = `VMware Workstation`

// Information about the VMware installation found in the registry,
// including which registry view (64-bit or 32-bit) it was found in.
type VmwareRegistryInstall struct {
	// Registry view flag (registry.WOW64_64KEY or registry.WOW64_32KEY)
	View        uint32
	Product     string
	Version     string
	InstallPath string
}

func (i *VmwareRegistryInstall) ViewName() string {
	if i.View == registry.WOW64_64KEY {
		return "64-bit"
	}
	return "32-bit"
}

// Is32Bit returns true when the installation data lives in the
// 32-bit (WOW6432Node) registry view.
func (i *VmwareRegistryInstall) Is32Bit() bool {
	return i.View == registry.WOW64_32KEY
}

var (
	vmwareRegistryOnce    sync.Once
	vmwareRegistryInstall *VmwareRegistryInstall
	vmwareRegistryErr     error
)

// VmwareRegistry locates the active VMware installation in the registry.
//
// Older VMware Workstation releases were 32-bit and stored their data in
// the 32-bit registry view (WOW6432Node). Workstation 26 and newer are
// 64-bit and store their data (including the VMnetLib network
// configuration) in the native 64-bit view, while an upgrade can leave
// stale data behind in the 32-bit view. Both views are inspected and the
// newest installation that exists on disk is used. The result is cached
// for the life of the process.
func VmwareRegistry() (*VmwareRegistryInstall, error) {
	vmwareRegistryOnce.Do(func() {
		vmwareRegistryInstall, vmwareRegistryErr = detectVmwareRegistry()
	})
	return vmwareRegistryInstall, vmwareRegistryErr
}

// VmwareRegistryAccess adds the registry view flag of the active VMware
// installation to the given access mask. If no installation can be
// detected it falls back to the legacy behavior (32-bit view on amd64).
func VmwareRegistryAccess(access uint32) uint32 {
	install, err := VmwareRegistry()
	if err != nil || install == nil {
		if runtime.GOARCH == "amd64" {
			return access | registry.WOW64_32KEY
		}
		return access
	}
	return access | install.View
}

// VmwareRegistryRawPath converts a registry path relative to the
// SOFTWARE root (as used with registry view flags) into the raw path
// where the key physically lives. This is required by tools which do
// not use registry view flags (like the .NET registry API used by the
// ownership script).
func VmwareRegistryRawPath(path string) string {
	install, err := VmwareRegistry()
	if err == nil && install != nil && !install.Is32Bit() {
		return path
	}
	if err != nil && runtime.GOARCH != "amd64" {
		return path
	}
	return strings.Replace(path, `SOFTWARE`, `SOFTWARE\WOW6432Node`, 1)
}

func detectVmwareRegistry() (*VmwareRegistryInstall, error) {
	candidates := []*VmwareRegistryInstall{}
	errs := []string{}
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		install, err := readVmwareRegistryView(view)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		candidates = append(candidates, install)
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("failed to locate VMware installation in registry: %s",
			strings.Join(errs, "; "))
	}

	// Prefer installations whose install directory actually exists
	valid := []*VmwareRegistryInstall{}
	for _, c := range candidates {
		if c.InstallPath == "" {
			continue
		}
		if _, err := os.Stat(c.InstallPath); err == nil {
			valid = append(valid, c)
		}
	}
	if len(valid) == 0 {
		valid = candidates
	}

	// Choose the newest version. When both views report the same
	// version, use the architecture of the installed binaries to decide.
	best := valid[0]
	for _, c := range valid[1:] {
		switch compareVersions(c.Version, best.Version) {
		case 1:
			best = c
		case 0:
			if c.View == preferredVmwareView(c.InstallPath) {
				best = c
			}
		}
	}
	return best, nil
}

// Determines the preferred registry view based on the architecture of
// the installed VMware binaries. A 64-bit product (Workstation 26+) uses
// the 64-bit view. Otherwise the legacy 32-bit view is used, which
// matches the behavior of previous utility releases.
func preferredVmwareView(installPath string) uint32 {
	for _, exe := range []string{"vmware.exe", "vmrun.exe"} {
		is32, err := IsWindows32BitExecutable(filepath.Join(installPath, exe))
		if err != nil {
			continue
		}
		if is32 {
			return registry.WOW64_32KEY
		}
		return registry.WOW64_64KEY
	}
	return registry.WOW64_32KEY
}

func readVmwareRegistryView(view uint32) (*VmwareRegistryInstall, error) {
	access := uint32(registry.QUERY_VALUE) | view
	viewName := "64-bit"
	if view == registry.WOW64_32KEY {
		viewName = "32-bit"
	}
	coreKey, err := registry.OpenKey(registry.LOCAL_MACHINE, VMWARE_REGISTRY_PATH, access)
	if err != nil {
		return nil, fmt.Errorf("%s view: %w", viewName, err)
	}
	product, _, err := coreKey.GetStringValue("Core")
	coreKey.Close()
	if err != nil || product == "" {
		product = VMWARE_DEFAULT_PRODUCT
	}
	productPath := VMWARE_REGISTRY_PATH + `\` + product
	productKey, err := registry.OpenKey(registry.LOCAL_MACHINE, productPath, access)
	if err != nil {
		return nil, fmt.Errorf("%s view %q: %w", viewName, productPath, err)
	}
	defer productKey.Close()
	version, _, err := productKey.GetStringValue("ProductVersion")
	if err != nil {
		return nil, fmt.Errorf("%s view %q ProductVersion: %w", viewName, productPath, err)
	}
	installPath, _, err := productKey.GetStringValue("InstallPath")
	if err != nil {
		return nil, fmt.Errorf("%s view %q InstallPath: %w", viewName, productPath, err)
	}
	if version == "" {
		return nil, errors.New(viewName + " view: empty ProductVersion")
	}
	return &VmwareRegistryInstall{
		View:        view,
		Product:     product,
		Version:     version,
		InstallPath: installPath,
	}, nil
}

// Compares dotted numeric version strings. Returns 1 if a > b,
// -1 if a < b, and 0 if equal.
func compareVersions(a, b string) int {
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	for i := 0; i < len(ap) || i < len(bp); i++ {
		var av, bv int
		if i < len(ap) {
			av, _ = strconv.Atoi(strings.TrimSpace(ap[i]))
		}
		if i < len(bp) {
			bv, _ = strconv.Atoi(strings.TrimSpace(bp[i]))
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	return 0
}
