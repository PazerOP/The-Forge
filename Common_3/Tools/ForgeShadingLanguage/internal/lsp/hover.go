// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package lsp

import (
	"encoding/json"
	"fmt"
	"strings"
)

func (s *Server) handleHover(msg *jsonrpcMessage) {
	var params TextDocumentPositionParams
	json.Unmarshal(msg.Params, &params)

	doc := s.docs.Get(params.TextDocument.URI)
	if doc == nil {
		s.sendResponse(msg.ID, nil)
		return
	}

	lines := strings.Split(doc.Content, "\n")
	if params.Position.Line >= len(lines) {
		s.sendResponse(msg.ID, nil)
		return
	}
	line := lines[params.Position.Line]
	word := wordAtPosition(line, params.Position.Character)
	if word == "" {
		s.sendResponse(msg.ID, nil)
		return
	}

	// Check for FSL macro/keyword documentation
	if info := fslMacroDoc(word); info != "" {
		s.sendResponse(msg.ID, Hover{
			Contents: MarkupContent{Kind: "markdown", Value: info},
		})
		return
	}

	// Check for type documentation
	if info := fslTypeDoc(word); info != "" {
		s.sendResponse(msg.ID, Hover{
			Contents: MarkupContent{Kind: "markdown", Value: info},
		})
		return
	}

	// Check for semantic documentation
	if info := fslSemanticDoc(word); info != "" {
		s.sendResponse(msg.ID, Hover{
			Contents: MarkupContent{Kind: "markdown", Value: info},
		})
		return
	}

	// Check struct definitions
	if doc.Parsed != nil {
		if sym, ok := doc.Parsed.StructMap[word]; ok {
			var fields []string
			for _, child := range sym.Children {
				fields = append(fields, fmt.Sprintf("- `%s` (%s)", child.Name, child.Detail))
			}
			info := fmt.Sprintf("**STRUCT** `%s`\n\nFields:\n%s", sym.Name, strings.Join(fields, "\n"))
			s.sendResponse(msg.ID, Hover{
				Contents: MarkupContent{Kind: "markdown", Value: info},
			})
			return
		}
	}

	s.sendResponse(msg.ID, nil)
}

func fslMacroDoc(word string) string {
	docs := map[string]string{
		"STRUCT": "**STRUCT(Name)**\n\nDeclares a shader struct type with semantic annotations.\n\n```fsl\nSTRUCT(MyStruct)\n{\n    DATA(float4, position, SV_Position);\n    DATA(float2, texcoord, TEXCOORD0);\n};\n```",
		"DATA": "**DATA(type, name, semantic)**\n\nDeclares a field within a STRUCT, specifying its type, name, and semantic binding.\n\n- `type`: The data type (float4, uint, etc.)\n- `name`: The field name\n- `semantic`: The binding semantic (SV_Position, TEXCOORD0, etc.)",
		"PUSH_CONSTANT": "**PUSH_CONSTANT(name, register)**\n\nDeclares a push constant / root constant block. Data is passed directly via the command buffer, avoiding buffer indirection.\n\nArrays are not supported in push constants.",
		"VS_MAIN": "**ReturnType VS_MAIN(InputType param)**\n\nVertex shader entry point. Transforms vertices from object space.\n\n- Input struct fields use vertex attribute semantics\n- Must contain `INIT_MAIN` and `RETURN(output)`",
		"PS_MAIN": "**ReturnType PS_MAIN(InputType param)**\n\nPixel/fragment shader entry point. Computes final pixel color.\n\n- Input struct fields are interpolated from vertex shader outputs\n- Must contain `INIT_MAIN` and `RETURN(output)`",
		"CS_MAIN": "**void CS_MAIN(SV_DispatchThreadID(uint3) dtid)**\n\nCompute shader entry point. General-purpose GPU computation.\n\n- Requires `NUM_THREADS(x, y, z)` before the entry point\n- Must contain `INIT_MAIN` and `RETURN()`",
		"INIT_MAIN": "**INIT_MAIN**\n\nInitializes the entry point. Must appear at the start of every shader entry point body.\n\nThis macro handles platform-specific input assembly.",
		"RETURN": "**RETURN(value)** or **RETURN()**\n\nReturns from a shader entry point.\n\n- For vertex/pixel shaders: `RETURN(outputStruct)`\n- For compute shaders: `RETURN()`",
		"NUM_THREADS": "**NUM_THREADS(x, y, z)**\n\nSpecifies the compute shader thread group dimensions.\n\nMust appear before `CS_MAIN`. Values can be constants or #defined macros.",
		"DECLARE_SRT_RESOURCE": "**DECLARE_SRT_RESOURCE(type, name, frequency, binding)**\n\nDeclares a shader resource in the Shader Resource Table.\n\n- `frequency`: set0, set1, etc.\n- `binding`: set = N, binding = M",
		"BEGIN_SRT": "**BEGIN_SRT(name)**\n\nBegins a Shader Resource Table declaration block. Contains frequency sets with resource bindings.",
		"END_SRT": "**END_SRT(name)**\n\nEnds a Shader Resource Table declaration block.",
		"GroupShared": "**GroupShared(type, name[size])**\n\nDeclares thread-group shared memory for compute shaders.\n\nMaps to:\n- HLSL: `groupshared`\n- GLSL: `shared`\n- Metal: `threadgroup`",
		"EARLY_FRAGMENT_TESTS": "**EARLY_FRAGMENT_TESTS**\n\nEnables early depth/stencil testing. Depth test runs before fragment shader execution.",
		"EnablePSInterlock": "**EnablePSInterlock**\n\nEnables pixel shader interlock for ordered access to UAVs from overlapping fragments.",
		"BeginNonUniformResourceIndex": "**BeginNonUniformResourceIndex(index[, maxIndex])**\n\nBegins a non-uniform resource index block. Required when indexing resource arrays with dynamically non-uniform values.",
		"EndNonUniformResourceIndex": "**EndNonUniformResourceIndex()**\n\nEnds a non-uniform resource index block.",
		"ENABLE_WAVEOPS": "**ENABLE_WAVEOPS(flags)**\n\nEnables wave/subgroup operations. Flags: WAVE_OPS_BASIC_BIT, WAVE_OPS_VOTE_BIT, WAVE_OPS_ARITHMETIC_BIT, etc.",
	}
	if d, ok := docs[word]; ok {
		return d
	}
	return ""
}

