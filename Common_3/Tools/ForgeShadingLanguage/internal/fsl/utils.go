// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package fsl

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// FSLAssert prints an error and panics if condition is false.
func FSLAssert(condition bool, filename string, lineno int, message string) {
	if condition {
		return
	}
	if isWindows() {
		fmt.Fprintf(os.Stderr, "%s(%d): ERROR: %s\n", filename, lineno, message)
	} else {
		fmt.Fprintf(os.Stderr, "%s:%d: error: %s\n", filename, lineno, message)
	}
	panic(fmt.Sprintf("FSL assertion failed: %s:%d: %s", filename, lineno, message))
}

func isWindows() bool {
	return os.PathSeparator == '\\'
}

// Fixpath normalises path separators to forward slash.
func Fixpath(rawpath string) string {
	return strings.ReplaceAll(rawpath, string(os.PathSeparator), "/")
}

// GetHeader returns the standard FSL-generated file header.
func GetHeader() []string {
	return []string{
		"//" + strings.Repeat("-", 38) + "\n",
		"// Generated from Forge Shading Language\n",
		"//" + strings.Repeat("-", 38) + "\n",
		"\n",
	}
}

// ----- Macro parsing utilities -----

// GetMacro parses the arguments of a macro call, returning them as a slice.
// For a single argument, returns a slice of length 1.
// Given "FOO(a, b, c)" (just the part from '(' onwards), returns ["a","b","c"].
func GetMacro(line string) []string {
	e := strings.LastIndex(line, ")")
	if e < 0 {
		return []string{line}
	}
	s := strings.Index(line, "(")
	if s < 0 {
		return []string{line}
	}
	args := line[s+1 : e]
	var result []string
	depth := 0
	p := 0
	for i, c := range args {
		if c == '(' {
			depth++
		}
		if c == ')' {
			depth--
		}
		if c == ',' && depth == 0 {
			result = append(result, strings.TrimSpace(args[p:i]))
			p = i + 1
		}
		if i == len(args)-1 {
			result = append(result, strings.TrimSpace(args[p:i+1]))
		}
	}
	if len(result) == 0 {
		return []string{""}
	}
	return result
}

// GetMacroSingle is like GetMacro but returns the first arg as a single string.
func GetMacroSingle(line string) string {
	args := GetMacro(line)
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// GetMacroFirstArg returns the first argument of a macro call.
func GetMacroFirstArg(line string) string {
	result := GetMacro(line)
	return result[0]
}

// GetMacroArg extracts the content between the outermost parentheses.
func GetMacroArg(line string) string {
	s := strings.Index(line, "(")
	e := strings.LastIndex(line, ")")
	if s > -1 && e > -1 {
		return line[s+1 : e]
	}
	return line
}

// GetMacroName returns the part before the first '('.
func GetMacroName(line string) string {
	br := strings.Index(line, "(")
	if br > -1 {
		return strings.TrimSpace(line[:br])
	}
	return strings.TrimSpace(line)
}

// IsMacro returns true if line looks like a macro call (has matching parens).
func IsMacro(line string) bool {
	return strings.Contains(line, "(") && strings.Contains(line, ")")
}

// ----- Array utilities -----

// IsArray returns true if name contains array brackets.
func IsArray(name string) bool {
	return strings.Contains(name, "[") && strings.Contains(name, "]")
}

// GetArrayBaseName returns the name before the first '['.
func GetArrayBaseName(name string) string {
	i := strings.Index(name, "[")
	if i < 0 {
		return name
	}
	return name[:i]
}

// GetArrayLenFlat returns the raw string between brackets.
func GetArrayLenFlat(n string) string {
	s := strings.Index(n, "[")
	e := strings.Index(n, "]")
	if s < 0 || e < 0 {
		return ""
	}
	return n[s+1 : e]
}

// GetArrayLen resolves the array length to an integer using defines.
func GetArrayLen(defines map[string]string, n string) int {
	arrlen := GetArrayLenFlat(n)
	arrlen = strings.TrimSpace(arrlen)
	if v, err := strconv.Atoi(arrlen); err == nil {
		return v
	}
	if val, ok := defines[arrlen]; ok {
		val = strings.TrimSpace(val)
		if v, err := strconv.Atoi(val); err == nil {
			return v
		}
	}
	panic(fmt.Sprintf("Could not deduce array size for %s", n))
}

// ResolveName resolves a possibly-arrayed name using defines.
func ResolveName(defines map[string]string, name string) string {
	if IsArray(name) {
		arrLen := GetArrayLen(defines, name)
		i := strings.Index(name, "[")
		j := strings.Index(name, "]")
		return name[:i+1] + strconv.Itoa(arrLen) + name[j:]
	}
	return name
}

// GetArrayDecl returns the array part of a name (e.g. "[4][2]").
func GetArrayDecl(name string) string {
	l0 := strings.Index(name, "[")
	if l0 > -1 {
		return name[l0:]
	}
	return ""
}

// GetArrayDims returns the number of array dimensions.
func GetArrayDims(name string) int {
	return strings.Count(name, "[")
}

// ----- Type utilities -----

// IsBaseType returns true if dtype is a fundamental type.
func IsBaseType(dtype string) bool {
	types := map[string]bool{
		"void": true, "int": true, "uint": true,
		"uint2": true, "uint3": true, "uint4": true,
		"atomic_uint": true, "uint64_t": true,
		"float": true, "float2": true, "float3": true, "float4": true,
		"ByteBuffer": true, "RWByteBuffer": true,
		"row_major(float4x4)": true, "float4x4": true,
	}
	return types[dtype]
}

// GetInterpolationModifier maps CENTROID(X)/FLAT(X) to centroid/flat.
func GetInterpolationModifier(dtype string) string {
	lower := strings.ToLower(dtype)
	if strings.Contains(lower, "flat") {
		return "flat"
	}
	if strings.Contains(lower, "centroid") {
		return "centroid"
	}
	return ""
}

// GetWhitespace returns the leading whitespace of a line.
func GetWhitespace(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}

// IsGroupSharedDecl returns true if line is a GroupShared variable declaration.
func IsGroupSharedDecl(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "GroupShared") && strings.Contains(line, ";")
}

