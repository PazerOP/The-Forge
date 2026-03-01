// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package lsp

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// SymbolKind represents the type of FSL symbol.
type SymbolKind int

const (
	SymbolStruct       SymbolKind = iota
	SymbolStructField             // DATA() inside a STRUCT
	SymbolEntryPoint              // VS_MAIN / PS_MAIN / CS_MAIN
	SymbolStageBlock              // #vert ... #end
	SymbolPushConstant            // PUSH_CONSTANT
	SymbolResource                // DECLARE_SRT_RESOURCE
	SymbolFunction                // user function
	SymbolInclude                 // #include
)

// Symbol is a parsed FSL language element.
type Symbol struct {
	Kind     SymbolKind
	Name     string
	Detail   string
	Line     int // 0-based
	EndLine  int // 0-based (for ranges like #vert..#end)
	Col      int
	Children []*Symbol
}

// ParseResult holds the results of an incremental FSL parse.
type ParseResult struct {
	Symbols     []*Symbol
	Diagnostics []Diagnostic
	Includes    []IncludeRef
	StructMap   map[string]*Symbol // name -> struct symbol
}

// IncludeRef tracks an #include directive.
type IncludeRef struct {
	Path    string
	Line    int
	Col     int
	RawPath string // the literal string from the source
}

// Diagnostic is an error/warning from parsing.
type Diagnostic struct {
	Line     int
	Col      int
	EndCol   int
	Message  string
	Severity int // 1=Error, 2=Warning, 3=Info, 4=Hint
}

var (
	reStruct   = regexp.MustCompile(`\bSTRUCT\(\s*(\w+)\s*\)`)
	reData     = regexp.MustCompile(`\bDATA\(([^,]+),\s*(\w+)\s*,\s*(\w+)\s*\)`)
	rePushConst = regexp.MustCompile(`\bPUSH_CONSTANT\(\s*(\w+)\s*,\s*(\w+)\s*\)`)
	reEntryVS  = regexp.MustCompile(`(\w+)\s+VS_MAIN\(`)
	reEntryPS  = regexp.MustCompile(`(\w+)\s+PS_MAIN\(`)
	reEntryCS  = regexp.MustCompile(`(\w+)\s+CS_MAIN\(`)
	reInclude  = regexp.MustCompile(`#include\s+["<]([^">]+)[">]`)
	reResource = regexp.MustCompile(`\bDECLARE_SRT_RESOURCE\(([^)]+)\)`)
	reStage    = regexp.MustCompile(`^#(vert|frag|comp|geom|graph|rootsig)\s+(.+)`)
)

// Parse performs a lightweight parse of FSL source for LSP features.
func Parse(content string, filePath string) *ParseResult {
	result := &ParseResult{
		StructMap: make(map[string]*Symbol),
	}

	lines := strings.Split(content, "\n")
	var currentStruct *Symbol
	var currentStage *Symbol
	var stageBlockStart int = -1

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		// #include
		if m := reInclude.FindStringSubmatchIndex(line); m != nil {
			incPath := line[m[2]:m[3]]
			result.Includes = append(result.Includes, IncludeRef{
				Path:    filepath.Join(filepath.Dir(filePath), incPath),
				Line:    i,
				Col:     m[2],
				RawPath: incPath,
			})
		}

		// Stage markers
		if m := reStage.FindStringSubmatch(trimmed); m != nil {
			stageBlockStart = i
			currentStage = &Symbol{
				Kind:   SymbolStageBlock,
				Name:   "#" + m[1] + " " + m[2],
				Detail: m[1],
				Line:   i,
			}
		}

		if trimmed == "#end" {
			if currentStage != nil {
				currentStage.EndLine = i
				result.Symbols = append(result.Symbols, currentStage)
				currentStage = nil
			} else {
				result.Diagnostics = append(result.Diagnostics, Diagnostic{
					Line: i, Message: "#end without matching stage marker", Severity: 1,
				})
			}
			stageBlockStart = -1
		}

		// STRUCT
		if m := reStruct.FindStringSubmatch(trimmed); m != nil {
			currentStruct = &Symbol{
				Kind: SymbolStruct,
				Name: m[1],
				Line: i,
				Col:  strings.Index(line, "STRUCT"),
			}
		}

		// DATA inside struct
		if currentStruct != nil && reData.MatchString(trimmed) {
			m := reData.FindStringSubmatch(trimmed)
			if len(m) >= 4 {
				currentStruct.Children = append(currentStruct.Children, &Symbol{
					Kind:   SymbolStructField,
					Name:   m[2],
					Detail: strings.TrimSpace(m[1]) + " : " + m[3],
					Line:   i,
					Col:    strings.Index(line, "DATA"),
				})
			}
		}

		// End of struct
		if currentStruct != nil && strings.Contains(trimmed, "};") {
			currentStruct.EndLine = i
			result.Symbols = append(result.Symbols, currentStruct)
			result.StructMap[currentStruct.Name] = currentStruct
			currentStruct = nil
		}

		// PUSH_CONSTANT
		if m := rePushConst.FindStringSubmatch(trimmed); m != nil {
			result.Symbols = append(result.Symbols, &Symbol{
				Kind:   SymbolPushConstant,
				Name:   m[1],
				Detail: "register " + m[2],
				Line:   i,
				Col:    strings.Index(line, "PUSH_CONSTANT"),
			})
		}

		// Entry points
		for _, re := range []*regexp.Regexp{reEntryVS, reEntryPS, reEntryCS} {
			if m := re.FindStringSubmatch(trimmed); m != nil {
				entryName := "VS_MAIN"
				if strings.Contains(trimmed, "PS_MAIN") {
					entryName = "PS_MAIN"
				} else if strings.Contains(trimmed, "CS_MAIN") {
					entryName = "CS_MAIN"
				}
				result.Symbols = append(result.Symbols, &Symbol{
					Kind:   SymbolEntryPoint,
					Name:   entryName,
					Detail: "returns " + m[1],
					Line:   i,
					Col:    strings.Index(line, entryName),
				})
			}
		}

		// DECLARE_SRT_RESOURCE
		if m := reResource.FindStringSubmatch(trimmed); m != nil {
			parts := strings.SplitN(m[1], ",", 4)
			name := ""
			if len(parts) >= 2 {
				name = strings.TrimSpace(parts[1])
			}
			result.Symbols = append(result.Symbols, &Symbol{
				Kind:   SymbolResource,
				Name:   name,
				Detail: strings.TrimSpace(m[1]),
				Line:   i,
				Col:    strings.Index(line, "DECLARE_SRT_RESOURCE"),
			})
		}
	}

	// Check for unclosed stage blocks
	if currentStage != nil {
		_ = stageBlockStart
		result.Diagnostics = append(result.Diagnostics, Diagnostic{
			Line:    currentStage.Line,
			Message: fmt.Sprintf("stage block %q missing #end", currentStage.Name),
			Severity: 1,
		})
	}

	// Check for unclosed struct
	if currentStruct != nil {
		result.Diagnostics = append(result.Diagnostics, Diagnostic{
			Line:    currentStruct.Line,
			Message: fmt.Sprintf("STRUCT(%s) missing closing };", currentStruct.Name),
			Severity: 1,
		})
	}

	return result
}
