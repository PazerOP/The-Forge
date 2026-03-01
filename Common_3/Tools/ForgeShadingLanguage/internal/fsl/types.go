// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package fsl

import (
	"fmt"
	"strings"
)

// Platform represents a target graphics API/platform.
type Platform int

const (
	PlatformDirect3D11 Platform = iota
	PlatformDirect3D12
	PlatformVulkan
	PlatformMacOS
	PlatformIOS
	PlatformOrbis
	PlatformProspero
	PlatformXbox
	PlatformScarlett
	PlatformSwitch
	PlatformAndroidVulkan
	PlatformQuest
)

var platformNames = map[Platform]string{
	PlatformDirect3D11:    "DIRECT3D11",
	PlatformDirect3D12:    "DIRECT3D12",
	PlatformVulkan:        "VULKAN",
	PlatformMacOS:         "MACOS",
	PlatformIOS:           "IOS",
	PlatformOrbis:         "ORBIS",
	PlatformProspero:      "PROSPERO",
	PlatformXbox:          "XBOX",
	PlatformScarlett:      "SCARLETT",
	PlatformSwitch:        "SWITCH",
	PlatformAndroidVulkan: "ANDROID_VULKAN",
	PlatformQuest:         "QUEST",
}

var nameToPlat = map[string]Platform{}

func init() {
	for p, n := range platformNames {
		nameToPlat[n] = p
	}
}

func (p Platform) String() string {
	if n, ok := platformNames[p]; ok {
		return n
	}
	return fmt.Sprintf("Platform(%d)", int(p))
}

func PlatformFromName(name string) (Platform, bool) {
	p, ok := nameToPlat[strings.ToUpper(name)]
	return p, ok
}

// PlatformLang maps a platform to its shader language family.
var PlatformLang = map[Platform]string{
	PlatformDirect3D11:    "DIRECT3D11",
	PlatformDirect3D12:    "DIRECT3D12",
	PlatformVulkan:        "VULKAN",
	PlatformMacOS:         "METAL",
	PlatformIOS:           "METAL",
	PlatformOrbis:         "ORBIS",
	PlatformProspero:      "PROSPERO",
	PlatformXbox:          "DIRECT3D12",
	PlatformScarlett:      "DIRECT3D12",
	PlatformSwitch:        "VULKAN",
	PlatformAndroidVulkan: "VULKAN",
	PlatformQuest:         "VULKAN",
}

// AllPlatforms returns all defined platforms in order.
func AllPlatforms() []Platform {
	return []Platform{
		PlatformDirect3D11, PlatformDirect3D12, PlatformVulkan,
		PlatformMacOS, PlatformIOS,
		PlatformOrbis, PlatformProspero,
		PlatformXbox, PlatformScarlett,
		PlatformSwitch, PlatformAndroidVulkan, PlatformQuest,
	}
}

// GetTarget returns the target name used in preprocessor defines.
func GetTarget(p Platform) string {
	if p == PlatformAndroidVulkan {
		return "ANDROID"
	}
	return p.String()
}

// Stage represents a shader pipeline stage.
type Stage int

const (
	StageVert    Stage = 0
	StageFrag    Stage = 1
	StageComp    Stage = 2
	StageGeom    Stage = 3
	StageGraph   Stage = 4
	StageRootSig Stage = 6
	StageNone    Stage = 7
)

var stageNames = map[Stage]string{
	StageVert:    "VERT",
	StageFrag:    "FRAG",
	StageComp:    "COMP",
	StageGeom:    "GEOM",
	StageGraph:   "GRAPH",
	StageRootSig: "ROOTSIG",
	StageNone:    "NONE",
}

func (s Stage) String() string {
	if n, ok := stageNames[s]; ok {
		return n
	}
	return fmt.Sprintf("Stage(%d)", int(s))
}

// LowerName returns the lowercase stage name (for compiler flags).
func (s Stage) LowerName() string {
	return strings.ToLower(s.String())
}

// Feature represents optional shader features.
type Feature int

const (
	FeaturePrimID           Feature = 0
	FeatureRaytracing       Feature = 1
	FeatureVRS              Feature = 2
	FeatureMultiview        Feature = 3
	FeatureNoAB             Feature = 5
	FeatureICB              Feature = 6
	FeatureVDP              Feature = 7
	FeatureInvariant        Feature = 8
	FeatureAtomics64        Feature = 9
	FeatureDynamicResources Feature = 10
)

