//go:build windows

// Command pkv-setup installs PKV AI Studio for the current user, without
// administrator rights. The files are in a ZIP archive appended to this program.
// The installed copy of the program is also the uninstaller.
package main

import (
	"archive/zip"
	"debug/pe"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"pkv-ai-studio/internal/proc"
)

const (
	title     = "PKV AI Studio"
	program   = "PKV-AI-Studio.exe"
	uninstall = "Uninstall.exe"
	listFile  = "installed-files.json"
	uninstKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\PKV-AI-Studio`
)

var version = "0.1.0"

func main() {
	silent := flag.Bool("silent", false, "ask nothing and show nothing")
	remove := flag.Bool("uninstall", false, "remove the installed program; projects and settings stay")
	dir := flag.String("dir", filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "PKV-AI-Studio"), "installation folder")
	flag.Parse()
	self, err := os.Executable()
	if err == nil && strings.EqualFold(filepath.Base(self), uninstall) {
		*remove, *dir = true, filepath.Dir(self)
	}
	if err == nil {
		if *remove {
			err = uninstallFrom(self, *dir, *silent)
		} else {
			err = install(self, *dir, *silent)
		}
	}
	if err != nil {
		if !*silent {
			box(err.Error(), windows.MB_ICONERROR)
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func install(self, dir string, silent bool) error {
	files, err := zip.OpenReader(self)
	if err != nil {
		return errors.New("This installer is incomplete. Download it again.")
	}
	defer files.Close()
	if dir, err = filepath.Abs(dir); err != nil {
		return err
	}
	if !silent && box("Install PKV AI Studio "+version+" for your Windows account?\n\nFolder: "+dir, windows.MB_OKCANCEL|windows.MB_ICONINFORMATION) != 1 {
		return nil
	}
	old := readList(dir)
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 && old == nil {
		return fmt.Errorf("The folder %s already has other files in it. Choose an empty folder.", dir)
	}
	if err := closed(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var list []string
	for _, f := range files.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.FromSlash(strings.ReplaceAll(f.Name, `\`, "/"))
		if !filepath.IsLocal(name) {
			return fmt.Errorf("The installer contains an unsafe path: %s", f.Name)
		}
		if err := extract(f, filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("%s could not be written: %w", name, err)
		}
		list = append(list, name)
	}
	if err := copyProgram(self, filepath.Join(dir, uninstall)); err != nil {
		return err
	}
	list = append(list, uninstall)
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, listFile), data, 0o644); err != nil {
		return err
	}
	for _, name := range old { // files of an earlier version that are gone now
		if !slices.Contains(list, name) && filepath.IsLocal(name) {
			os.Remove(filepath.Join(dir, name))
		}
	}
	for _, link := range links() {
		if err := shortcut(link, filepath.Join(dir, program), dir); err != nil {
			return fmt.Errorf("The shortcut could not be made: %w", err)
		}
	}
	if err := register(dir); err != nil {
		return err
	}
	if !silent && box("PKV AI Studio is installed. Open it now?", windows.MB_YESNO|windows.MB_ICONINFORMATION) == 6 {
		return exec.Command(filepath.Join(dir, program)).Start()
	}
	return nil
}

func uninstallFrom(self, dir string, silent bool) error {
	if readList(dir) == nil {
		return fmt.Errorf("PKV AI Studio is not installed in %s.", dir)
	}
	if strings.EqualFold(filepath.Dir(self), filepath.Clean(dir)) {
		if !silent && box("Remove PKV AI Studio?\n\nYour projects, media and settings are kept.", windows.MB_YESNO|windows.MB_ICONQUESTION) != 6 {
			return nil
		}
		if err := closed(dir); err != nil {
			return err
		}
		// A running program cannot delete itself, so a temporary copy does the work.
		temp, err := os.MkdirTemp("", "pkv-uninstall-")
		if err != nil {
			return err
		}
		other := filepath.Join(temp, "pkv-uninstall.exe")
		if err := copyFile(self, other); err != nil {
			return err
		}
		args := []string{"-uninstall", "-dir", dir}
		if silent {
			args = append(args, "-silent")
		}
		return proc.Quiet(exec.Command(other, args...)).Start()
	}
	// The first copy has to end before its file can go.
	if err := patiently(func() error { return os.Remove(filepath.Join(dir, uninstall)) }); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	folders := map[string]bool{}
	for _, name := range readList(dir) {
		if filepath.IsLocal(name) {
			_ = patiently(func() error { return os.Remove(filepath.Join(dir, name)) })
			for d := filepath.Dir(name); d != "."; d = filepath.Dir(d) {
				folders[d] = true
			}
		}
	}
	os.Remove(filepath.Join(dir, listFile))
	var deepest []string
	for d := range folders {
		deepest = append(deepest, d)
	}
	slices.SortFunc(deepest, func(a, b string) int { return len(b) - len(a) })
	for _, d := range append(deepest, ".") {
		os.Remove(filepath.Join(dir, d)) // only succeeds when nothing else is inside
	}
	for _, link := range links() {
		os.Remove(link)
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	if !silent {
		box("PKV AI Studio was removed. Your projects are still in "+filepath.Join(os.Getenv("LOCALAPPDATA"), "PKV-AI-Studio", "Projects")+".", windows.MB_ICONINFORMATION)
	}
	return nil
}

func readList(dir string) []string {
	var list []string
	data, err := os.ReadFile(filepath.Join(dir, listFile))
	if err != nil || json.Unmarshal(data, &list) != nil {
		return nil
	}
	return list
}

// closed fails while the installed program runs, before any file is touched.
func closed(dir string) error {
	var err error
	for range 10 {
		var f *os.File
		if f, err = os.OpenFile(filepath.Join(dir, program), os.O_RDWR, 0); err == nil {
			return f.Close()
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("Close PKV AI Studio first, then try again.")
}

func extract(f *zip.File, to string) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	return write(in, to)
}

// programSize finds where the appended archive starts: the end of the last section
// that the program's own header lists.
func programSize(self string) (int64, error) {
	f, err := pe.Open(self)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var end int64
	for _, s := range f.Sections {
		end = max(end, int64(s.Offset)+int64(s.Size))
	}
	if t := f.FileHeader; t.PointerToSymbolTable != 0 {
		end = max(end, int64(t.PointerToSymbolTable)+int64(t.NumberOfSymbols)*pe.COFFSymbolSize+int64(len(f.StringTable))+4)
	}
	return end, nil
}

// copyProgram copies this program without the archive appended to it.
func copyProgram(self, to string) error {
	size, err := programSize(self)
	if err != nil {
		return err
	}
	in, err := os.Open(self)
	if err != nil {
		return err
	}
	defer in.Close()
	return write(io.LimitReader(in, size), to)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	return write(in, to)
}

// write replaces a file in one step, so a failed upgrade never leaves half a program.
// Virus scanners briefly lock files they have just seen, hence the retries.
func write(in io.Reader, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	part := to + ".new"
	defer os.Remove(part)
	out, err := os.Create(part)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return patiently(func() error { return os.Rename(part, to) })
}

func patiently(do func() error) error {
	for began := time.Now(); ; time.Sleep(200 * time.Millisecond) {
		err := do()
		if err == nil || errors.Is(err, os.ErrNotExist) || time.Since(began) > 15*time.Second {
			return err
		}
	}
}

func links() []string {
	var out []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_Desktop} {
		if dir, err := windows.KnownFolderPath(id, 0); err == nil {
			out = append(out, filepath.Join(dir, title+".lnk"))
		}
	}
	return out
}

func shortcut(link, target, dir string) error {
	// Paths travel in the environment, so nothing in them is read as code.
	cmd := proc.Quiet(exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command",
		"$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:PKV_LINK);$s.TargetPath=$env:PKV_TARGET;$s.WorkingDirectory=$env:PKV_DIR;$s.Save()"))
	cmd.Env = append(os.Environ(), "PKV_LINK="+link, "PKV_TARGET="+target, "PKV_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w %s", err, out)
	}
	return nil
}

func register(dir string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, v := range map[string]string{"DisplayName": title, "DisplayVersion": version, "Publisher": "PKV TECHNOLOGIES", "InstallLocation": dir,
		"DisplayIcon": filepath.Join(dir, program), "UninstallString": `"` + filepath.Join(dir, uninstall) + `"`, "QuietUninstallString": `"` + filepath.Join(dir, uninstall) + `" -silent`} {
		if err := k.SetStringValue(name, v); err != nil {
			return err
		}
	}
	return errors.Join(k.SetDWordValue("NoModify", 1), k.SetDWordValue("NoRepair", 1))
}

func box(text string, style uint32) int32 {
	body, _ := windows.UTF16PtrFromString(text)
	caption, _ := windows.UTF16PtrFromString(title + " Setup")
	answer, _ := windows.MessageBox(0, body, caption, style)
	return answer
}
