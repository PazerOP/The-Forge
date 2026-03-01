// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AuroraSky2048/The-Forge/Common_3/Tools/ForgeShadingLanguage/internal/fsl"
)

// VulkanGenerator generates GLSL for Vulkan-family platforms.
type VulkanGenerator struct {
	Platform fsl.Platform
}

func beginNonUniformResourceIndex(index string) []string {
	return []string{
		"\n#define NonUniformResourceIndexBlock(" + index + ") \\\n",
	}
}

func endNonUniformResourceIndex(index string) []string {
	return []string{
		"\n",
		"#if VK_EXT_DESCRIPTOR_INDEXING_ENABLED\n",
		"\tNonUniformResourceIndexBlock(nonuniformEXT(" + index + "))\n",
		"#else\n",
		"\tNonUniformResourceIndexBlock(" + index + ")\n",
		"#endif\n",
		"#undef NonUniformResourceIndexBlock\n",
	}
}

func getFormatQualifier(name string) string {
	elemType := fsl.GetMacroFirstArg(name)
	m := map[string]string{
		"uint64_t": "r64ui", "float4": "rgba32f", "float2": "rg32f", "float": "r32f",
		"uint4": "rgba32ui", "uint2": "rg32ui", "uint": "r32ui",
		"int4": "rgba32i", "int2": "rg32i", "int": "r32i",
		"half4": "rgba16f", "half2": "rg16f", "half": "r16f",
		"float3": "rgba8",
	}
	if q, ok := m[elemType]; ok {
		return q
	}
	panic(fmt.Sprintf("Cannot map %s to format qualifier", elemType))
}

func insertBufferArrayIndirections(line, bufferName string) string {
	idBeg := strings.Index(line, bufferName)
	for idBeg > -1 {
		if idBeg == 0 || !fsl.IsIdentChar(line[idBeg-1]) {
			pos := idBeg + len(bufferName)
			valid := true
			for pos < len(line) {
				if line[pos] == '[' {
					pos++
					break
				}
				if line[pos] != ')' && line[pos] != ' ' && line[pos] != '\t' && line[pos] != '\n' {
					valid = false
					break
				}
				pos++
			}
			if valid && pos < len(line) {
				numBr, idEnd := 1, pos
				for idEnd < len(line) {
					if line[idEnd] == '[' {
						numBr++
					} else if line[idEnd] == ']' {
						numBr--
					}
					idEnd++
					if numBr == 0 {
						line = line[:idEnd] + "._data" + line[idEnd:]
						break
					}
				}
			}
		}
		next := strings.Index(line[idBeg+1:], bufferName)
		if next == -1 {
			break
		}
		idBeg = idBeg + 1 + next
	}
	return line
}

func isVkBuffer(decl []string) bool {
	if len(decl) == 0 {
		return false
	}
	return strings.Contains(decl[0], "CBUFFER") || strings.Contains(decl[0], "ROOT_CONSTANT") || strings.Contains(decl[0], "Buffer")
}

func declareVkBuffer(decl []string) []string {
	bufType, name, freq, binding := decl[0], decl[1], decl[2], decl[3]
	dataType := fsl.GetMacroSingle(bufType)
	if strings.Contains(bufType, "ByteBuffer") {
		dataType = "uint"
	}

	access := "readonly"
	if strings.HasPrefix(bufType, "W") {
		access = "writeonly"
	}
	if strings.HasPrefix(bufType, "RW") {
		access = ""
	}
	if strings.Contains(bufType, "CBUFFER") {
		access = "uniform"
	}
	if strings.Contains(bufType, "Coherent") {
		access += " coherent"
	}

	if fsl.IsArray(name) {
		arrName := fsl.GetArrayBaseName(name)
		return []string{
			fmt.Sprintf("layout (std430, %s, %s) %s buffer %sBlock\n", freq, binding, access, arrName),
			fmt.Sprintf("{\n\t%s _data[];\n} %s;\n", dataType, name),
		}
	} else if strings.Contains(bufType, "CBUFFER") {
		return []string{
			fmt.Sprintf("layout (std140, %s, %s) uniform %s\n", freq, binding, name),
			fmt.Sprintf("{\n\t%s %s_data;\n};\n", dataType, name),
			fmt.Sprintf("#define %s %s_data\n", name, name),
		}
	} else if strings.Contains(bufType, "ROOT_CONSTANT") {
		return []string{
			fmt.Sprintf("layout (push_constant) uniform %sBlock ", name),
			fmt.Sprintf("{ %s data;} %s; \n", dataType, name),
		}
	} else {
		return []string{
			fmt.Sprintf("layout (std430, %s, %s) %s buffer %s\n", freq, binding, access, name),
			fmt.Sprintf("{\n\t%s %s_data[];\n};\n", dataType, name),
			fmt.Sprintf("#define %s %s_data\n", name, name),
		}
	}
}

