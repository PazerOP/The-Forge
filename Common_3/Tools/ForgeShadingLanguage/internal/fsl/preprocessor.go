// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package fsl

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// PreprocessorArgs holds the arguments for running the C preprocessor.
type PreprocessorArgs struct {
	IncludeDirs []string
	Defines     []string
	Input       []byte
	Incremental bool
}

// PreprocessResult holds the output of the C preprocessor.
type PreprocessResult struct {
	Output   []byte
	DepsFile string // path to deps file (if incremental)
}

// RunPreprocessor invokes the system C preprocessor on the given input.
func RunPreprocessor(args PreprocessorArgs) (*PreprocessResult, error) {
	var cmd *exec.Cmd
	var cmdArgs []string

	if runtime.GOOS == "windows" {
		// Use mcpp on Windows
		mcppPath := findMcpp()
		cmdArgs = append(cmdArgs, mcppPath)
	} else {
		// Use cc -E - on Linux/macOS
		cmdArgs = append(cmdArgs, "cc", "-E", "-")
	}

	for _, inc := range args.IncludeDirs {
		cmdArgs = append(cmdArgs, "-I"+inc)
	}
	for _, def := range args.Defines {
		cmdArgs = append(cmdArgs, "-D"+def)
	}

	if args.Incremental && runtime.GOOS != "windows" {
		cmdArgs = append(cmdArgs, "-MMD", "-MF", "/dev/null") // deps handled separately
	}

	if runtime.GOOS == "windows" {
		cmd = exec.Command(cmdArgs[0], cmdArgs[1:]...)
	} else {
		cmd = exec.Command(cmdArgs[0], cmdArgs[1:]...)
	}

	cmd.Stdin = bytes.NewReader(args.Input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return nil, fmt.Errorf("preprocessor failed: %s\n%s", err, stderr.String())
	}

	return &PreprocessResult{
		Output: stdout.Bytes(),
	}, nil
}

func findMcpp() string {
	// On Windows, mcpp is bundled with The-Forge
	if runtime.GOOS == "windows" {
		// Walk up to find Common_3/Utilities/ThirdParty/OpenSource/mcpp/bin/mcpp.exe
		exe, _ := os.Executable()
		base := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(exe))))
		mcpp := filepath.Join(base, "Common_3", "Utilities", "ThirdParty", "OpenSource", "mcpp", "bin", "mcpp.exe")
		if _, err := os.Stat(mcpp); err == nil {
			return mcpp
		}
	}
	return "mcpp"
}

// PreprocessedFromFile resolves #include directives from a file without using
// the C preprocessor. This is used for simple include expansion.
func PreprocessedFromFile(fpath string, lineDirectives bool, filesSeen []string) []string {
	for _, s := range filesSeen {
		if s == fpath {
			return nil
		}
	}
	fpath = Fixpath(fpath)
	filesSeen = append(filesSeen, fpath)

	dir := filepath.Dir(fpath)
	data, err := os.ReadFile(fpath)
	if err != nil {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	var result []string

	wd, _ := os.Getwd()
	wd = Fixpath(wd) + "/"

	for lineIndex, line := range lines {
		ucLine := line
		if commentIdx := strings.Index(ucLine, "//"); commentIdx >= 0 {
			ucLine = ucLine[:commentIdx]
		}
		if strings.Contains(ucLine, "#include") {
			incFilename := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ucLine), "#include"))
			incFilename = strings.Trim(incFilename, "\"<>")
			incFilepath := Fixpath(filepath.Join(dir, incFilename))
			if lineDirectives {
				result = append(result, fmt.Sprintf("#line 1 \"%s%s\"\n", wd, incFilepath))
				result = append(result, PreprocessedFromFile(incFilepath, lineDirectives, filesSeen)...)
				result = append(result, "\n")
				result = append(result, fmt.Sprintf("#line %d \"%s%s\"\n", lineIndex+2, wd, fpath))
			} else {
				result = append(result, PreprocessedFromFile(incFilepath, lineDirectives, filesSeen)...)
				result = append(result, "\n")
			}
		} else {
			result = append(result, line)
			if lineDirectives && (strings.Contains(ucLine, "#else") || strings.Contains(ucLine, "#elif") || strings.Contains(ucLine, "#endif")) {
				result = append(result, "\n", fmt.Sprintf("#line %d \"%s%s\"\n", lineIndex+2, wd, fpath))
			}
		}
	}

	return result
}
