// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package generator

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/AuroraSky2048/The-Forge/Common_3/Tools/ForgeShadingLanguage/internal/fsl"
)

// MetalGenerator generates MSL for macOS/iOS.
type MetalGenerator struct {
	Platform fsl.Platform
}

var targetToMSLEntry = map[fsl.Stage]string{
	fsl.StageVert: "vertex",
	fsl.StageFrag: "fragment",
	fsl.StageComp: "kernel",
}

func typeToMember(name string) string {
	return "m_" + name
}

func cleaneval(exp string) int {
	// Strip all alpha chars, evaluate simple integer expression
	re := regexp.MustCompile(`[A-Za-z]`)
	exp = re.ReplaceAllString(exp, " ")
	exp = strings.TrimSpace(exp)
	if exp == "" {
		return 0
	}
	v, err := strconv.Atoi(exp)
	if err != nil {
		return 0
	}
	return v
}

func (g *MetalGenerator) Generate(debug bool, binary *fsl.ShaderBinary, dst string) (int, []Dependency, error) {
	platform := g.Platform
	src := binary.PreprocessedSrcs[platform]

	shader := fsl.GetShader(platform, binary, src, dst)
	mslTarget := targetToMSLEntry[shader.Stage]
	binary.WaveopsFlags = shader.WaveopsFlags

	shaderSrc := fsl.GetHeader()
	shaderSrc = append(shaderSrc, "#define METAL\n")
	shaderSrc = append(shaderSrc, fmt.Sprintf("#define TARGET_%s\n", platform.String()))

	if shader.WaveopsFlags != fsl.WaveOpsNone {
		shaderSrc = append(shaderSrc, "#define ENABLE_WAVEOPS(flags)\n")
	}

	if fsl.HasFeature(binary.Features, fsl.FeatureRaytracing) {
		shaderSrc = append(shaderSrc,
			"#include <metal_raytracing>\n",
			"using namespace metal::raytracing;\n",
			"using metal::raytracing::instance_acceleration_structure;\n",
		)
	}

	shaderSrc = append(shaderSrc, "#include \"includes/metal.h\"\n")

	// Resource ID counters
	bufferID := 4
	textureID := 0
	samplerID := 0

	consumeBufferID := func(n int) int {
		v := bufferID
		bufferID += n
		return v
	}
	consumeTextureID := func(n int) int {
		v := textureID
		textureID += n
		return v
	}
	consumeSamplerID := func(n int) int {
		v := samplerID
		samplerID += n
		return v
	}

	var srtSets []string
	abElements := make(map[string][]struct {
		binding string
		elem    []string
	})

	globalReferences := make(map[string]map[string]bool)
	globalReferencePaths := make(map[string]string)
	globalReferenceArgs := make(map[string]string)
	globalFnTable := fsl.GetFnTable(shader.Lines)

	var mainArgs [][]string
	var mainArgsNames []string
	var entryDeclarations []interface{} // string or []string
	attributeIndex := 0

	globalResources := make([]string, 0)
	for _, res := range shader.Resources {
		if len(res) >= 2 {
			globalResources = append(globalResources, res[1])
		}
	}
	var reGlobalResources []struct {
		replacement string
		re          *regexp.Regexp
	}

	// First pass: collect global resource references
	parsingMain := false
	globalScopeCount := 0
	reversedFns := make([]struct {
		name string
		loc  [2]int
	}, 0, len(globalFnTable))
	for fn, entry := range globalFnTable {
		reversedFns = append(reversedFns, struct {
			name string
			loc  [2]int
		}{fn, entry.InsertLoc})
	}

	for i, line := range shader.Lines {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		if fsl.IsGroupSharedDecl(line) {
			args := fsl.GetMacro(line)
			if len(args) >= 2 {
				basename := fsl.GetArrayBaseName(args[1])
				found := false
				for _, gr := range globalResources {
					if gr == basename {
						found = true
						break
					}
				}
				if !found {
					globalResources = append(globalResources, basename)
				}
			}
		}

		if strings.Contains(line, "{") {
			globalScopeCount++
		}
		if strings.Contains(line, "}") {
			globalScopeCount--
		}
		if globalScopeCount == 0 {
			continue
		}

		for _, gr := range globalResources {
			resName := fsl.GetArrayBaseName(gr)
			if strings.Contains(line, resName) && !parsingMain {
				for _, fn := range reversedFns {
					if fn.name == "GetMetalIntersectionParams" {
						continue
					}
					if fn.loc[0] < i {
						if globalReferences[fn.name] == nil {
							globalReferences[fn.name] = make(map[string]bool)
						}
						globalReferences[fn.name][resName] = true
						break
					}
				}
			}
		}

		if strings.Contains(line, "_MAIN(") {
			parsingMain = true
		}
	}

	if shader.WaveopsFlags != fsl.WaveOpsNone {
		globalReferencePaths["simd_lane_id"] = "simd_lane_id"
		globalReferenceArgs["simd_lane_id"] = "const uint simd_lane_id"
	}

	// Declare argument buffers helper
	declareArgumentBuffers := func() []string {
		var abDecl []string
		bufIdx := 0
		for _, freq := range srtSets {
			elements := abElements[freq]
			if len(elements) == 0 {
				bufIdx++
				continue
			}
			argBufType := "SRTSet" + freq
			space := "constant"
			mainArgs = append(mainArgs[:bufIdx], append([][]string{{space, " struct ", argBufType, "& ", argBufType, fmt.Sprintf("[[buffer(%d)]]", bufIdx)}}, mainArgs[bufIdx:]...)...)
			mainArgsNames = append(mainArgsNames[:bufIdx], append([]string{argBufType}, mainArgsNames[bufIdx:]...)...)
			bufIdx++
			abDecl = append(abDecl, "struct "+argBufType+"\n{\n")
			for _, elem := range elements {
				abDecl = append(abDecl, "\t"+strings.Join(elem.elem, "")+";\n")
			}
			abDecl = append(abDecl, "};\n")
		}
		return abDecl
	}

	// Second pass: generate output
	lastResDecl := 0
	var explicitResDecl *int
	globalScopeCount = 0
	parsingSRT := false
	isNoAB := false
	mainEntryLineIndex := -1
	mainBodyLineIndex := -1
	skip := false
	structName := ""
	parsingMain = false

	for _, li := range fsl.IterLines(shader.Lines) {
		_, lineIndex, line := li.File, li.LineNo, li.Line

		if strings.Contains(line, "{") {
			globalScopeCount++
		}
		if strings.Contains(line, "}") {
			globalScopeCount--
		}

		srcLenBefore := len(shaderSrc)

		if strings.Contains(line, "#ifdef NO_FSL_DEFINITIONS") {
			skip = true
		}
		if skip && strings.Contains(line, "#endif") {
			skip = false
			continue
		}
		if skip {
			continue
		}

		stripped := strings.TrimSpace(line)

		if strings.HasPrefix(stripped, "STRUCT(") {
			structName = fsl.GetMacroSingle(line)
		}
		if structName != "" && strings.Contains(line, "};") {
			structName = ""
		}

		if strings.Contains(line, "EARLY_FRAGMENT_TESTS") {
			line = "[[early_fragment_tests]]\n"
		}

		// Shader I/O
		if structName != "" && strings.HasPrefix(stripped, "DATA(") {
			args := fsl.GetMacro(line)
			if len(args) < 3 {
				shaderSrc = append(shaderSrc, line)
				continue
			}
			dtype, name, sem := args[0], args[1], args[2]
			semUpper := strings.ToUpper(sem)

			if shader.ReturnType != "" && strings.Contains(shader.ReturnType, structName) {
				interpMod := fsl.GetInterpolationModifier(dtype)
				if interpMod != "" {
					dtype = fsl.GetMacroSingle(dtype)
				}

				outputSemantic := ""
				switch {
				case strings.Contains(semUpper, "SV_POSITION"):
					outputSemantic = "[[position]]"
					if fsl.HasFeature(binary.Features, fsl.FeatureInvariant) {
						outputSemantic = "[[position, invariant]]"
					}
				case strings.Contains(semUpper, "SV_POINTSIZE"):
					outputSemantic = "[[point_size]]"
				case strings.Contains(semUpper, "SV_DEPTH"):
					outputSemantic = "[[depth(any)]]"
				case strings.Contains(semUpper, "SV_RENDERTARGETARRAYINDEX"):
					outputSemantic = "[[render_target_array_index]]"
				case strings.Contains(semUpper, "SV_COVERAGE"):
					outputSemantic = "[[sample_mask]]"
				}

				if colorLoc := strings.Index(semUpper, "SV_TARGET"); colorLoc > -1 {
					colorIdx := semUpper[colorLoc+len("SV_TARGET"):]
					if strings.Contains(dtype, "uint") {
						ci, _ := strconv.Atoi(colorIdx)
						binary.OutputTypesMask |= (1 << uint(ci))
					}
					if colorIdx == "" {
						colorIdx = "0"
					}
					outputSemantic = "[[color(" + colorIdx + ")]]"
				}

				shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex))
				shaderSrc = append(shaderSrc, fsl.GetWhitespace(line)+dtype+" "+name+" "+outputSemantic+";\n")
				continue
			} else if shader.IsInputStruct(structName) {
				attribute := ""
				if shader.Stage == fsl.StageVert {
					attribute = fmt.Sprintf("[[attribute(%d)]]", attributeIndex)
					attributeIndex++
				} else if shader.Stage == fsl.StageFrag {
					interpMod := fsl.GetInterpolationModifier(dtype)
					if strings.Contains(semUpper, "SV_POSITION") {
						attribute = "[[position]]"
						varName := shader.GetInputStructVar(structName)
						entryDeclarations = append(entryDeclarations, fmt.Sprintf("%s.%s.w = rcp(%s.%s.w);", varName, name, varName, name))
					} else if strings.Contains(semUpper, "SV_RENDERTARGETARRAYINDEX") {
						attribute = "[[render_target_array_index]]"
					} else if interpMod != "" {
						attribute = "[[" + interpMod + "]]"
						dtype = fsl.GetMacroSingle(dtype)
					}
				}
				shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex))
				shaderSrc = append(shaderSrc, fsl.GetWhitespace(line)+dtype+" "+name+" "+attribute+";\n")
				continue
			}
		}

		if fsl.IsGroupSharedDecl(line) {
			args := fsl.GetMacro(line)
			if len(args) >= 2 {
				basename := fsl.GetArrayBaseName(args[1])
				shaderSrc = append(shaderSrc, "\n\t// Metal GroupShared Declaration: "+basename+"\n")
				entryDeclarations = append(entryDeclarations, []string{"threadgroup " + args[0] + " " + args[1] + ";"})
				arrayDecl := fsl.GetArrayDecl(args[1])
				globalReferencePaths[basename] = basename
				globalReferenceArgs[basename] = "threadgroup " + args[0] + " (&" + basename + ")" + arrayDecl
				shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex))
				shaderSrc = append(shaderSrc, "\t// End of GroupShared Declaration: "+basename+"\n")
				continue
			}
		}

		if strings.Contains(stripped, "BEGIN_SRT_NO_AB") && !parsingSRT {
			isNoAB = true
		}
		if strings.Contains(stripped, "BEGIN_SRT") && !parsingSRT {
			parsingSRT = true
		}
		if strings.Contains(stripped, "END_SRT(") {
			parsingSRT = false
			v := len(shaderSrc) + 1
			explicitResDecl = &v
		}

		// Consume resources
		if fsl.LineIsSRTDeclaration(line) {
			resource := fsl.GetSRTTuple(line)
			if len(resource) < 3 {
				shaderSrc = append(shaderSrc, line)
				continue
			}
			resType, resName, freq := resource[0], resource[1], resource[2]
			baseName := fsl.GetArrayBaseName(resName)

			isEmbedded := !strings.Contains(resType, "RW") && !strings.HasPrefix(resType, "WTex") && !strings.HasPrefix(resType, "RTex3D")
			if isNoAB {
				isEmbedded = false
			}
			if fsl.HasFeature(binary.Features, fsl.FeatureICB) || fsl.HasFeature(binary.Features, fsl.FeatureRaytracing) {
				isEmbedded = true
			}
			if strings.Contains(resType, "SamplerState") || strings.Contains(resType, "SamplerComparisonState") {
				isEmbedded = false
			}

			found := false
			for _, s := range srtSets {
				if s == freq {
					found = true
					break
				}
			}
			if !found {
				srtSets = append(srtSets, freq)
				abElements[freq] = nil
			}

			if !isEmbedded {
				isArr := fsl.IsArray(resName)
				arrayLen := 1
				if isArr {
					arrayLen = cleaneval(fsl.GetArrayLenFlat(resName))
				}

				prefix := ""
				postfix := " "
				isBuf := strings.Contains(resType, "Buffer") || strings.Contains(resType, "CBUFFER")

				fr := -1
				for i, s := range srtSets {
					if s == freq {
						fr = i
						break
					}
				}
				nameWithFreq := fmt.Sprintf("_fslF%d_%s", fr, baseName)

				if isBuf {
					if strings.Contains(resType, "RW") {
						prefix = "device "
					} else {
						prefix = "const device "
					}
					postfix = "* "
					if strings.Contains(resType, "CBUFFER") {
						postfix = "& "
						prefix = "constant "
					}
				}

				var binding string
				if strings.Contains(resType, "Sampler") {
					loc := consumeSamplerID(arrayLen)
					binding = fmt.Sprintf(" [[sampler(%d)]]", loc)
				} else if strings.Contains(fsl.GetMacroName(resType), "Tex") || strings.Contains(fsl.GetMacroName(resType), "Depth") {
					loc := consumeTextureID(arrayLen)
					binding = fmt.Sprintf(" [[texture(%d)]]", loc)
				} else if isBuf {
					loc := consumeBufferID(arrayLen)
					binding = fmt.Sprintf(" [[buffer(%d)]]", loc)
				}

				if isArr && isBuf {
					mainArg := []string{prefix, resType, postfix, fmt.Sprintf("_fslA%d%d_", fr, arrayLen) + baseName, binding, " // main arg ", freq}
					mainArgs = append(mainArgs, mainArg)
					mainArgsNames = append(mainArgsNames, baseName)
					loc, _ := strconv.Atoi(strings.Trim(binding, " [[buffer()]]"))
					_ = loc
					decl := fmt.Sprintf("_fslA%d%d_", fr, arrayLen) + baseName
					for i := 1; i < arrayLen; i++ {
						iBinding := fmt.Sprintf(" [[buffer(%d)]]", consumeBufferID(0)+i)
						sArg := []string{prefix, resType, postfix, fmt.Sprintf("_fslS_%s_%d", baseName, i), iBinding, " // main arg ", freq}
						mainArgs = append(mainArgs, sArg)
						decl += ", " + fmt.Sprintf("_fslS_%s_%d", baseName, i)
					}
					entryDeclarations = append(entryDeclarations, fmt.Sprintf("%s%s%s %s[] = { %s };", prefix, resType, postfix, baseName, decl))
				} else {
					mainArgType := resType
					if isArr {
						mainArgType = fmt.Sprintf("array<%s, %d>", resType, arrayLen)
					}
					mainArg := []string{prefix, mainArgType, postfix, nameWithFreq, binding, " // main arg ", freq}
					mainArgs = append(mainArgs, mainArg)
					mainArgsNames = append(mainArgsNames, resName)
					if strings.Contains(resType, "CBUFFER") {
						entryDeclarations = append(entryDeclarations, fmt.Sprintf("constant %s& %s = %s;", mainArgType, baseName, nameWithFreq))
					} else {
						entryDeclarations = append(entryDeclarations, fmt.Sprintf("%s%s%s %s = %s;", prefix, mainArgType, postfix, baseName, nameWithFreq))
					}
				}
				globalReferencePaths[baseName] = baseName
				if isBuf {
					space := "device"
					if !strings.Contains(resType, "RW") {
						space = "const device"
					}
					if strings.Contains(resType, "CBUFFER") {
						globalReferenceArgs[baseName] = fmt.Sprintf("constant %s& %s", resType, resName)
					} else {
						globalReferenceArgs[baseName] = fmt.Sprintf("%s %s *%s", space, resType, resName)
					}
				} else {
					globalReferenceArgs[baseName] = fmt.Sprintf("thread %s& %s", resType, resName)
				}
			} else {
				// Embedded in argument buffer
				argBufType := "SRTSet" + freq
				var abElem []string
				if strings.Contains(resType, "CBUFFER") {
					abElem = []string{"constant ", resType, "& ", resName}
				} else if strings.Contains(resType, "Buffer") {
					space := " device "
					if !strings.Contains(resType, "RW") {
						space = "const device "
					}
					abElem = []string{space, resType, "* ", resName}
				} else {
					abElem = []string{resType, " ", resName}
				}

				abElements[freq] = append(abElements[freq], struct {
					binding string
					elem    []string
				}{"0", abElem})

				globalReferencePaths[baseName] = argBufType
				globalReferenceArgs[baseName] = "constant struct " + argBufType + "& " + argBufType

				reGlobalResources = append(reGlobalResources, struct {
					replacement string
					re          *regexp.Regexp
				}{
					argBufType + "." + baseName,
					regexp.MustCompile(`\b` + regexp.QuoteMeta(baseName) + `\b`),
				})
			}
			lastResDecl = len(shaderSrc) + 1
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex))
			continue
		}

		// NUM_THREADS
		if strings.Contains(line, "NUM_THREADS(") {
			elems := fsl.GetMacro(line)
			for i, elem := range elems {
				if !fsl.IsNumeric(elem) {
					if val, ok := shader.Defines[elem]; ok {
						elems[i] = val
					}
				}
			}
			if len(elems) >= 3 {
				fmt.Sscanf(elems[0], "%d", &binary.NumThreads[0])
				fmt.Sscanf(elems[1], "%d", &binary.NumThreads[1])
				fmt.Sscanf(elems[2], "%d", &binary.NumThreads[2])
			}
			line = fmt.Sprintf("// [numthreads(%s, %s, %s)]\n", elems[0], elems[1], elems[2])
		}

		// Entry point
		if strings.Contains(line, "_MAIN(") {
			parsingMain = true
			abDecl := declareArgumentBuffers()
			abDeclLoc := lastResDecl
			if explicitResDecl != nil {
				abDeclLoc = *explicitResDecl
			}
			// Insert AB declarations
			if abDeclLoc <= len(shaderSrc) {
				newSrc := make([]string, 0, len(shaderSrc)+len(abDecl))
				newSrc = append(newSrc, shaderSrc[:abDeclLoc]...)
				newSrc = append(newSrc, abDecl...)
				newSrc = append(newSrc, shaderSrc[abDeclLoc:]...)
				shaderSrc = newSrc
			}

			mtlReturnType := "void"
			if shader.ReturnType != "" {
				mtlReturnType = fsl.GetMacroName(shader.ReturnType)
			}

			shaderSrc = append(shaderSrc, mslTarget+" "+mtlReturnType+" "+strings.ReplaceAll(binary.Filename, ".", "_")+"(\n")
			mainEntryLineIndex = len(shaderSrc)
			prefix := "\t"
			for _, sa := range shader.StructArgs {
				shaderSrc = append(shaderSrc, prefix+sa.Type+" "+sa.Var+"[[stage_in]]\n")
				prefix = "\t,"
			}
			for _, fa := range shader.FlatArgs {
				if strings.Contains(strings.ToUpper(fa.Type), "SV_OUTPUTCONTROLPOINTID") {
					continue
				}
				innertype := fsl.GetMacroSingle(fa.Type)
				semtype := fsl.GetMacroName(fa.Type)
				shaderSrc = append(shaderSrc, prefix+innertype+" "+fa.Var+" "+strings.ToUpper(semtype)+"\n")
				prefix = "\t,"
			}

			if shader.WaveopsFlags != fsl.WaveOpsNone {
				shaderSrc = append(shaderSrc, prefix+"uint simd_lane_id [[thread_index_in_simdgroup]]\n")
				shaderSrc = append(shaderSrc, prefix+"uint simdgroup_size [[threads_per_simdgroup]]\n")
				prefix = "\t,"
			}

			for _, arg := range mainArgs {
				shaderSrc = append(shaderSrc, prefix+strings.Join(arg, "")+"\n")
				prefix = "\t,"
			}

			shaderSrc = append(shaderSrc, ")\n")
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex))
			continue
		}

		// Replace global resource references inside functions
		if globalScopeCount > 0 {
			for _, rgr := range reGlobalResources {
				line = rgr.re.ReplaceAllString(line, rgr.replacement)
			}
		}

		if strings.Contains(line, "INIT_MAIN") {
			for _, ed := range entryDeclarations {
				switch v := ed.(type) {
				case string:
					shaderSrc = append(shaderSrc, "\t"+v+"\n")
				case []string:
					shaderSrc = append(shaderSrc, "\t"+strings.Join(v, "")+"\n")
				}
			}
			mainBodyLineIndex = len(shaderSrc)
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex), "//"+line)
			continue
		}

		reReturn := regexp.MustCompile(`(^|\s+)RETURN`)
		if reReturn.MatchString(line) {
			ws := fsl.GetWhitespace(line)
			out := []string{ws + "{\n"}
			if shader.ReturnType == "" {
				out = append(out, ws+"\treturn;\n")
			} else {
				returnValue := fsl.GetMacroSingle(line)
				out = append(out, ws+"\treturn "+returnValue+";\n")
			}
			out = append(out, ws+"}\n")
			shaderSrc = append(shaderSrc, out...)
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex), "//"+line)
			continue
		}

		if srcLenBefore != len(shaderSrc) {
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex))
		}

		if strings.HasPrefix(stripped, "BEGIN_SRT(") || strings.HasPrefix(stripped, "END_SRT(") || strings.HasPrefix(stripped, "BEGIN_SRT_NO_AB(") {
			continue
		}

		shaderSrc = append(shaderSrc, line)
	}

	shaderSrc = append(shaderSrc, "\n")

	// Expand function signatures and calls with global resource references
	for fn, references := range globalReferences {
		fnEntry, ok := globalFnTable[fn]
		if !ok {
			continue
		}
		insertLine := fnEntry.DeclLine
		insertLoc := fnEntry.InsertLoc

		var callAdditions []string
		var signatureAdditions []string
		addedPaths := make(map[string]bool)
		for ref := range references {
			path := globalReferencePaths[ref]
			if path == "" || addedPaths[path] {
				continue
			}
			addedPaths[path] = true
			callAdditions = append(callAdditions, path)
			signatureAdditions = append(signatureAdditions, globalReferenceArgs[ref])
		}

		modifiedSignature := false
		for i, line := range shaderSrc {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}

			if strings.Contains(line, insertLine) {
				col := insertLoc[1]
				if col >= 0 && col < len(line) {
					for _, param := range signatureAdditions {
						if col > 0 && col < len(line) && line[col-1:col+1] == "()" {
							line = line[:col] + param + line[col:]
						} else if col < len(line) {
							line = line[:col] + param + ", " + line[col:]
						}
					}
				}
				shaderSrc[i] = line
				modifiedSignature = true
			} else if modifiedSignature {
				lCall := strings.Index(line, fn+"(")
				if lCall > 0 && (line[lCall-1] == ' ' || line[lCall-1] == '=' || line[lCall-1] == '\t' || line[lCall-1] == '(' || line[lCall-1] == '!') {
					// Find opening paren
					l2 := 0
					counter := 0
					for j, c := range line[lCall+len(fn):] {
						if c == '(' {
							counter++
							if counter == 1 {
								l2 = j + lCall + len(fn) + 1
								break
							}
						}
						if c == ')' {
							counter--
						}
					}
					for _, arg := range callAdditions {
						if l2 > 0 && l2 < len(line) && line[l2-1:l2+1] == "()" {
							line = line[:l2] + arg + line[l2:]
						} else if l2 > 0 && l2 < len(line) {
							line = line[:l2] + arg + ", " + line[l2:]
						}
					}
					shaderSrc[i] = line
				}
			}
		}
	}

	// Optimization pass: remove unused main args
	_ = mainEntryLineIndex
	_ = mainBodyLineIndex

	if err := os.WriteFile(dst, []byte(strings.Join(shaderSrc, "")), 0644); err != nil {
		return 1, nil, err
	}
	return 0, nil, nil
}