func isRWTexture(decl []string) bool {
	if len(decl) == 0 {
		return false
	}
	dtype := fsl.GetMacroName(decl[0])
	rwTypes := map[string]bool{
		"RasterizerOrderedTex2D": true, "RasterizerOrderedTex2DArray": true,
		"RTex1D": true, "RTex2D": true, "RTex3D": true,
		"RTex1DArray": true, "RTex2DArray": true,
		"WTex1D": true, "WTex2D": true, "WTex3D": true,
		"WTex1DArray": true, "WTex2DArray": true,
		"RWTex1D": true, "RWTex2D": true, "RWTex3D": true,
		"RWTex1DArray": true, "RWTex2DArray": true,
	}
	return rwTypes[dtype]
}

func declareRWTexture(decl []string) []string {
	texType, texName, freq, binding := decl[0], decl[1], decl[2], decl[3]
	access := ""
	if strings.HasPrefix(texType, "WT") {
		access = "writeonly"
	}
	if strings.HasPrefix(texType, "RT") {
		access = "readonly"
	}
	return []string{
		fmt.Sprintf("layout(%s, %s, %s) %s uniform %s %s;\n", freq, binding, getFormatQualifier(texType), access, texType, texName),
	}
}

func genPassthroughGS(shader *fsl.Shader, dst string) {
	gs := fsl.GetHeader()
	gs = append(gs, "// generated pass-through gs\n")
	gs = append(gs, "#version 450\n")
	gs = append(gs, "#extension GL_GOOGLE_include_directive : require\n")
	gs = append(gs, "#include \"includes/vulkan.h\"\n")
	gs = append(gs, "layout (triangles) in;\n")
	gs = append(gs, "layout (triangle_strip, max_vertices = 3) out;\n")

	ll := 0
	var assignment []string
	for _, sa := range shader.StructArgs {
		if elems, ok := shader.Structs[sa.Type]; ok {
			for _, e := range elems {
				sem := strings.ToUpper(e.Semantic)
				if sem == "SV_POSITION" || sem == "SV_POINTSIZE" || sem == "SV_DEPTH" || sem == "SV_RENDERTARGETARRAYINDEX" {
					continue
				}
				gs = append(gs, fmt.Sprintf("layout(location = %d) in %s in_%s[];\n", ll, e.Type, e.Name))
				gs = append(gs, fmt.Sprintf("layout(location = %d) out %s out_%s;\n", ll, e.Type, e.Name))
				assignment = append(assignment, fmt.Sprintf("\t\tout_%s = in_%s[i];\n", e.Name, e.Name))
				ll++
			}
		}
	}
	gs = append(gs, "\nvoid main()\n{\n\tfor(int i = 0; i < 3; i++)\n\t{\n")
	gs = append(gs, "\t\tgl_Position = gl_in[i].gl_Position;\n")
	gs = append(gs, "\t\tgl_PrimitiveID = gl_PrimitiveIDIn;\n")
	gs = append(gs, assignment...)
	gs = append(gs, "\t\tEmitVertex();\n\t}\n}\n")
	os.WriteFile(dst, []byte(strings.Join(gs, "")), 0644)
}

