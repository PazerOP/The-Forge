// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package compiler

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/AuroraSky2048/The-Forge/Common_3/Tools/ForgeShadingLanguage/internal/fsl"
)

// FSLBasePath is set at startup to the FSL tool directory.
var FSLBasePath string

type compilerConfig struct {
	envVar  string
	subpath string
}

var configs = map[fsl.Platform]compilerConfig{
	fsl.PlatformDirect3D12:    {"FSL_COMPILER_DXC", "dxc.exe"},
	fsl.PlatformVulkan:        {"FSL_COMPILER_VK", "glslangValidator.exe"},
	fsl.PlatformAndroidVulkan: {"FSL_COMPILER_VK", "glslangValidator.exe"},
	fsl.PlatformMacOS:         {"FSL_COMPILER_MACOS", "metal.exe"},
	fsl.PlatformIOS:           {"FSL_COMPILER_IOS", "metal.exe"},
}

func getCompilerFromEnv(envVar, subpath string) (string, error) {
	if runtime.GOOS != "windows" && strings.Contains(subpath, "metal.exe") {
		return "xcrun", nil
	}

	dir, ok := os.LookupEnv(envVar)
	if !ok {
		return "", fmt.Errorf("%s not in environment variables", envVar)
	}

	compiler := dir
	if subpath != "" {
		if envVar == "FSL_COMPILER_VK" && runtime.GOOS == "linux" {
			if linuxDir, ok := os.LookupEnv("FSL_COMPILER_LINUX_VK"); ok {
				compiler = linuxDir
			}
			subpath = strings.TrimSuffix(subpath, ".exe")
		}
		compiler = filepath.Join(compiler, subpath)
	}
	if _, err := os.Stat(compiler); os.IsNotExist(err) {
		return "", fmt.Errorf("compiler %s doesn't exist", compiler)
	}
	abs, _ := filepath.Abs(compiler)
	return abs, nil
}

func utilShaderTargetDX(stage fsl.Stage, features []fsl.Feature) string {
	levelDX := "_5_1"
	dxLevels := map[fsl.Feature]string{
		fsl.FeatureAtomics64:        "_6_6",
		fsl.FeatureDynamicResources: "_6_6",
		fsl.FeatureRaytracing:       "_6_5",
		fsl.FeatureVRS:              "_6_4",
	}
	for _, f := range features {
		if level, ok := dxLevels[f]; ok {
			if level > levelDX {
				levelDX = level
			}
		}
	}
	if stage == fsl.StageGraph {
		if "_6_8" > levelDX {
			levelDX = "_6_8"
		}
	}
	if stage == fsl.StageRootSig {
		levelDX = "_1_1"
	}
	stageDX := map[fsl.Stage]string{
		fsl.StageVert:    "vs",
		fsl.StageFrag:    "ps",
		fsl.StageComp:    "cs",
		fsl.StageGeom:    "gs",
		fsl.StageGraph:   "lib",
		fsl.StageRootSig: "rootsig",
	}
	return stageDX[stage] + levelDX
}

func utilSpirvTarget(features []fsl.Feature, b *fsl.ShaderBinary) string {
	if fsl.HasFeature(features, fsl.FeatureRaytracing) {
		return "spirv1.4"
	}
	if b.WaveopsFlags != fsl.WaveOpsNone {
		return "spirv1.3"
	}
	return "spirv1.0"
}

func utilShaderTargetMetal(platform fsl.Platform, b *fsl.ShaderBinary) string {
	if fsl.HasFeature(b.Features, fsl.FeatureRaytracing) || fsl.HasFeature(b.Features, fsl.FeatureAtomics64) {
		return "2.4"
	}
	return "2.3"
}

type compiledDerivative struct {
	hash uint64
	code []byte
}