// ----- Stage detection from entry point -----

// GetStageFromEntry detects the shader stage from an entry point line.
// Returns (stage, position) or (StageNone, -1).
func GetStageFromEntry(line string) (Stage, int) {
	entries := map[Stage]string{
		StageVert: "VS_MAIN",
		StageFrag: "PS_MAIN",
		StageComp: "CS_MAIN",
	}
	for stage, entryName := range entries {
		loc := strings.Index(line, entryName)
		if loc > -1 {
			return stage, loc
		}
	}
	return StageNone, -1
}

// ----- Line iteration with #line tracking -----

// LineInfo holds file/line context for a source line.
type LineInfo struct {
	File   string
	LineNo int
	Line   string
}

// IterLines yields (file, lineno, line) triples, tracking #line directives.
func IterLines(lines []string) []LineInfo {
	var result []LineInfo
	file := ""
	lineno := 0
	for _, line := range lines {
		trimmed := line
		if strings.HasPrefix(trimmed, "#line ") || strings.HasPrefix(trimmed, "# ") {
			parts := strings.SplitN(trimmed, " ", 3)
			if len(parts) >= 3 {
				if n, err := strconv.Atoi(parts[1]); err == nil {
					lineno = n - 1
				}
				file = strings.Trim(parts[2], "\"'\r\n")
			} else if len(parts) == 2 {
				if n, err := strconv.Atoi(parts[1]); err == nil {
					lineno = n - 1
				}
			}
		} else {
			lineno++
		}
		result = append(result, LineInfo{File: file, LineNo: lineno, Line: line})
	}
	return result
}

// ----- File timestamp utilities -----

// MaxTimestamp returns the newest modification time across a file and all its #includes.
func MaxTimestamp(filepath_ string) int64 {
	return maxTimestampRecursive(filepath_, nil)
}

func maxTimestampRecursive(fpath string, seen []string) int64 {
	for _, s := range seen {
		if s == fpath {
			return 0
		}
	}
	info, err := os.Stat(fpath)
	if err != nil {
		return 0
	}
	seen = append(seen, fpath)
	mt := info.ModTime().Unix()
	dir := filepath.Dir(fpath)

	data, err := os.ReadFile(fpath)
	if err != nil {
		return mt
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#include") {
			incName := strings.TrimPrefix(trimmed, "#include")
			incName = strings.TrimSpace(incName)
			incName = strings.Trim(incName, "\"<>")
			incPath := filepath.Join(dir, incName)
			incPath = strings.ReplaceAll(incPath, "\\", "/")
			t := maxTimestampRecursive(incPath, seen)
			if t > mt {
				mt = t
			}
		}
	}
	return mt
}

// LineIsSRTDeclaration returns true if the line contains DECLARE_SRT_RESOURCE(.
func LineIsSRTDeclaration(line string) bool {
	return strings.Contains(strings.TrimSpace(line), "DECLARE_SRT_RESOURCE(")
}

// GetSRTTuple extracts the resource tuple from a DECLARE_SRT_RESOURCE line.
func GetSRTTuple(line string) []string {
	return GetMacro(line)
}

// VisibilityFromStage maps a shader stage to a visibility mask string.
func VisibilityFromStage(stage Stage) string {
	masks := map[Stage]string{
		StageVert:  "SHADER_VIS_VS",
		StageFrag:  "SHADER_VIS_PS",
		StageComp:  "SHADER_VIS_CS",
		StageGraph: "SHADER_VIS_GRAPH",
	}
	if m, ok := masks[stage]; ok {
		return m
	}
	return ""
}

// IsNumeric returns true if the string can be parsed as an integer.
func IsNumeric(s string) bool {
	s = strings.TrimSpace(s)
	_, err := strconv.Atoi(s)
	return err == nil
}

// IsIdentChar returns true if ch can appear in an identifier.
func IsIdentChar(ch byte) bool {
	return ch == '_' || unicode.IsLetter(rune(ch)) || unicode.IsDigit(rune(ch))
}
