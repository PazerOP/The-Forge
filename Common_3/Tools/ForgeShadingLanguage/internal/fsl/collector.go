// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package fsl

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// IncludesDir is set at startup to the directory containing FSL header files.
var IncludesDir string

// CollectArgs holds the arguments for shader collection.
type CollectArgs struct {
	FSLInput    string
	Destination string
	BinaryDest  string
	Includes    []string
	Debug       bool
	Incremental bool
	Verbose     bool
}

// CollectShaderDecl reads an FSL file, parses stage markers, preprocesses
// each binary declaration, and returns the collected shader binaries.
func CollectShaderDecl(args CollectArgs, filepath_ string, platforms []Platform,
	regen map[string]bool, dependencies map[string][]string,
	binaryDeclarations []*ShaderBinary,
) ([]*ShaderBinary, map[string][]string, error) {

	data, err := os.ReadFile(filepath_)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read %s: %w", filepath_, err)
	}
	source := strings.Split(string(data), "\n")
	filedir := filepath.Dir(filepath_)

	binaryIdentifiers := make(map[uint64]bool)
	var metaSource [][]byte

	// IncludesDir can be set externally; default to path relative to executable.
	includesDir := IncludesDir
	if includesDir == "" {
		includesDir = filepath.Join(getExecutableDir(), "includes")
	}
	includeDirs := []string{filedir, includesDir}
	if len(args.Includes) > 0 {
		includeDirs = append(includeDirs, args.Includes...)
	}

	currentStage := StageNone
	globalFeatures := make(map[Feature]bool)

	for i, rawLine := range source {
		line := strings.TrimSpace(rawLine)

		// Parse #pragma feature flags
		if strings.HasPrefix(line, "#pragma ") {
			fts := strings.Fields(line[8:])
			for _, ftt := range fts {
				ftName := strings.TrimPrefix(ftt, "FT_")
				ftName = strings.TrimPrefix(ftName, "~FT_")
				feat, ok := FeatureFromName(ftName)
				if !ok {
					continue
				}
				if strings.HasPrefix(ftt, "~") {
					delete(globalFeatures, feat)
				} else if strings.HasPrefix(ftt, "F") {
					globalFeatures[feat] = true
				}
			}
		}

		// Detect stage markers
		stage := StageNone
		if strings.HasPrefix(line, "#frag") {
			stage = StageFrag
		} else if strings.HasPrefix(line, "#vert") {
			stage = StageVert
		} else if strings.HasPrefix(line, "#comp") {
			stage = StageComp
		} else if strings.HasPrefix(line, "#geom") {
			stage = StageGeom
		} else if strings.HasPrefix(line, "#graph") {
			stage = StageGraph
		} else if strings.HasPrefix(line, "#rootsig") {
			stage = StageRootSig
		}

		if stage != StageNone {
			binary := NewShaderBinary()
			binary.Stage = stage
			binary.FSLFilepath = filepath_

			FSLAssert(currentStage == StageNone, filepath_, i+1, "error: missing #end for the previous stage")
			currentStage = stage

			decl := strings.Fields(line)
			if len(decl) < 2 {
				return nil, nil, fmt.Errorf("ERROR: Invalid binary declaration: %s", line)
			}
			binary.Filename = decl[len(decl)-1]
			decl = decl[1 : len(decl)-1] // remove stage marker and filename

			// Copy global features
			for f := range globalFeatures {
				binary.Features = append(binary.Features, f)
			}

			embedExt := HasFeature(binary.Features, FeatureMultiview)
			for _, flag := range decl {
				if strings.HasPrefix(flag, "FT_") {
					ftName := flag[3:]
					if feat, ok := FeatureFromName(ftName); ok {
						binary.Features = append(binary.Features, feat)
						if feat == FeatureMultiview {
							embedExt = true
						}
					}
				}
			}
			if embedExt {
				metaSource = append(metaSource, []byte("#include \"fsl_ext.h\"\n"))
			}

			binaryMacro := binary.Hash()
			if !binaryIdentifiers[binaryMacro] {
				binaryDeclarations = append(binaryDeclarations, binary)
				metaSource = append(metaSource, []byte(fmt.Sprintf("#if D_%d\n", binaryMacro)))
				binaryIdentifiers[binaryMacro] = true
			} else {
				fmt.Fprintf(os.Stderr, "WARN: duplicate shader, only compiling 1st, line: %d : %s\n", i, binary.Filename)
				metaSource = append(metaSource, []byte("#if 0\n"))
			}
			continue
		}

		if line == "#end" {
			FSLAssert(currentStage != StageNone, filepath_, i+1, "error: #end found without an opening stage")
			currentStage = StageNone
			metaSource = append(metaSource, []byte("#endif\n"))
			continue
		}

		metaSource = append(metaSource, []byte(source[i]+"\n"))
	}

	combinedSource := bytes.Join(metaSource, nil)
	fslDependencies := make(map[string][]string)

	for _, binary := range binaryDeclarations {
		if args.Incremental && regen != nil {
			if !regen[binary.Filename] && !regen[binary.Filename+".metal"] {
				if deps, ok := dependencies[binary.Filename]; ok {
					fslDependencies[binary.Filename] = deps
				}
				continue
			}
		}

		for _, platform := range platforms {
			defines := []string{
				"__fsl",
				fmt.Sprintf("D_%d", binary.Hash()),
				PlatformLang[platform],
				fmt.Sprintf("TARGET_%s", GetTarget(platform)),
				fmt.Sprintf("STAGE_%s", binary.Stage.String()),
			}
			if args.Debug {
				defines = append(defines, "_DEBUG")
			} else {
				defines = append(defines, "NDEBUG")
			}
			for _, ft := range binary.Features {
				mask := FeatureMask[ft]
				if len(mask) == 0 || containsPlatform(mask, platform) {
					defines = append(defines, fmt.Sprintf("FT_%s", ft.String()))
				}
			}

			binary.Derivatives[platform] = [][]string{{}}

			ppArgs := PreprocessorArgs{
				IncludeDirs: includeDirs,
				Input:       combinedSource,
				Incremental: args.Incremental,
			}
			for _, d := range defines {
				ppArgs.Defines = append(ppArgs.Defines, d)
			}

			result, err := RunPreprocessor(ppArgs)
			if err != nil {
				return nil, nil, fmt.Errorf("preprocessing failed for %s/%s: %w", platform, binary.Filename, err)
			}

			shaderSource := result.Output
			// Replace <stdin> with actual filepath
			shaderSource = bytes.ReplaceAll(shaderSource, []byte("\"<stdin>\""), []byte(fmt.Sprintf("%q", filepath_)))
			shaderSource = bytes.ReplaceAll(shaderSource, []byte("\r\n"), []byte("\n"))

			// Fix # directives on Linux (cc preprocessor emits "# N" instead of "#line N")
			if runtime.GOOS == "linux" {
				var corrected [][]byte
				for _, bline := range bytes.Split(shaderSource, []byte("\n")) {
					if bytes.Count(bline, []byte("# ")) == 0 {
						corrected = append(corrected, bline)
						continue
					}
					bline = bytes.Replace(bline, []byte("# "), []byte("#line "), 1)
					// Remove numbers after last quote that confuse glslangValidator
					if lastQuote := bytes.LastIndex(bline, []byte("\"")); lastQuote > 0 && lastQuote+1 < len(bline) {
						bline = bline[:lastQuote+1]
					}
					corrected = append(corrected, bline)
				}
				shaderSource = bytes.Join(corrected, []byte("\n"))
			}

			doProcess := bytes.Contains(shaderSource, []byte("_MAIN("))
			if binary.Stage == StageGraph {
				doProcess = bytes.Contains(shaderSource, []byte("[Shader(\"node\")]"))
			}
			if binary.Stage == StageRootSig && PlatformLang[platform] == "DIRECT3D12" {
				doProcess = true
			}
			if doProcess {
				lines := strings.Split(string(shaderSource), "\n")
				// Preserve line endings
				for i := range lines {
					if i < len(lines)-1 {
						lines[i] += "\n"
					}
				}
				binary.PreprocessedSrcs[platform] = lines
			}
		}
	}

	return binaryDeclarations, fslDependencies, nil
}

func containsPlatform(platforms []Platform, p Platform) bool {
	for _, pp := range platforms {
		if pp == p {
			return true
		}
	}
	return false
}

func getExecutableDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}