var featureNames = map[Feature]string{
	FeaturePrimID:           "PRIM_ID",
	FeatureRaytracing:       "RAYTRACING",
	FeatureVRS:              "VRS",
	FeatureMultiview:        "MULTIVIEW",
	FeatureNoAB:             "NO_AB",
	FeatureICB:              "ICB",
	FeatureVDP:              "VDP",
	FeatureInvariant:        "INVARIANT",
	FeatureAtomics64:        "ATOMICS_64",
	FeatureDynamicResources: "DYNAMIC_RESOURCES",
}

var nameToFeature = map[string]Feature{}

func init() {
	for f, n := range featureNames {
		nameToFeature[n] = f
	}
}

func (f Feature) String() string {
	if n, ok := featureNames[f]; ok {
		return n
	}
	return fmt.Sprintf("Feature(%d)", int(f))
}

// FeatureFromName returns a Feature from its string name.
func FeatureFromName(name string) (Feature, bool) {
	f, ok := nameToFeature[name]
	return f, ok
}

// FeatureMask defines per-feature platform restrictions.
// Empty slice means the feature applies to all platforms.
var FeatureMask = map[Feature][]Platform{
	FeaturePrimID:           {},
	FeatureRaytracing:       {},
	FeatureVRS:              {},
	FeatureMultiview:        {PlatformQuest},
	FeatureNoAB:             {},
	FeatureICB:              {},
	FeatureVDP:              {},
	FeatureInvariant:        {},
	FeatureAtomics64:        {},
	FeatureDynamicResources: {},
}

// HasFeature checks if a feature is in a feature list.
func HasFeature(features []Feature, f Feature) bool {
	for _, feat := range features {
		if feat == f {
			return true
		}
	}
	return false
}

// WaveopsFlags represents wave operation capability flags.
type WaveopsFlags uint32

const (
	WaveOpsNone              WaveopsFlags = 0x0
	WaveOpsBasicBit          WaveopsFlags = 0x00000001
	WaveOpsVoteBit           WaveopsFlags = 0x00000002
	WaveOpsArithmeticBit     WaveopsFlags = 0x00000004
	WaveOpsBallotBit         WaveopsFlags = 0x00000008
	WaveOpsShuffleBit        WaveopsFlags = 0x00000010
	WaveOpsShuffleRelativBit WaveopsFlags = 0x00000020
	WaveOpsClusteredBit      WaveopsFlags = 0x00000040
	WaveOpsQuadBit           WaveopsFlags = 0x00000080
	WaveOpsPartitionedBitNV  WaveopsFlags = 0x00000100
	WaveOpsAll               WaveopsFlags = 0x7FFFFFFF
)

var waveopsNames = map[string]WaveopsFlags{
	"WAVE_OPS_NONE":               WaveOpsNone,
	"WAVE_OPS_BASIC_BIT":          WaveOpsBasicBit,
	"WAVE_OPS_VOTE_BIT":           WaveOpsVoteBit,
	"WAVE_OPS_ARITHMETIC_BIT":     WaveOpsArithmeticBit,
	"WAVE_OPS_BALLOT_BIT":         WaveOpsBallotBit,
	"WAVE_OPS_SHUFFLE_BIT":        WaveOpsShuffleBit,
	"WAVE_OPS_SHUFFLE_RELATIVE_BIT": WaveOpsShuffleRelativBit,
	"WAVE_OPS_CLUSTERED_BIT":      WaveOpsClusteredBit,
	"WAVE_OPS_QUAD_BIT":           WaveOpsQuadBit,
	"WAVE_OPS_PARTITIONED_BIT_NV": WaveOpsPartitionedBitNV,
	"WAVE_OPS_ALL":                WaveOpsAll,
}

// WaveopsFlagFromName converts a string to a WaveopsFlags value.
func WaveopsFlagFromName(name string) WaveopsFlags {
	if f, ok := waveopsNames[strings.TrimSpace(name)]; ok {
		return f
	}
	return WaveOpsNone
}

// AllWaveopsFlags returns all individual flags (excluding NONE and ALL).
func AllWaveopsFlags() []WaveopsFlags {
	return []WaveopsFlags{
		WaveOpsBasicBit, WaveOpsVoteBit, WaveOpsArithmeticBit,
		WaveOpsBallotBit, WaveOpsShuffleBit, WaveOpsShuffleRelativBit,
		WaveOpsClusteredBit, WaveOpsQuadBit, WaveOpsPartitionedBitNV,
	}
}

// WaveopsFlagName returns the string name for a single flag.
func WaveopsFlagName(f WaveopsFlags) string {
	for name, val := range waveopsNames {
		if val == f {
			return name
		}
	}
	return ""
}

// StructType represents the kind of struct declaration.
type StructType int

const (
	StructTypeCBuffer      StructType = 0
	StructTypePushConstant StructType = 1
	StructTypeStruct       StructType = 2
)
