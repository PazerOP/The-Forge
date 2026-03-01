// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package fsl

import (
	"fmt"
	"os"
	"strings"
)

// CollectResources parses STRUCT, PUSH_CONSTANT and DECLARE_SRT_RESOURCE
// declarations from preprocessed source lines.
func CollectResources(lines []string) (
	cbuffers map[string][]StructElement,
	pushConstants map[string][]StructElement,
	structs map[string][]StructElement,
	resources [][]string,
) {
	cbuffers = make(map[string][]StructElement)
	pushConstants = make(map[string][]StructElement)
	structs = make(map[string][]StructElement)

	var currentKey string
	var currentType StructType
	inDecl := false
	parsingSRT := false

	for _, li := range IterLines(lines) {
		fi, ln, line := li.File, li.LineNo, li.Line
		stripped := strings.TrimSpace(line)

		if LineIsSRTDeclaration(line) {
			tuple := GetSRTTuple(line)
			resources = append(resources, tuple)
			FSLAssert(strings.Contains(line, ";"), fi, ln, "Resource declaration requires ;-termination")
		}

		if strings.Contains(stripped, "DECLARE_SRT_BEGIN") {
			parsingSRT = true
		}
		if strings.Contains(stripped, "DECLARE_SRT_END") {
			parsingSRT = false
		}
		_ = parsingSRT

		if inDecl {
			if strings.Contains(line, "DATA(") {
				elems := GetMacro(line)
				FSLAssert(strings.Contains(line, ";"), fi, ln, "Data decl needs to end with semicolon")
				FSLAssert(len(elems) == 3, fi, ln, "Invalid Struct Element declaration")
				elem := StructElement{Type: elems[0], Name: elems[1], Semantic: elems[2]}
				switch currentType {
				case StructTypeCBuffer:
					cbuffers[currentKey] = append(cbuffers[currentKey], elem)
				case StructTypePushConstant:
					pushConstants[currentKey] = append(pushConstants[currentKey], elem)
					if IsArray(elems[1]) {
						FSLAssert(false, fi, ln,
							fmt.Sprintf("PUSH_CONSTANT %q field %q: arrays not supported in push constants", currentKey, elems[1]))
					}
				case StructTypeStruct:
					structs[currentKey] = append(structs[currentKey], elem)
				}
			} else if strings.Contains(line, "};") {
				inDecl = false
				currentKey = ""
			}
			continue
		}

		if strings.Contains(line, "PUSH_CONSTANT(") {
			args := GetMacro(line)
			FSLAssert(len(args) == 2, fi, ln,
				fmt.Sprintf("Malformed PUSH_CONSTANT declaration: %q, should be PUSH_CONSTANT(name, register)", args))
			currentKey = args[0] + "," + args[1]
			currentType = StructTypePushConstant
			pushConstants[currentKey] = nil
			inDecl = true
		} else if strings.Contains(line, "STRUCT(") {
			macro := GetMacroSingle(line)
			currentKey = macro
			currentType = StructTypeStruct
			structs[currentKey] = nil
			inDecl = true
		}
	}

	return
}

// GetEntrySignature extracts the entry point info from source lines.
func GetEntrySignature(filename string, src []string) (stage Stage, ret string, inputs []string, waveops WaveopsFlags) {
	entry := "_MAIN("
	waveops = WaveOpsNone

	for _, li := range IterLines(src) {
		fi, ln, line := li.File, li.LineNo, li.Line

		if strings.Contains(line, "ENABLE_WAVEOPS") {
			macroArg := GetMacroSingle(strings.TrimSpace(line))
			flagParts := strings.Split(macroArg, "|")
			for _, flagStr := range flagParts {
				flagStr = strings.TrimSpace(flagStr)
				waveops |= WaveopsFlagFromName(flagStr)
			}
		}

		loc := strings.Index(line, entry)
		if loc > -1 {
			target, targetLoc := GetStageFromEntry(line)
			FSLAssert(target != StageNone, fi, ln, "Cannot determine Target from '"+line+"'")

			ret = strings.TrimSpace(line[:targetLoc])

			argStr := GetMacroArg(line[loc:])
			if strings.TrimSpace(argStr) == "" {
				inputs = nil
			} else {
				for _, param := range strings.Split(argStr, ",") {
					inputs = append(inputs, strings.TrimSpace(param))
				}
			}
			FSLAssert(ret != "", fi, ln, "Could not determine entry point return type: "+line)
			stage = target
			return
		}
	}

	FSLAssert(false, filename, 0, "Could not determine shader entry point")
	return
}