func (g *VulkanGenerator) Generate(debug bool, binary *fsl.ShaderBinary, dst string) (int, []Dependency, error) {
	platform := g.Platform

	binary.Derivatives[platform] = [][]string{{"VK_EXT_DESCRIPTOR_INDEXING_ENABLED=0"}}

	shader := fsl.GetShader(platform, binary, binary.PreprocessedSrcs[platform], dst)
	fsl.GetFnTable(shader.Lines)
	binary.WaveopsFlags = shader.WaveopsFlags

	var dependencies []Dependency
	shaderSrc := fsl.GetHeader()

	version := 450
	extensions := []string{"GL_GOOGLE_include_directive"}

	if fsl.HasFeature(binary.Features, fsl.FeatureRaytracing) {
		if version < 460 {
			version = 460
		}
		extensions = append(extensions, "GL_EXT_ray_query", "GL_EXT_ray_flags_primitive_culling")
	}
	if platform == fsl.PlatformQuest && fsl.HasFeature(binary.Features, fsl.FeatureMultiview) {
		extensions = append(extensions, "GL_OVR_multiview2")
	}

	shaderSrc = append(shaderSrc, fmt.Sprintf("#version %d core\n", version))
	for _, ext := range extensions {
		shaderSrc = append(shaderSrc, fmt.Sprintf("#extension %s : require\n", ext))
	}
	shaderSrc = append(shaderSrc, "precision highp float;\nprecision highp int;\n\n")
	shaderSrc = append(shaderSrc, "#define STAGE_"+shader.Stage.String()+"\n")

	if platform == fsl.PlatformQuest {
		shaderSrc = append(shaderSrc, "#define TARGET_QUEST\n")
	}

	if shader.WaveopsFlags != fsl.WaveOpsNone {
		shaderSrc = append(shaderSrc, "#define ENABLE_WAVEOPS(flags)\n")
		for _, flag := range fsl.AllWaveopsFlags() {
			if shader.WaveopsFlags&flag != 0 {
				shaderSrc = append(shaderSrc, fmt.Sprintf("#define %s\n", fsl.WaveopsFlagName(flag)))
			}
		}
	}

	if fsl.HasFeature(binary.Features, fsl.FeatureInvariant) {
		shaderSrc = append(shaderSrc, "invariant gl_Position;\n")
	}

	if fsl.HasFeature(binary.Features, fsl.FeaturePrimID) && binary.Stage == fsl.StageFrag {
		fn := strings.Replace(dst, "frag", "geom", 1)
		genPassthroughGS(shader, fn)
		dependencies = append(dependencies, Dependency{fsl.StageGeom, fn, filepath.Base(fn)})
	}

	inLocation := 0

	// Embed vulkan header
	headerPath := filepath.Join(IncludesDir, "vulkan.h")
	headerData, err := os.ReadFile(headerPath)
	if err != nil {
		return 1, nil, fmt.Errorf("cannot read vulkan.h: %w", err)
	}
	shaderSrc = append(shaderSrc, string(headerData)+"\n")

	outLocation := 0

	// Collect array buffers for indirection
	var arrBuffs []string
	for _, res := range shader.Resources {
		if len(res) >= 2 && strings.Contains(res[0], "Buffer") && fsl.IsArray(res[1]) {
			arrBuffs = append(arrBuffs, fsl.GetArrayBaseName(res[1]))
		}
	}

	var pushConstant string
	parsingStruct := ""
	nonuniformresourceindex := ""
	parsedEntry := false
	parsingResources := false
	var setsToCheck []string
	registerIndex := 0

	var structDeclarations [][]string
	var inputAssignments [][]string
	var returnAssignments [][]string
	var subs []struct{ pattern, repl string }

	substitutions := map[string]string{
		"min16float(":  "float(",
		"min16float2(": "float2(",
		"min16float3(": "float3(",
		"min16float4(": "float4(",
	}

	// Check return type for render_target_array_index extension
	if shader.ReturnType != "" {
		if elems, ok := shader.Structs[shader.ReturnType]; ok {
			for _, e := range elems {
				if strings.ToUpper(e.Semantic) == "SV_RENDERTARGETARRAYINDEX" {
					shaderSrc = append(shaderSrc, "#extension GL_ARB_shader_viewport_layer_array : enable\n\n")
					break
				}
			}
		}
	}

	for _, li := range fsl.IterLines(shader.Lines) {
		fi, lineIndex, line := li.File, li.LineNo, li.Line
		_ = fi
		skipLine := false
		stripped := strings.TrimSpace(line)
		srcLenBefore := len(shaderSrc)

		if strings.Contains(line, "@fsl_extension") {
			shaderSrc = append(shaderSrc, strings.ReplaceAll(line, "@fsl_extension", "#extension"))
			continue
		}

		if strings.Contains(line, "#ifdef NO_FSL_DEFINITIONS") {
			skipLine = true
		}
		if skipLine && strings.Contains(line, "#endif") {
			skipLine = false
			continue
		}
		if skipLine {
			continue
		}

		// Apply substitutions
		for k, v := range substitutions {
			for strings.Contains(line, k) {
				line = strings.ReplaceAll(line, k, v)
			}
		}

		if strings.HasPrefix(stripped, "STRUCT(") {
			parsingStruct = fsl.GetMacroSingle(line)
		}
		if parsingStruct != "" && strings.Contains(line, "};") {
			if !strings.HasSuffix(line, "\n") {
				line += "\n"
			}
			shaderSrc = append(shaderSrc, line)
			for _, sd := range structDeclarations {
				shaderSrc = append(shaderSrc, strings.Join(sd, "")+"\n")
			}
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex+1))
			structDeclarations = nil
			parsingStruct = ""
			continue
		}

		// Handle struct DATA declarations
		if parsingStruct != "" && strings.HasPrefix(stripped, "DATA(") {
			args := fsl.GetMacro(line)
			if len(args) < 3 {
				shaderSrc = append(shaderSrc, line)
				continue
			}
			elemDtype, elemName, sem := args[0], args[1], args[2]

			// Handle entry return type
			if shader.ReturnType != "" && strings.Contains(shader.ReturnType, parsingStruct) {
				outVar := "out_" + shader.ReturnType
				semUpper := strings.ToUpper(sem)
				interpMod := fsl.GetInterpolationModifier(elemDtype)
				if interpMod != "" {
					elemDtype = fsl.GetMacroSingle(elemDtype)
				}
				basename := fsl.GetArrayBaseName(elemName)
				outputDatapath := outVar + "_" + elemName

				switch semUpper {
				case "SV_POSITION":
					outputDatapath = "gl_Position"
				case "SV_POINTSIZE":
					outputDatapath = "gl_PointSize"
				case "SV_DEPTH":
					outputDatapath = "gl_FragDepth"
				case "SV_RENDERTARGETARRAYINDEX":
					outputDatapath = "gl_Layer"
				case "SV_COVERAGE":
					outputDatapath = "gl_SampleMask[0]"
				default:
					outPrefix := ""
					if interpMod != "" {
						outPrefix = interpMod + " "
					}
					ref := []string{
						fmt.Sprintf("layout(location = %d) %sout(%s) %s;", outLocation, outPrefix, elemDtype, outputDatapath),
					}
					structDeclarations = append(structDeclarations, ref)
				}

				if fsl.IsArray(elemName) {
					returnAssignments = append(returnAssignments, []string{outVar, "_", basename, " = ", outVar, ".", basename})
					outLocation += fsl.GetArrayLen(shader.Defines, elemName)
				} else {
					if semUpper != "SV_POSITION" && semUpper != "SV_POINTSIZE" && semUpper != "SV_DEPTH" && semUpper != "SV_RENDERTARGETARRAYINDEX" {
						outLocation++
					}
					if outputDatapath == "gl_Layer" {
						returnAssignments = append(returnAssignments, []string{outputDatapath, " = int(", outVar, ".", elemName, ")"})
					} else {
						returnAssignments = append(returnAssignments, []string{outputDatapath, " = ", outVar, ".", elemName})
					}
				}
			} else if shader.IsInputStruct(parsingStruct) {
				// Input struct handling
				var_ := shader.GetInputStructVar(parsingStruct)
				semUpper := strings.ToUpper(sem)
				interpMod := fsl.GetInterpolationModifier(elemDtype)
				if interpMod != "" {
					elemDtype = fsl.GetMacroSingle(elemDtype)
				}

				if semUpper == "SV_POINTSIZE" || semUpper == "SV_RENDERTARGETARRAYINDEX" {
					continue
				}

				basename := fsl.GetArrayBaseName(elemName)
				inputValue := semUpper
				if shader.Stage != fsl.StageVert {
					inputValue = var_ + "_" + elemName
				}

				inPrefix := ""
				if interpMod != "" {
					inPrefix = " " + interpMod + " "
				}

				ref := []string{fmt.Sprintf("layout(location = %d)%s in(%s) %s;", inLocation, inPrefix, elemDtype, inputValue)}

				if semUpper == "SV_POSITION" && shader.Stage == fsl.StageFrag {
					inputValue = elemDtype + "(float4(gl_FragCoord.xyz, 1.0f / gl_FragCoord.w))"
					ref = nil
				}
				if semUpper == "SV_VERTEXID" {
					inputValue = "gl_VertexIndex"
				}

				assignment := []string{var_, ".", basename, " = ", inputValue}

				if semUpper != "SV_POSITION" {
					inLocation++
				}
				if ref != nil {
					structDeclarations = append(structDeclarations, ref)
				}
				inputAssignments = append(inputAssignments, assignment)
			}
		}

		if fsl.IsGroupSharedDecl(line) {
			args := fsl.GetMacro(line)
			if len(args) >= 2 {
				basename := fsl.GetArrayBaseName(args[1])
				shaderSrc = append(shaderSrc, "#define _Get"+basename+" "+basename+"\n")
				line = "shared " + args[0] + " " + args[1] + ";\n"
			}
		}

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
		}

		if strings.Contains(line, "EARLY_FRAGMENT_TESTS") {
			line = "layout(early_fragment_tests) in;\n"
		}
		if strings.Contains(line, "EnablePSInterlock") {
			line = "#ifdef GL_ARB_fragment_shader_interlock\nlayout(pixel_interlock_ordered) in;\n#endif\n"
		}

		// Handle push constants
		if strings.HasPrefix(stripped, "ROOT_CONSTANT") {
			args := fsl.GetMacro(line)
			if len(args) >= 1 {
				pushConstant = args[0]
			}
		}
		if pushConstant != "" && strings.Contains(line, "};") {
			shaderSrc = append(shaderSrc, "} "+pushConstant+";\n")
			pushConstant = ""
			continue
		}

		// SRT handling
		if strings.HasPrefix(stripped, "BEGIN_SRT(") || strings.HasPrefix(stripped, "BEGIN_SRT_NO_AB(") {
			parsingResources = true
			skipLine = true
		} else if strings.HasPrefix(stripped, "END_SRT(") {
			parsingResources = false
			skipLine = true
		} else if parsingResources {
			if strings.HasPrefix(stripped, "BEGIN_SRT_SET(") {
				registerIndex = 0
				skipLine = true
				found := false
				for _, s := range setsToCheck {
					if s == stripped {
						found = true
						break
					}
				}
				if !found {
					setsToCheck = append(setsToCheck, stripped)
				}
			} else if strings.HasPrefix(stripped, "END_SRT_SET(") {
				skipLine = true
			} else if len(stripped) > 0 && !strings.HasPrefix(stripped, "#") {
				arrayCount := 1
				reArr := regexp.MustCompile(`\[\s*(\d+)\s*U?\s*\]`)
				if m := reArr.FindStringSubmatch(stripped); len(m) > 1 {
					fmt.Sscanf(m[1], "%d", &arrayCount)
				}
				bindStart := strings.Index(stripped, "binding =")
				if bindStart != -1 {
					bindSub := stripped[bindStart:]
					bindEnd := strings.Index(bindSub, ")")
					plusSign := strings.Index(bindSub, "+")
					if plusSign > -1 && (bindEnd == -1 || plusSign < bindEnd) {
						bindEnd = plusSign
					}
					if bindEnd == -1 {
						bindEnd = len(bindSub)
					}
					newBinding := fmt.Sprintf("binding = %d ", registerIndex)
					registerIndex += arrayCount
					line = stripped[:bindStart] + newBinding + stripped[bindStart+bindEnd:] + "\n"
				}
			}
		}

		var resourceDecl []string
		if strings.HasPrefix(stripped, "DECLARE_SRT_RESOURCE(") {
			resourceDecl = fsl.GetMacro(line)
		}

		if skipLine {
			continue
		}

		// Handle buffer resource declarations
		if resourceDecl != nil && isVkBuffer(resourceDecl) {
			shaderSrc = append(shaderSrc, declareVkBuffer(resourceDecl)...)
			if strings.Contains(resourceDecl[0], "ROOT_CONSTANT") && len(resourceDecl) >= 2 {
				subs = append(subs, struct{ pattern, repl string }{
					fmt.Sprintf(`[^} ]\s*\b%s\b`, resourceDecl[1]),
					`${0}.data`,
				})
			}
			continue
		}

		// Handle array buffer indirections
		for _, bufArr := range arrBuffs {
			line = insertBufferArrayIndirections(line, bufArr)
		}

		// Handle RW textures
		if resourceDecl != nil && isRWTexture(resourceDecl) {
			shaderSrc = append(shaderSrc, declareRWTexture(resourceDecl)...)
			continue
		}

		if strings.Contains(line, "BeginNonUniformResourceIndex(") {
			args := fsl.GetMacro(line)
			index := args[0]
			nonuniformresourceindex = index
			shaderSrc = append(shaderSrc, beginNonUniformResourceIndex(nonuniformresourceindex)...)
			binary.Derivatives[platform] = append(binary.Derivatives[platform], []string{"VK_EXT_DESCRIPTOR_INDEXING_ENABLED=1"})
			continue
		}
		if strings.Contains(line, "EndNonUniformResourceIndex()") {
			shaderSrc = append(shaderSrc, endNonUniformResourceIndex(nonuniformresourceindex)...)
			nonuniformresourceindex = ""
			continue
		}
		if nonuniformresourceindex != "" {
			if !strings.HasPrefix(stripped, "#") {
				shaderSrc = append(shaderSrc, strings.TrimRight(line, "\n")+" \\\n")
			}
			continue
		}

		if strings.Contains(line, "_MAIN(") {
			if shader.ReturnType != "" {
				if _, ok := shader.Structs[shader.ReturnType]; !ok {
					shaderSrc = append(shaderSrc, "layout(location = 0) out("+shader.ReturnType+") out_"+shader.ReturnType+";\n")
				}
			}
			shaderSrc = append(shaderSrc, "void main()\n")
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex), "//"+line)
			parsedEntry = true
			continue
		}

		reReturn := regexp.MustCompile(`(^|\s+)RETURN`)
		if parsedEntry && reReturn.MatchString(line) {
			ws := fsl.GetWhitespace(line)
			out := []string{ws + "{\n"}
			if shader.ReturnType != "" {
				outputValue := fsl.GetMacroSingle(line)
				if _, ok := shader.Structs[shader.ReturnType]; !ok {
					out = append(out, ws+"\tout_"+shader.ReturnType+" = "+outputValue+";\n")
				} else {
					out = append(out, ws+"\t"+shader.ReturnType+" out_"+shader.ReturnType+" = "+outputValue+";\n")
				}
			}
			for _, assignment := range returnAssignments {
				out = append(out, ws+"\t"+strings.Join(assignment, "")+";\n")
			}
			out = append(out, ws+"\treturn;\n"+ws+"}\n")
			shaderSrc = append(shaderSrc, out...)
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex), "//"+line)
			continue
		}

		if strings.Contains(line, "INIT_MAIN") {
			for _, sa := range shader.StructArgs {
				shaderSrc = append(shaderSrc, "\t"+sa.Type+" "+sa.Var+";\n")
			}
			for _, assignment := range inputAssignments {
				shaderSrc = append(shaderSrc, "\t"+strings.Join(assignment, "")+";\n")
			}
			for _, fa := range shader.FlatArgs {
				innertype := fsl.GetMacroSingle(fa.Type)
				semtype := fsl.GetMacroName(fa.Type)
				shaderSrc = append(shaderSrc, "\tconst "+innertype+" "+fa.Var+" = "+innertype+"("+strings.ToUpper(semtype)+");\n")
			}
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex), "//"+line)
			continue
		}

		if srcLenBefore != len(shaderSrc) {
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex))
		}

		shaderSrc = append(shaderSrc, line)
	}

	result := strings.Join(shaderSrc, "")
	for _, sub := range subs {
		re := regexp.MustCompile(sub.pattern)
		result = re.ReplaceAllString(result, sub.repl)
	}

	if err := os.WriteFile(dst, []byte(result), 0644); err != nil {
		return 1, nil, err
	}
	return 0, dependencies, nil
}
