// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package fsl

// ShaderBinary holds the parsed data for a single shader binary declaration.
type ShaderBinary struct {
	Stage            Stage
	Features         []Feature
	PreprocessedSrcs map[Platform][]string
	Filename         string
	FSLFilepath      string
	Derivatives      map[Platform][][]string
	NumThreads       [3]int
	WaveopsFlags     WaveopsFlags
	OutputTypesMask  uint32
}

// NewShaderBinary creates a ShaderBinary with initialized maps.
func NewShaderBinary() *ShaderBinary {
	return &ShaderBinary{
		Stage:            StageNone,
		PreprocessedSrcs: make(map[Platform][]string),
		Derivatives:      make(map[Platform][][]string),
	}
}

// Hash returns a deterministic hash used for preprocessor guards.
func (b *ShaderBinary) Hash() uint64 {
	// Replicate Python's abs(hash(binary)) behavior.
	// Python hashes the ShaderBinary object by id, but since we create them
	// sequentially, we use a content-based hash combining stage + filename.
	h := uint64(17)
	h = h*31 + uint64(b.Stage)
	for _, c := range b.Filename {
		h = h*31 + uint64(c)
	}
	for _, f := range b.Features {
		h = h*31 + uint64(f)
	}
	return h
}

// StructElement is a (type, name, semantic) tuple from DATA() declarations.
type StructElement struct {
	Type     string
	Name     string
	Semantic string
}

// Shader holds the fully parsed representation of a shader source.
type Shader struct {
	Lines        []string
	Stage        Stage
	StructArgs   []TypeVar // struct-typed entry arguments
	FlatArgs     []TypeVar // built-in semantic entry arguments
	ReturnType   string
	Defines      map[string]string
	CBuffers     map[string][]StructElement // keyed by "name,register"
	Structs      map[string][]StructElement
	PushConstant map[string][]StructElement // keyed by "name,register"
	Resources    [][]string                 // each is [type, name, freq, binding]
	WaveopsFlags WaveopsFlags
}

// TypeVar is a (type, variable-name) pair.
type TypeVar struct {
	Type string
	Var  string
}

// NewShader creates a Shader with initialized maps.
func NewShader() *Shader {
	return &Shader{
		Stage:        StageNone,
		Defines:      make(map[string]string),
		CBuffers:     make(map[string][]StructElement),
		Structs:      make(map[string][]StructElement),
		PushConstant: make(map[string][]StructElement),
	}
}

// IsInputStruct returns true if the struct name is one of the entry's struct arguments.
func (s *Shader) IsInputStruct(structName string) bool {
	for _, sa := range s.StructArgs {
		if sa.Type == structName {
			return true
		}
	}
	return false
}

// GetInputStructVar returns the variable name for a struct-typed entry argument.
func (s *Shader) GetInputStructVar(structName string) string {
	for _, sa := range s.StructArgs {
		if sa.Type == structName {
			return sa.Var
		}
	}
	return ""
}
