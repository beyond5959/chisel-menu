package update

import (
	"crypto/sha256"
	"debug/macho"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"
)

type updater struct {
	target, current string
	download        func(string, int64) ([]byte, error)
	launch          func(string, string) error
}

func checkBundle(app, version string) error {
	if runtime.GOARCH != "arm64" {
		return locale.Error("updates.incompatible")
	}
	binary := filepath.Join(app, "Contents/MacOS/ChiselMenu")
	for _, name := range []string{app, binary, filepath.Join(app, "Contents/Info.plist")} {
		if resolved, err := filepath.EvalSymlinks(name); err != nil || resolved != name {
			return locale.Error("updates.invalid")
		}
	}
	info := macos.BundleAt(app)
	if filepath.Ext(app) != ".app" || syscall.Access(binary, 1) != nil || info.ID != macos.ProductionID || info.Binary != "ChiselMenu" || info.Version != version {
		return locale.Error("updates.invalid")
	}
	if info.Minimum != "" {
		system, err := macos.SystemVersion()
		minVersion := components(info.Minimum)
		if err != nil || minVersion == nil || slices.Compare(components(system), minVersion) < 0 {
			return locale.Error("updates.incompatible")
		}
	}
	return nil
}

func hasARM64(binary string) bool {
	if file, err := macho.Open(binary); err == nil {
		defer file.Close()
		return file.Cpu == macho.CpuArm64
	}
	fat, err := macho.OpenFat(binary)
	if err != nil {
		return false
	}
	defer fat.Close()
	return slices.ContainsFunc(fat.Arches, func(a macho.FatArch) bool { return a.Cpu == macho.CpuArm64 })
}

func stageUpdate(dmg, candidate, version string) error {
	mount := filepath.Join(filepath.Dir(dmg), "mount")
	if err := os.Mkdir(mount, 0700); err != nil {
		return err
	}
	if exec.Command("/usr/bin/hdiutil", "attach", "-readonly", "-nobrowse", "-noautoopen", "-mountpoint", mount, dmg).Run() != nil {
		return locale.Error("updates.invalid")
	}
	defer func() {
		if exec.Command("/usr/bin/hdiutil", "detach", mount).Run() != nil {
			exec.Command("/usr/bin/hdiutil", "detach", "-force", mount).Run()
		}
	}()
	source := filepath.Join(mount, "ChiselMenu.app")
	if err := checkBundle(source, version); err != nil {
		return err
	}
	if err := exec.Command("/usr/bin/ditto", source, candidate).Run(); err != nil {
		return err
	}
	if err := checkBundle(candidate, version); err != nil {
		return err
	}
	if !hasARM64(filepath.Join(candidate, "Contents/MacOS/ChiselMenu")) ||
		exec.Command("/usr/bin/codesign", "--verify", "--strict", "--deep", "--all-architectures", `-R=identifier "`+macos.ProductionID+`"`, candidate).Run() != nil {
		return locale.Error("updates.invalid")
	}
	return nil
}

func verifyImage(image, checksum []byte, filename string) bool {
	return len(image) > 0 && strings.TrimSpace(string(checksum)) == fmt.Sprintf("%x  %s", sha256.Sum256(image), filename)
}

func (u updater) install(version, address string, phase func(string)) error {
	tag := path.Base(path.Dir(address))
	if !newer(u.current, version) || address == "" || address != assetURL(version, tag) {
		return locale.Error("updates.invalid")
	}
	parent := filepath.Dir(u.target)
	if syscall.Access(parent, 2) != nil || strings.Contains(u.target, "/AppTranslocation/") {
		return locale.Error("updates.location")
	}
	if err := checkBundle(u.target, u.current); err != nil {
		return err
	}
	phase("downloading")
	checksum, err := u.download(address+".sha256", 1024)
	if err != nil {
		return locale.Error("updates.downloadFailed")
	}
	image, err := u.download(address, 64<<20)
	if err != nil {
		return locale.Error("updates.downloadFailed")
	}
	phase("verifying")
	filename := path.Base(address)
	if !verifyImage(image, checksum, filename) {
		return locale.Error("updates.invalid")
	}
	work, err := os.MkdirTemp(parent, ".chisel-update-")
	if err != nil {
		return locale.Error("updates.location")
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(work)
		}
	}()
	dmg := filepath.Join(work, filename)
	candidate := filepath.Join(work, "ChiselMenu.app")
	if err := os.WriteFile(dmg, image, 0600); err != nil {
		return err
	}
	if err := stageUpdate(dmg, candidate, version); err != nil {
		return err
	}
	phase("restarting")
	if err := checkBundle(u.target, u.current); err != nil {
		return err
	}
	if err := macos.Exchange(u.target, candidate); err != nil {
		return locale.Error("updates.location")
	}
	if err := u.launch(u.target, version); err != nil {
		if macos.Exchange(u.target, candidate) != nil {
			keep = true
			return locale.Error("updates.recovery", candidate)
		}
		return locale.Error("updates.launchFailed")
	}
	return nil
}