func fslTypeDoc(word string) string {
	docs := map[string]string{
		"float":  "**float** — 32-bit floating point scalar",
		"float2": "**float2** — 2-component float vector",
		"float3": "**float3** — 3-component float vector",
		"float4": "**float4** — 4-component float vector",
		"float4x4": "**float4x4** — 4×4 float matrix",
		"half":   "**half** — 16-bit floating point scalar\n\nMaps to `min16float` on D3D, `mediump float` on Vulkan, `half` on Metal",
		"uint":   "**uint** — 32-bit unsigned integer",
		"int":    "**int** — 32-bit signed integer",
		"uint64_t": "**uint64_t** — 64-bit unsigned integer (requires FT_ATOMICS_64)",
		"Tex2D":  "**Tex2D(type)** — 2D texture\n\nMaps to: `Texture2D<type>` (D3D), `texture2D` (Vulkan), `texture2d<type>` (Metal)",
		"Tex3D":  "**Tex3D(type)** — 3D texture",
		"TexCube": "**TexCube(type)** — Cube texture",
		"RWTex2D": "**RWTex2D(type)** — Read-write 2D texture (UAV/image)",
		"Buffer": "**Buffer(type)** — Typed buffer\n\nMaps to: `Buffer<type>` (D3D), `buffer` (Vulkan SSBO), `device type*` (Metal)",
		"RWBuffer": "**RWBuffer(type)** — Read-write typed buffer",
		"ByteBuffer": "**ByteBuffer** — Byte address buffer (uint-accessed)",
		"RWByteBuffer": "**RWByteBuffer** — Read-write byte address buffer",
		"SamplerState": "**SamplerState** — Texture sampler state",
		"Depth2D": "**Depth2D(type)** — 2D depth texture",
	}
	if d, ok := docs[word]; ok {
		return d
	}
	return ""
}

func fslSemanticDoc(word string) string {
	upper := strings.ToUpper(word)
	docs := map[string]string{
		"SV_POSITION":               "**SV_Position** — Clip-space position output from vertex shader / fragment position input",
		"SV_TARGET0":                "**SV_Target0** — Render target 0 output color",
		"SV_TARGET1":                "**SV_Target1** — Render target 1 output color",
		"SV_DEPTH":                  "**SV_Depth** — Explicit depth output from pixel shader",
		"SV_VERTEXID":               "**SV_VertexID** — System-generated vertex index",
		"SV_INSTANCEID":             "**SV_InstanceID** — System-generated instance index",
		"SV_DISPATCHTHREADID":       "**SV_DispatchThreadID** — Global compute thread ID (uint3)",
		"SV_GROUPID":                "**SV_GroupID** — Compute work group ID (uint3)",
		"SV_GROUPTHREADID":          "**SV_GroupThreadID** — Thread ID within work group (uint3)",
		"SV_GROUPINDEX":             "**SV_GroupIndex** — Flattened thread index within group (uint)",
		"SV_PRIMITIVEID":            "**SV_PrimitiveID** — Primitive index (requires FT_PRIM_ID for pixel shaders)",
		"SV_RENDERTARGETARRAYINDEX": "**SV_RenderTargetArrayIndex** — Selects render target array slice",
		"SV_COVERAGE":               "**SV_Coverage** — MSAA sample coverage mask",
		"SV_SAMPLEINDEX":            "**SV_SampleIndex** — Per-sample evaluation index",
		"SV_ISFRONTFACE":            "**SV_IsFrontFace** — Triangle winding direction flag",
	}
	if d, ok := docs[upper]; ok {
		return d
	}
	return ""
}
