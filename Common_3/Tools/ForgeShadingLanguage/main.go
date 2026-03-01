// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

// fsl is the Forge Shading Language tool. It transpiles .fsl shader files
// to HLSL, GLSL, and MSL, and includes an integrated language server.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/AuroraSky2048/The-Forge/Common_3/Tools/ForgeShadingLanguage/internal/compiler"
	"github.com/AuroraSky2048/The-Forge/Common_3/Tools/ForgeShadingLanguage/internal/fsl"
	"github.com/AuroraSky2048/The-Forge/Common_3/Tools/ForgeShadingLanguage/internal/generator"
	"github.com/AuroraSky2048/The-Forge/Common_3/Tools/ForgeShadingLanguage/internal/lsp"
)

func main() {
	os.Exit(run())
}

func run() int {
	// Resolve tool directory paths
	exe, err := os.Executable()
	if err != nil {
		exe, _ = filepath.Abs(os.Args[0])
	}
	fslRoot := filepath.Dir(exe)
	forgeRoot := filepath.Dir(filepath.Dir(filepath.Dir(fslRoot)))

	// Set default compiler paths if not already set
	setDefaultEnv("FSL_COMPILER_FXC", filepath.Join("C:", "Program Files (x86)", "Windows Kits", "10", "bin", "10.0.17763.0", "x64"))
	setDefaultEnv("FSL_COMPILER_DXC", filepath.Join(forgeRoot, "Common_3", "Graphics", "ThirdParty", "OpenSource", "DirectXShaderCompiler", "bin", "x64"))
	setDefaultEnv("FSL_COMPILER_VK", filepath.Join(forgeRoot, "Common_3", "Graphics", "ThirdParty", "OpenSource", "VulkanSDK", "bin", "Win32"))
	setDefaultEnv("FSL_COMPILER_LINUX_VK", filepath.Join(forgeRoot, "Common_3", "Graphics", "ThirdParty", "OpenSource", "VulkanSDK", "bin", "Linux"))
	setDefaultEnv("FSL_COMPILER_MACOS", filepath.Join("C:", "Program Files", "Metal Developer Tools", "macos", "bin"))
	setDefaultEnv("FSL_COMPILER_IOS", filepath.Join("C:", "Program Files", "Metal Developer Tools", "ios", "bin"))

	// Set generator, compiler, and preprocessor include paths
	includesDir := filepath.Join(fslRoot, "includes")
	generator.IncludesDir = includesDir
	compiler.FSLBasePath = fslRoot
	fsl.IncludesDir = includesDir

	// CLI flags
	destination := flag.String("d", "", "output directory (required)")
	binaryDest := flag.String("b", "", "binary output directory (required)")
	intermediateDest := flag.String("i", "", "intermediate directory for caching")
	language := flag.String("l", "", "target languages (space-separated)")
	verbose := flag.Bool("verbose", false, "verbose output")
	compile := flag.Bool("compile", false, "compile generated shaders")
	debug := flag.Bool("debug", false, "debug build")
	rootSig := flag.String("rootSignature", "", "root signature file")
	incremental := flag.Bool("incremental", false, "incremental build")
	mp := flag.Int("mp", -1, "multiprocessing worker count (-1 = auto)")
	reloadPort := flag.Int("reloadServerPort", 6543, "ReloadServer port")
	cacheArgs := flag.Bool("cache-args", false, "cache invocation arguments")
	lspMode := flag.Bool("lsp", false, "start as language server")

	// Include dirs (multiple -I flags)
	var includes multiFlag
	flag.Var(&includes, "I", "additional include directories")

	flag.Parse()
	_ = rootSig
	_ = reloadPort
	_ = cacheArgs

	// LSP mode
	if *lspMode {
		server := lsp.NewServer()
		if err := server.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "LSP error: %v\n", err)
			return 1
		}
		return 0
	}

	// CLI mode - require positional arg
	args := flag.Args()
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: fsl [flags] <input.fsl>\n")
		flag.PrintDefaults()
		return 1
	}
	fslInput := args[0]

	if *destination == "" || *binaryDest == "" {
		fmt.Fprintf(os.Stderr, "Error: -d and -b flags are required\n")
		return 1
	}

	if *intermediateDest == "" {
		*intermediateDest = *binaryDest
	}

	// Skip header-only FSL files
	if strings.HasSuffix(fslInput, ".h.fsl") {
		return 0
	}

	if _, err := os.Stat(fslInput); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "error FSL: Cannot open source file '%s'\n", fslInput)
		return 1
	}

	fslInput = fsl.Fixpath(filepath.Clean(fslInput))

	// Collect target platforms
	var platforms []fsl.Platform
	if *language != "" {
		for _, lang := range strings.Fields(*language) {
			p, ok := fsl.PlatformFromName(lang)
			if !ok {
				fmt.Fprintf(os.Stderr, "Invalid target language %s\n", lang)
				return 1
			}
			platforms = append(platforms, p)
		}
	} else {
		platforms = fsl.AllPlatforms()
	}

	// Incremental build check
	depFilepath := filepath.Join(*destination, filepath.Base(fslInput)) + ".deps"
	regen := make(map[string]bool)
	dependencies := make(map[string][]string)

	if *incremental {
		if !fsl.NeedsRegen(fslInput, *destination, depFilepath, platforms, regen, dependencies, 0) {
			return 0
		}
		if regen["deps"] {
			regen = nil // nil means regen everything
		}
	}

	// Collect shader declarations
	collectArgs := fsl.CollectArgs{
		FSLInput:    fslInput,
		Destination: *destination,
		BinaryDest:  *binaryDest,
		Includes:    includes,
		Debug:       *debug,
		Incremental: *incremental,
		Verbose:     *verbose,
	}

	binaryDeclarations, fslDeps, err := fsl.CollectShaderDecl(collectArgs, fslInput, platforms, regen, dependencies, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	if len(binaryDeclarations) == 0 {
		return 0
	}

	if *verbose {
		names := make([]string, len(platforms))
		for i, p := range platforms {
			names[i] = p.String()
		}
		fmt.Printf("FSL: Generating %v, from %s\n", names, fslInput)
	}

	os.MkdirAll(*destination, 0755)

	// Write dependency file
	if *incremental {
		absInput, _ := filepath.Abs(fslInput)
		absInput = fsl.Fixpath(absInput)
		f, err := os.Create(depFilepath)
		if err == nil {
			fmt.Fprintf(f, ":%s\n\n", absInput)
			for _, deps := range fslDeps {
				fmt.Fprintln(f, strings.Join(deps, "\n"))
			}
			f.Close()
		}
	}

	// Build job list
	type job struct {
		binary   *fsl.ShaderBinary
		platform fsl.Platform
		dstDir   string
		binDir   string
	}
	jobs := make(map[fsl.Stage][]job)

	for _, platform := range platforms {
		dstDir := filepath.Join(*destination, platform.String())
		os.MkdirAll(dstDir, 0755)

		var binDir string
		if *compile {
			binDir = filepath.Join(*binaryDest, platform.String())
			os.MkdirAll(binDir, 0755)
		}

		for _, binary := range binaryDeclarations {
			jobs[binary.Stage] = append(jobs[binary.Stage], job{
				binary:   binary,
				platform: platform,
				dstDir:   dstDir,
				binDir:   binDir,
			})
		}
	}

	exitCode := 0

	processJob := func(j job) int {
		outFilename := j.binary.Filename
		if j.platform == fsl.PlatformMacOS || j.platform == fsl.PlatformIOS {
			outFilename += ".metal"
		}
		outFilepath := fsl.Fixpath(filepath.Join(j.dstDir, outFilename))

		if *incremental && regen != nil && !regen[outFilename] {
			return 0
		}

		if _, ok := j.binary.PreprocessedSrcs[j.platform]; !ok {
			if *verbose {
				fmt.Printf("FSL: Empty Declaration %s %s\n", j.platform, outFilename)
			}
			return 0
		}

		gen := generator.GetGenerator(j.platform)
		if gen == nil {
			if *verbose {
				fmt.Printf("FSL: No generator for %s\n", j.platform)
			}
			return 0
		}

		status, deps, err := gen.Generate(*debug, j.binary, outFilepath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		if status != 0 {
			return 1
		}

		if *compile {
			binFilepath := fsl.Fixpath(filepath.Join(j.binDir, outFilename))
			if *verbose {
				fmt.Printf("Compiling: %s %s\n\t%s\n\t%s\n", j.platform, j.binary.Stage, outFilepath, binFilepath)
			}
			if err := compiler.CompileBinary(j.platform, *debug, j.binary, outFilepath, binFilepath); err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				return 1
			}

			for _, dep := range deps {
				depBinPath := fsl.Fixpath(filepath.Join(j.binDir, dep.FileName))
				if *verbose {
					fmt.Printf("Compiling Dep: %s %s\n\t%s\n\t%s\n", j.platform, dep.Stage, dep.FilePath, depBinPath)
				}
				origStage := j.binary.Stage
				j.binary.Stage = dep.Stage
				if err := compiler.CompileBinary(j.platform, *debug, j.binary, dep.FilePath, depBinPath); err != nil {
					fmt.Fprintf(os.Stderr, "%v\n", err)
					return 1
				}
				j.binary.Stage = origStage
			}
		}
		return 0
	}

	// Execute jobs with parallelism
	nWorkers := 1
	if *mp != 0 {
		if *mp == -1 {
			nWorkers = runtime.NumCPU()
		} else {
			nWorkers = *mp
		}
	}

	var mu sync.Mutex
	for _, stageJobs := range jobs {
		if len(stageJobs) == 0 {
			continue
		}

		if nWorkers <= 1 {
			for _, j := range stageJobs {
				if ret := processJob(j); ret != 0 {
					exitCode = ret
				}
			}
		} else {
			sem := make(chan struct{}, nWorkers)
			var wg sync.WaitGroup
			for _, j := range stageJobs {
				wg.Add(1)
				sem <- struct{}{}
				go func(j job) {
					defer wg.Done()
					defer func() { <-sem }()
					if ret := processJob(j); ret != 0 {
						mu.Lock()
						exitCode = ret
						mu.Unlock()
					}
				}(j)
			}
			wg.Wait()
		}
	}

	return exitCode
}

func setDefaultEnv(key, value string) {
	if _, ok := os.LookupEnv(key); !ok {
		os.Setenv(key, filepath.Clean(value))
	}
}

// multiFlag implements flag.Value for repeated -I flags.
type multiFlag []string

func (f *multiFlag) String() string { return strings.Join(*f, ", ") }
func (f *multiFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}
