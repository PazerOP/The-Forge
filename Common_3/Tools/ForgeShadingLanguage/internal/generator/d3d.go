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

// D3DGenerator generates HLSL for D3D12.
type D3DGenerator struct {
	Platform fsl.Platform
}

func replaceD3DResourceRegister(registerSubstr, newRegister string) string {
	openIdx := strings.Index(registerSubstr, "(")
	commaIdx := strings.Index(registerSubstr, ",")
	if openIdx != -1 && commaIdx != -1 {
		registerSubstr = registerSubstr[:openIdx+1] + newRegister + registerSubstr[commaIdx:]
	}
	return registerSubstr
}

func replaceD3DRegisterDeclaration(line, newRegStr string) string {
	regIdx := strings.Index(line, "register")
	if regIdx != -1 {
		line = line[:regIdx] + " " + newRegStr
	}
	return line
}

func (g *D3DGenerator) Generate(debug bool, binary *fsl.ShaderBinary, dst string) (int, []Dependency, error) {
	platform := g.Platform
	src := binary.PreprocessedSrcs[platform]

	shader := fsl.GetShader(platform, binary, src, dst)
	binary.WaveopsFlags = shader.WaveopsFlags
	fsl.GetFnTable(shader.Lines)

	shaderSrc := fsl.GetHeader()

	shaderSrc = append(shaderSrc, fmt.Sprintf("#define %s\n", fsl.PlatformLang[platform]))
	if platform.String() != fsl.PlatformLang[platform] {
		shaderSrc = append(shaderSrc, fmt.Sprintf("#define %s\n", platform.String()))
	}
	shaderSrc = append(shaderSrc, "#define STAGE_"+shader.Stage.String()+"\n")

	if shader.WaveopsFlags != fsl.WaveOpsNone {
		shaderSrc = append(shaderSrc, "#define ENABLE_WAVEOPS(flags)\n")
	}

	// Embed d3d header
	headerPath := filepath.Join(IncludesDir, "d3d.h")
	headerData, err := os.ReadFile(headerPath)
	if err != nil {
		return 1, nil, fmt.Errorf("cannot read d3d.h: %w", err)
	}
	shaderSrc = append(shaderSrc, string(headerData)+"\n")

	var dependencies []Dependency
	var nonuniformresourceindex string
	parsingStruct := ""
	skipSemantics := false
	parsingResources := false
	var setsToCheck []string
	registerIndex := 0

	reWord := regexp.MustCompile(`\w+`)

	for _, li := range fsl.IterLines(shader.Lines) {
		_, lineIndex, line := li.File, li.LineNo, li.Line
		skipLine := false
		stripped := strings.TrimSpace(line)
		srcLenBefore := len(shaderSrc)
		lineTokens := reWord.FindAllString(line, -1)
		_ = lineTokens

		// SRT parsing (non-PSSL path)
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
			} else {
				if len(stripped) > 0 && !strings.HasPrefix(stripped, "#") {
					arrayCount := 1
					reArr := regexp.MustCompile(`\[\s*(\d+)\s*U?\s*\]`)
					if m := reArr.FindStringSubmatch(stripped); len(m) > 1 {
						fmt.Sscanf(m[1], "%d", &arrayCount)
					}
					regStart := strings.Index(stripped, "register")
					if regStart != -1 {
						regSub := stripped[regStart:]
						regSub = strings.ReplaceAll(regSub, " ", "")
						openParen := strings.Index(regSub, "(")
						if openParen != -1 && openParen+1 < len(regSub) {
							resTypeLetter := string(regSub[openParen+1])
							fixLine := false
							fixedRegSub := ""
							switch resTypeLetter {
							case "s", "b", "t", "u":
								fixedRegSub = replaceD3DResourceRegister(regSub, resTypeLetter+fmt.Sprintf("%d", registerIndex))
								registerIndex += arrayCount
								fixLine = true
							}
							if fixLine {
								line = replaceD3DRegisterDeclaration(line, fixedRegSub) + "\n"
							}
						}
					}
				}
			}
		}

		if fsl.IsGroupSharedDecl(line) {
			args := fsl.GetMacro(line)
			if len(args) >= 2 {
				basename := fsl.GetArrayBaseName(args[1])
				shaderSrc = append(shaderSrc, "#define srt_"+basename+" "+basename+"\n")
				line = "groupshared " + args[0] + " " + args[1] + ";\n"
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

		if strings.HasPrefix(strings.TrimSpace(line), "STRUCT(") {
			parsingStruct = fsl.GetMacroSingle(line)
		}

		if parsingStruct != "" && strings.HasPrefix(stripped, "DATA(") {
			dataDecl := fsl.GetMacro(line)
			if skipSemantics || (len(dataDecl) >= 3 && dataDecl[2] == "None") {
				line = fsl.GetWhitespace(line) + dataDecl[0] + " " + dataDecl[1] + ";\n"
			}
			if fsl.HasFeature(binary.Features, fsl.FeatureInvariant) && len(dataDecl) >= 3 && strings.ToUpper(dataDecl[2]) == "SV_POSITION" {
				line = fsl.GetWhitespace(line) + "precise " + strings.TrimSpace(line) + "\n"
			}
		}

		if parsingStruct != "" && strings.Contains(line, "};") {
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex), line)
			skipSemantics = false
			parsingStruct = ""
			continue
		}

		if strings.Contains(line, "_MAIN(") && shader.ReturnType != "" {
			if _, ok := shader.Structs[shader.ReturnType]; !ok {
				if shader.Stage == fsl.StageFrag {
					if !strings.Contains(strings.ToUpper(shader.ReturnType), "SV_DEPTH") {
						line = strings.TrimRight(line, "\n") + ": SV_TARGET\n"
					} else {
						line = strings.TrimRight(line, "\n") + ": SV_DEPTH\n"
					}
				}
				if shader.Stage == fsl.StageVert {
					line = strings.TrimRight(line, "\n") + ": SV_POSITION\n"
					if fsl.HasFeature(binary.Features, fsl.FeatureInvariant) {
						line = "precise " + line
					}
				}
			}
		}

		if strings.Contains(line, "_MAIN(") {
			for _, sa := range shader.StructArgs {
				line = strings.ReplaceAll(line, sa.Type+"("+sa.Var+")", sa.Type+" "+sa.Var)
			}
			for _, fa := range shader.FlatArgs {
				sem := strings.ToUpper(fsl.GetMacroName(fa.Type))
				innertype := fsl.GetMacroSingle(fa.Type)
				ldtype := strings.Index(line, fa.Type)
				if ldtype >= 0 {
					line = line[:ldtype] + innertype + line[ldtype+len(fa.Type):]
					l0 := strings.Index(line[ldtype:], " "+fa.Var) + ldtype + len(fa.Var) + 1
					if l0 > ldtype {
						line = line[:l0] + " : " + sem + line[l0:]
					}
				}
			}
		}

		if strings.Contains(line, "INIT_MAIN") {
			ws := fsl.GetWhitespace(line)
			if shader.ReturnType != "" {
				line = ws + "//" + strings.TrimSpace(line) + "\n"
			}
		}

		if strings.Contains(line, "BeginNonUniformResourceIndex(") {
			args := fsl.GetMacro(line)
			index := args[0]
			nonuniformresourceindex = index
			line = fmt.Sprintf("#define %s NonUniformResourceIndex(%s)\n", nonuniformresourceindex, nonuniformresourceindex)
		}
		if strings.Contains(line, "EndNonUniformResourceIndex()") {
			line = fmt.Sprintf("#undef %s\n", nonuniformresourceindex)
			nonuniformresourceindex = ""
		}

		if matched, _ := regexp.MatchString(`\s*RETURN`, line); matched {
			if shader.ReturnType != "" {
				line = strings.Replace(line, "RETURN", "return ", 1)
			} else {
				line = strings.Replace(line, "RETURN()", "return", 1)
			}
		}

		if strings.Contains(line, "SET_OUTPUT_FORMAT(") {
			line = "//" + line
		}
		if strings.Contains(line, "PS_ZORDER_EARLYZ(") {
			line = "//" + line
		}

		if srcLenBefore != len(shaderSrc) {
			shaderSrc = append(shaderSrc, fmt.Sprintf("#line %d\n", lineIndex))
		}

		if !skipLine {
			shaderSrc = append(shaderSrc, line)
		}
	}

	if err := os.WriteFile(dst, []byte(strings.Join(shaderSrc, "")), 0644); err != nil {
		return 1, nil, err
	}
	return 0, dependencies, nil
}