// CompileBinary compiles generated shader source to platform binary and packages it.
func CompileBinary(platform fsl.Platform, debug bool, b *fsl.ShaderBinary, src, dst string) error {
	os.Remove(dst)

	if runtime.GOOS == "windows" {
		if strings.HasPrefix(src, "//") {
			src = strings.Replace(src, "//", "\\\\", 1)
		}
		if strings.HasPrefix(dst, "//") {
			dst = strings.Replace(dst, "//", "\\\\", 1)
		}
	}

	cfg, ok := configs[platform]
	if !ok {
		return fmt.Errorf("no compiler config for platform %s", platform)
	}
	bin, err := getCompilerFromEnv(cfg.envVar, cfg.subpath)
	if err != nil {
		return err
	}

	var compiledDerivatives []compiledDerivative

	for derivIdx, derivative := range b.Derivatives[platform] {
		var params []string
		for _, def := range derivative {
			params = append(params, "-D"+def)
		}
		for _, ft := range b.Features {
			params = append(params, fmt.Sprintf("-DFT_%s", ft.String()))
		}
		if debug {
			params = append(params, "-D_DEBUG")
		} else {
			params = append(params, "-DNDEBUG")
		}

		var compiledPath string

		switch {
		case platform == fsl.PlatformVulkan || platform == fsl.PlatformAndroidVulkan:
			compiledPath = fmt.Sprintf("%s_%d.spv", dst, len(compiledDerivatives))
			if debug {
				params = append(params, "-g")
			} else {
				params = append(params, "-g0")
			}
			params = append(params, "-V", src, "-o", compiledPath, "-I"+FSLBasePath)
			params = append(params, "-S", b.Stage.LowerName())
			params = append(params, "--target-env", utilSpirvTarget(b.Features, b))

		case platform == fsl.PlatformDirect3D12:
			compiledPath = fmt.Sprintf("%s_%d.dxil", dst, len(compiledDerivatives))
			if debug {
				params = append(params, "/Zi", "-Qembed_debug")
			} else {
				params = append(params, "-Qstrip_reflect")
			}
			params = append(params, "/T", utilShaderTargetDX(b.Stage, b.Features))
			params = append(params, "/I", FSLBasePath, "/Fo", compiledPath, src)
			params = append(params, "-flegacy-macro-expansion")
			if b.Stage == fsl.StageRootSig {
				if strings.Contains(compiledPath, "compute.rootsig") {
					params = append(params, "/E", "ComputeRootSignature")
				} else {
					params = append(params, "/E", "DefaultRootSignature")
				}
			} else {
				params = append(params, "-Qstrip_rootsignature")
			}

		case platform == fsl.PlatformMacOS:
			compiledPath = fmt.Sprintf("%s_%d.air", dst, len(compiledDerivatives))
			if runtime.GOOS != "windows" {
				params = append([]string{"-sdk", "macosx", "metal"}, params...)
			}
			params = append(params, "-I", FSLBasePath, "-dD", src, "-o", compiledPath)
			if fsl.HasFeature(b.Features, fsl.FeatureInvariant) {
				params = append(params, "-fpreserve-invariance")
			}
			params = append(params, fmt.Sprintf("-std=macos-metal%s", utilShaderTargetMetal(platform, b)))
			params = append(params, "-Wno-unused-variable")
			if debug && runtime.GOOS != "windows" {
				params = append(params, "-gline-tables-only")
			}

		case platform == fsl.PlatformIOS:
			compiledPath = fmt.Sprintf("%s_%d.air", dst, len(compiledDerivatives))
			if runtime.GOOS != "windows" {
				params = append([]string{"-sdk", "iphoneos", "metal"}, params...)
				params = append(params, "-mios-version-min=11.0")
			}
			params = append(params, "-I", FSLBasePath, "-dD", src, "-o", compiledPath)
			if fsl.HasFeature(b.Features, fsl.FeatureInvariant) {
				params = append(params, "-fpreserve-invariance")
			}
			params = append(params, fmt.Sprintf("-std=ios-metal%s", utilShaderTargetMetal(platform, b)))
			params = append(params, "-Wno-unused-variable")
			if debug && runtime.GOOS != "windows" {
				params = append(params, "-gline-tables-only")
			}
		}

		cmd := exec.Command(bin, params...)
		output, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("compilation failed for %s: %s\n%s", src, err, string(output))
		}

		code, err := os.ReadFile(compiledPath)
		if err != nil {
			return fmt.Errorf("cannot read compiled binary %s: %w", compiledPath, err)
		}

		compiledDerivatives = append(compiledDerivatives, compiledDerivative{
			hash: uint64(derivIdx),
			code: code,
		})

		if !strings.HasPrefix(compiledPath, dst) {
			os.Remove(compiledPath)
		}
	}

	return writePackedBinary(dst, b, compiledDerivatives)
}

// writePackedBinary writes the @FSL combined binary format.
func writePackedBinary(dst string, b *fsl.ShaderBinary, derivatives []compiledDerivative) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()

	// FSLHeader.mMagic
	f.Write([]byte("@FSL"))
	// FSLHeader.mDerivativeCount
	binary.Write(f, binary.LittleEndian, uint32(len(derivatives)))

	// FSLMetadata
	useMultiView := uint32(0)
	if fsl.HasFeature(b.Features, fsl.FeatureMultiview) {
		useMultiView = 1
	}
	binary.Write(f, binary.LittleEndian, useMultiView)

	useICB := uint32(0)
	if fsl.HasFeature(b.Features, fsl.FeatureICB) {
		useICB = 1
	}
	binary.Write(f, binary.LittleEndian, useICB)

	// NumThreads + padding
	binary.Write(f, binary.LittleEndian, uint32(b.NumThreads[0]))
	binary.Write(f, binary.LittleEndian, uint32(b.NumThreads[1]))
	binary.Write(f, binary.LittleEndian, uint32(b.NumThreads[2]))
	binary.Write(f, binary.LittleEndian, uint32(0)) // padding

	// OutputTypesMask
	binary.Write(f, binary.LittleEndian, b.OutputTypesMask)

	// Derivative table
	numDerivatives := len(derivatives)
	dataStart := int64(f.Fd()) // We need to calculate offset
	// Each derivative entry is 24 bytes (hash:8 + offset:8 + size:8)
	headerSize := 4 + 4 + 4 + 4 + 16 + 4 // magic + count + multiview + icb + threads + outputtypes
	tableSize := numDerivatives * 24
	currentDataStart := uint64(headerSize + tableSize)

	for _, cd := range derivatives {
		binary.Write(f, binary.LittleEndian, cd.hash)
		binary.Write(f, binary.LittleEndian, currentDataStart)
		binary.Write(f, binary.LittleEndian, uint64(len(cd.code)))
		currentDataStart += uint64(len(cd.code))
	}
	_ = dataStart

	// Derivative code
	for _, cd := range derivatives {
		f.Write(cd.code)
	}

	return nil
}
