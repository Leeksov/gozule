package logic

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/asdfzxcvbn/pyzule-rw/internal/types"
	"github.com/asdfzxcvbn/pyzule-rw/internal/utils"
)

func Main(args *utils.Args) error {
	args.Input = filepath.Clean(args.Input)

	if args.Output != "" {
		args.Output = filepath.Clean(args.Output)
		if !strings.HasSuffix(args.Output, ".app") &&
			!strings.HasSuffix(args.Output, ".ipa") &&
			!strings.HasSuffix(args.Output, ".tipa") {
			fmt.Println("[?] valid file extension not found; will create ipa")
			args.Output += ".ipa"
		}
	} else {
		args.Output = args.Input
	}

	if err := utils.ValidateInputs(args); err != nil {
		return err
	}

	inputIsIPA := strings.HasSuffix(args.Input, ".ipa") || strings.HasSuffix(args.Input, ".tipa")
	outputIsIPA := strings.HasSuffix(args.Output, ".ipa") || strings.HasSuffix(args.Output, ".tipa")

	tmpdir, err := os.MkdirTemp("", "cyan-")
	if err != nil {
		return fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer os.RemoveAll(tmpdir)

	appPath, err := utils.GetApp(args.Input, tmpdir, inputIsIPA)
	if err != nil {
		return err
	}

	app, err := types.NewAppBundle(appPath)
	if err != nil {
		return err
	}

	if app.Executable.IsEncrypted() {
		if args.IgnoreEncrypted {
			fmt.Println("[?] main binary is encrypted, ignoring")
		} else {
			return fmt.Errorf("main binary is encrypted; exiting")
		}
	}

	if args.Cyan != nil {
		argsMap := map[string]interface{}{
			"cyan": args.Cyan,
		}
		if args.FilesMap != nil {
			argsMap["f"] = args.FilesMap
		}
		if args.Name != "" {
			argsMap["n"] = args.Name
		}
		if args.Version != "" {
			argsMap["v"] = args.Version
		}
		if args.BundleID != "" {
			argsMap["b"] = args.BundleID
		}
		if args.MinimumVersion != "" {
			argsMap["m"] = args.MinimumVersion
		}
		if args.Icon != "" {
			argsMap["k"] = args.Icon
		}
		if args.Plist != "" {
			argsMap["l"] = args.Plist
		}
		if args.Entitlements != "" {
			argsMap["x"] = args.Entitlements
		}
		if args.RemoveSupportedDevices {
			argsMap["u"] = true
		}
		if args.NoWatch {
			argsMap["w"] = true
		}
		if args.EnableDocuments {
			argsMap["d"] = true
		}
		if args.Fakesign {
			argsMap["s"] = true
		}
		if args.Thin {
			argsMap["q"] = true
		}
		if args.RemoveExtensions {
			argsMap["e"] = true
		}
		if args.RemoveEncrypted {
			argsMap["g"] = true
		}

		if err := utils.ParseCyans(argsMap, tmpdir); err != nil {
			return err
		}

		// Update args from parsed cyan files
		if f, ok := argsMap["f"].(map[string]string); ok {
			if args.FilesMap == nil {
				args.FilesMap = make(map[string]string)
			}
			for k, v := range f {
				args.FilesMap[k] = v
			}
		}
		if n, ok := argsMap["n"].(string); ok {
			args.Name = n
		}
		if v, ok := argsMap["v"].(string); ok {
			args.Version = v
		}
		if b, ok := argsMap["b"].(string); ok {
			args.BundleID = b
		}
		if m, ok := argsMap["m"].(string); ok {
			args.MinimumVersion = m
		}
		if k, ok := argsMap["k"].(string); ok {
			args.Icon = k
		}
		if l, ok := argsMap["l"].(string); ok {
			args.Plist = l
		}
		if x, ok := argsMap["x"].(string); ok {
			args.Entitlements = x
		}
		if u, ok := argsMap["u"].(bool); ok {
			args.RemoveSupportedDevices = u
		}
		if w, ok := argsMap["w"].(bool); ok {
			args.NoWatch = w
		}
		if d, ok := argsMap["d"].(bool); ok {
			args.EnableDocuments = d
		}
		if s, ok := argsMap["s"].(bool); ok {
			args.Fakesign = s
		}
		if q, ok := argsMap["q"].(bool); ok {
			args.Thin = q
		}
		if e, ok := argsMap["e"].(bool); ok {
			args.RemoveExtensions = e
		}
		if g, ok := argsMap["g"].(bool); ok {
			args.RemoveEncrypted = g
		}
	}

	if args.RemoveExtensions {
		app.RemoveAllExtensions()
	} else if args.RemoveEncrypted {
		app.RemoveEncryptedExtensions()
	}

	if args.FilesMap != nil && len(args.FilesMap) > 0 {
		if err := app.Executable.Inject(args.FilesMap, tmpdir); err != nil {
			return err
		}
	}
	if args.Name != "" {
		app.Plist.ChangeName(args.Name)
	}
	if args.Version != "" {
		app.Plist.ChangeVersion(args.Version)
	}
	if args.BundleID != "" {
		app.Plist.ChangeBundleID(args.BundleID)
	}
	if args.MinimumVersion != "" {
		app.Plist.ChangeMinimumVersion(args.MinimumVersion)
	}
	if args.Icon != "" {
		app.ChangeIcon(args.Icon, tmpdir)
	}
	if args.Plist != "" {
		app.Plist.MergePlist(args.Plist)
	}
	if args.Entitlements != "" {
		app.Executable.MergeEntitlements(args.Entitlements)
	}

	if args.RemoveSupportedDevices {
		app.Plist.RemoveUISD()
	}
	if args.NoWatch {
		app.RemoveWatchApps()
	}
	if args.EnableDocuments {
		app.Plist.EnableDocuments()
	}
	if args.Fakesign {
		app.FakesignAll()
	}
	if args.Thin {
		app.ThinAll()
	}

	// Create subdirectories if necessary
	if strings.Contains(args.Output, string(filepath.Separator)) {
		os.MkdirAll(filepath.Dir(args.Output), os.ModePerm)
	}

	// Done!
	if outputIsIPA {
		fmt.Printf("[*] generating ipa with compression level %d..\n", args.Compress)
		outputPath, _ := filepath.Abs(args.Output)
		if err := utils.MakeIPA(tmpdir, outputPath, args.Compress); err != nil {
			return err
		}
		fmt.Printf("[*] generated ipa at %s\n", args.Output)
	} else {
		if info, _ := os.Stat(args.Output); info != nil && info.IsDir() {
			os.RemoveAll(args.Output)
		}

		if err := os.Rename(app.Path, args.Output); err != nil {
			// Try copy if rename fails (cross-device)
			os.RemoveAll(args.Output)
			utils.CopyDir(app.Path, args.Output)
		}
		fmt.Printf("[*] generated app at %s\n", args.Output)
	}

	return nil
}