// GetShader assembles a Shader from preprocessed source.
func GetShader(platform Platform, binary *ShaderBinary, fsl []string, dst string) *Shader {
	cbuffers, pushConstant, structs, resources := CollectResources(fsl)

	var stage Stage
	var entryRet string
	var entryArgs []string
	var waveopsFlags WaveopsFlags

	if binary.Stage == StageGraph || binary.Stage == StageRootSig {
		stage = binary.Stage
		entryRet = "void"
	} else {
		stage, entryRet, entryArgs, waveopsFlags = GetEntrySignature(binary.FSLFilepath, fsl)
	}

	flatArgTypes := map[string]bool{
		"SV_VERTEXID": true, "SV_INSTANCEID": true,
		"SV_GROUPID": true, "SV_DISPATCHTHREADID": true,
		"SV_GROUPTHREADID": true, "SV_GROUPINDEX": true,
		"SV_SAMPLEINDEX": true, "SV_PRIMITIVEID": true,
		"SV_POSITION": true, "SV_OUTPUTCONTROLPOINTID": true,
		"SV_DOMAINLOCATION": true, "SV_SHADINGRATE": true,
		"SV_ISFRONTFACE": true, "SV_COVERAGE": true,
	}

	var structArgs []TypeVar
	var flatArgs []TypeVar

	for _, arg := range entryArgs {
		parts := strings.Fields(arg)
		FSLAssert(len(parts) == 2, binary.FSLFilepath, 0,
			"error FSL: Invalid entry argument: '"+arg+"'")
		argType, argVar := parts[0], parts[1]

		isBuiltin := false
		for flatType := range flatArgTypes {
			if strings.HasPrefix(strings.ToUpper(arg), flatType) {
				flatArgs = append(flatArgs, TypeVar{Type: argType, Var: argVar})
				isBuiltin = true
				break
			}
		}
		if isBuiltin {
			continue
		}

		FSLAssert(structs[argType] != nil || len(structs[argType]) >= 0, binary.FSLFilepath, 0,
			"error FSL: Unknown entry argument: '"+arg+"'")
		structArgs = append(structArgs, TypeVar{Type: argType, Var: argVar})
	}

	shader := NewShader()
	shader.Lines = fsl
	shader.Stage = stage
	shader.FlatArgs = flatArgs
	shader.StructArgs = structArgs
	if entryRet != "void" {
		shader.ReturnType = entryRet
	}
	shader.CBuffers = cbuffers
	shader.Structs = structs
	shader.PushConstant = pushConstant
	shader.Resources = resources
	shader.WaveopsFlags = waveopsFlags

	return shader
}

// GetFnTable builds a table mapping function names to their declaration info.
// Returns map[funcName] -> (declarationLine, insertLine, insertCol).
type FnTableEntry struct {
	DeclLine  string
	InsertLoc [2]int // [line_index, col]
}

func GetFnTable(lines []string) map[string]FnTableEntry {
	table := make(map[string]FnTableEntry)
	scopeCounter := 0
	overloadDetected := false

	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		for _, ch := range line {
			if ch == '{' {
				scopeCounter++
				if scopeCounter == 1 {
					// Walk backwards to find the function name
					counter := 0
					var function string
					insertLine, insertCol := -1, -1

					for j := i; j >= 0; j-- {
						scanLine := lines[j]
						if j == i {
							// Only scan up to the '{'
							brIdx := strings.Index(scanLine, "{")
							if brIdx >= 0 {
								scanLine = scanLine[:brIdx+1]
							}
						}

						if strings.Contains(scanLine, "STRUCT(") || strings.Contains(scanLine, "struct ") || strings.Contains(scanLine, "=") {
							break
						}

						for k := len(scanLine) - 1; k >= 0; k-- {
							c := scanLine[k]
							if c == ')' {
								counter--
							}
							if c == '(' {
								counter++
								if counter == 0 {
									function = scanLine
									insertLine = j
									insertCol = k
									goto found
								}
							}
						}
					}
				found:
					if function == "" {
						continue
					}

					skip := false
					masks := []string{"STRUCT(", "PUSH_CONSTANT(", "_MAIN("}
					for _, m := range masks {
						if strings.Contains(function, m) {
							skip = true
							break
						}
					}
					if skip {
						continue
					}

					// Extract function name
					parts := strings.Split(strings.SplitN(function, "(", 2)[0], " ")
					fnName := parts[len(parts)-1]
					fnName = strings.TrimSpace(fnName)
					if fnName == "" {
						continue
					}

					if _, exists := table[fnName]; exists {
						overloadDetected = true
						fmt.Fprintf(os.Stderr, "error: function %q is already defined.\n", fnName)
					}
					table[fnName] = FnTableEntry{
						DeclLine:  lines[insertLine],
						InsertLoc: [2]int{insertLine, insertCol},
					}
				}
			}
			if ch == '}' {
				scopeCounter--
			}
		}
	}

	if overloadDetected {
		panic("error: function overloading is not supported.")
	}
	return table
}
