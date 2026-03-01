// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package generator

import (
	"github.com/AuroraSky2048/The-Forge/Common_3/Tools/ForgeShadingLanguage/internal/fsl"
)

// IncludesDir is set at startup to the path containing the header files.
var IncludesDir string

// Dependency represents a generated dependency file.
type Dependency struct {
	Stage    fsl.Stage
	FilePath string
	FileName string
}

// Generator is the interface that all platform generators implement.
type Generator interface {
	Generate(debug bool, binary *fsl.ShaderBinary, dst string) (int, []Dependency, error)
}

// GetGenerator returns the appropriate generator for a platform.
func GetGenerator(platform fsl.Platform) Generator {
	switch platform {
	case fsl.PlatformDirect3D12:
		return &D3DGenerator{Platform: platform}
	case fsl.PlatformVulkan, fsl.PlatformAndroidVulkan:
		return &VulkanGenerator{Platform: platform}
	case fsl.PlatformMacOS, fsl.PlatformIOS:
		return &MetalGenerator{Platform: platform}
	default:
		return nil
	}
}
