// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package lsp

import (
	"encoding/json"
	"strings"
)

// LSP CompletionItemKind constants
const (
	CIKText          = 1
	CIKMethod        = 2
	CIKFunction      = 3
	CIKField         = 5
	CIKVariable      = 6
	CIKClass         = 7
	CIKInterface     = 8
	CIKModule        = 9
	CIKProperty      = 10
	CIKKeyword       = 14
	CIKSnippet       = 15
	CIKEnum          = 13
	CIKEnumMember    = 20
	CIKStruct        = 22
	CIKTypeParameter = 25
)

func (s *Server) handleCompletion(msg *jsonrpcMessage) {
	var params TextDocumentPositionParams
	json.Unmarshal(msg.Params, &params)

	doc := s.docs.Get(params.TextDocument.URI)
	if doc == nil {
		s.sendResponse(msg.ID, CompletionList{})
		return
	}

	line := ""
	lines := strings.Split(doc.Content, "\n")
	if params.Position.Line < len(lines) {
		line = lines[params.Position.Line]
	}

	prefix := ""
	if params.Position.Character <= len(line) {
		prefix = strings.TrimSpace(line[:params.Position.Character])
	}

	var items []CompletionItem

	// Stage markers
	if strings.HasPrefix(prefix, "#") {
		items = append(items, stageCompletions()...)
	}

	// Feature pragmas
	if strings.HasPrefix(prefix, "#pragma") {
		items = append(items, featureCompletions()...)
	}

	// Inside DATA() - semantic completions
	if isInsideDataMacro(line, params.Position.Character) {
		items = append(items, semanticCompletions()...)
	}

	// General FSL keywords
	items = append(items, keywordCompletions()...)

	// Type completions
	items = append(items, typeCompletions()...)

	// Struct names from parsed symbols
	if doc.Parsed != nil {
		for name := range doc.Parsed.StructMap {
			items = append(items, CompletionItem{
				Label:  name,
				Kind:   CIKStruct,
				Detail: "struct",
			})
		}
	}

	// Snippet completions
	items = append(items, snippetCompletions()...)

	s.sendResponse(msg.ID, CompletionList{
		IsIncomplete: false,
		Items:        items,
	})
}

func isInsideDataMacro(line string, col int) bool {
	dataIdx := strings.Index(line, "DATA(")
	if dataIdx < 0 || dataIdx >= col {
		return false
	}
	closeIdx := strings.Index(line[dataIdx:], ")")
	if closeIdx < 0 {
		return true
	}
	return col <= dataIdx+closeIdx
}

func stageCompletions() []CompletionItem {
	return []CompletionItem{
		{Label: "#vert", Kind: CIKKeyword, Detail: "Vertex shader stage", InsertText: "#vert ${1:shader_name}"},
		{Label: "#frag", Kind: CIKKeyword, Detail: "Fragment shader stage", InsertText: "#frag ${1:shader_name}"},
		{Label: "#comp", Kind: CIKKeyword, Detail: "Compute shader stage", InsertText: "#comp ${1:shader_name}"},
		{Label: "#geom", Kind: CIKKeyword, Detail: "Geometry shader stage", InsertText: "#geom ${1:shader_name}"},
		{Label: "#end", Kind: CIKKeyword, Detail: "End shader stage block"},
	}
}

func featureCompletions() []CompletionItem {
	return []CompletionItem{
		{Label: "FT_PRIM_ID", Kind: CIKEnumMember, Detail: "Primitive ID feature"},
		{Label: "FT_RAYTRACING", Kind: CIKEnumMember, Detail: "Raytracing feature"},
		{Label: "FT_VRS", Kind: CIKEnumMember, Detail: "Variable rate shading"},
		{Label: "FT_MULTIVIEW", Kind: CIKEnumMember, Detail: "VR multiview rendering"},
		{Label: "FT_NO_AB", Kind: CIKEnumMember, Detail: "Disable argument buffers (Metal)"},
		{Label: "FT_ICB", Kind: CIKEnumMember, Detail: "Indirect command buffers"},
		{Label: "FT_VDP", Kind: CIKEnumMember, Detail: "Vertex draw parameters"},
		{Label: "FT_INVARIANT", Kind: CIKEnumMember, Detail: "Position invariance"},
		{Label: "FT_ATOMICS_64", Kind: CIKEnumMember, Detail: "64-bit atomic operations"},
		{Label: "FT_DYNAMIC_RESOURCES", Kind: CIKEnumMember, Detail: "Dynamic resource binding"},
	}
}

func semanticCompletions() []CompletionItem {
	return []CompletionItem{
		{Label: "SV_Position", Kind: CIKEnumMember, Detail: "Clip-space vertex position"},
		{Label: "SV_Target0", Kind: CIKEnumMember, Detail: "Render target 0 output"},
		{Label: "SV_Target1", Kind: CIKEnumMember, Detail: "Render target 1 output"},
		{Label: "SV_Target2", Kind: CIKEnumMember, Detail: "Render target 2 output"},
		{Label: "SV_Target3", Kind: CIKEnumMember, Detail: "Render target 3 output"},
		{Label: "SV_Depth", Kind: CIKEnumMember, Detail: "Depth output"},
		{Label: "SV_VertexID", Kind: CIKEnumMember, Detail: "Vertex index"},
		{Label: "SV_InstanceID", Kind: CIKEnumMember, Detail: "Instance index"},
		{Label: "SV_DispatchThreadID", Kind: CIKEnumMember, Detail: "Compute dispatch thread ID"},
		{Label: "SV_GroupID", Kind: CIKEnumMember, Detail: "Compute work group ID"},
		{Label: "SV_GroupThreadID", Kind: CIKEnumMember, Detail: "Thread ID within work group"},
		{Label: "SV_GroupIndex", Kind: CIKEnumMember, Detail: "Flattened thread index in group"},
		{Label: "SV_PrimitiveID", Kind: CIKEnumMember, Detail: "Primitive index"},
		{Label: "SV_RenderTargetArrayIndex", Kind: CIKEnumMember, Detail: "Render target array index"},
		{Label: "SV_Coverage", Kind: CIKEnumMember, Detail: "Sample coverage mask"},
		{Label: "SV_SampleIndex", Kind: CIKEnumMember, Detail: "MSAA sample index"},
		{Label: "SV_IsFrontFace", Kind: CIKEnumMember, Detail: "Front-facing triangle flag"},
		{Label: "TEXCOORD0", Kind: CIKEnumMember, Detail: "Texture coordinate 0"},
		{Label: "TEXCOORD1", Kind: CIKEnumMember, Detail: "Texture coordinate 1"},
		{Label: "TEXCOORD2", Kind: CIKEnumMember, Detail: "Texture coordinate 2"},
		{Label: "TEXCOORD3", Kind: CIKEnumMember, Detail: "Texture coordinate 3"},
		{Label: "COLOR0", Kind: CIKEnumMember, Detail: "Vertex color 0"},
		{Label: "NORMAL", Kind: CIKEnumMember, Detail: "Vertex normal"},
		{Label: "POSITION", Kind: CIKEnumMember, Detail: "Vertex position (attribute)"},
		{Label: "None", Kind: CIKEnumMember, Detail: "No semantic"},
	}
}

func keywordCompletions() []CompletionItem {
	return []CompletionItem{
		{Label: "STRUCT", Kind: CIKKeyword, Detail: "Declare a struct", InsertText: "STRUCT(${1:Name})\n{\n\tDATA(${2:float4}, ${3:field}, ${4:SV_Position});\n};", InsertTextFmt: 2},
		{Label: "DATA", Kind: CIKKeyword, Detail: "Struct field declaration", InsertText: "DATA(${1:float4}, ${2:name}, ${3:TEXCOORD0});", InsertTextFmt: 2},
		{Label: "PUSH_CONSTANT", Kind: CIKKeyword, Detail: "Push constant block", InsertText: "PUSH_CONSTANT(${1:Name}, ${2:b0})\n{\n\tDATA(${3:float4x4}, ${4:transform}, None);\n};", InsertTextFmt: 2},
		{Label: "VS_MAIN", Kind: CIKKeyword, Detail: "Vertex shader entry point", InsertText: "${1:VSOutput} VS_MAIN(${2:VSInput} ${3:In})\n{\n\tINIT_MAIN;\n\t${4:// vertex shader code}\n\tRETURN(${5:Out});\n}", InsertTextFmt: 2},
		{Label: "PS_MAIN", Kind: CIKKeyword, Detail: "Fragment shader entry point", InsertText: "${1:float4} PS_MAIN(${2:PSInput} ${3:In})\n{\n\tINIT_MAIN;\n\t${4:// pixel shader code}\n\tRETURN(${5:result});\n}", InsertTextFmt: 2},
		{Label: "CS_MAIN", Kind: CIKKeyword, Detail: "Compute shader entry point", InsertText: "void CS_MAIN(SV_DispatchThreadID(uint3) ${1:dtid})\n{\n\tINIT_MAIN;\n\t${2:// compute shader code}\n\tRETURN();\n}", InsertTextFmt: 2},
		{Label: "INIT_MAIN", Kind: CIKKeyword, Detail: "Initialize entry point variables"},
		{Label: "RETURN", Kind: CIKKeyword, Detail: "Return from entry point"},
		{Label: "NUM_THREADS", Kind: CIKKeyword, Detail: "Compute thread group size", InsertText: "NUM_THREADS(${1:64}, ${2:1}, ${3:1})", InsertTextFmt: 2},
		{Label: "DECLARE_SRT_RESOURCE", Kind: CIKKeyword, Detail: "Declare SRT resource"},
		{Label: "BEGIN_SRT", Kind: CIKKeyword, Detail: "Begin shader resource table"},
		{Label: "END_SRT", Kind: CIKKeyword, Detail: "End shader resource table"},
		{Label: "BEGIN_SRT_SET", Kind: CIKKeyword, Detail: "Begin SRT frequency set"},
		{Label: "END_SRT_SET", Kind: CIKKeyword, Detail: "End SRT frequency set"},
		{Label: "GroupShared", Kind: CIKKeyword, Detail: "Thread group shared memory"},
		{Label: "EARLY_FRAGMENT_TESTS", Kind: CIKKeyword, Detail: "Enable early depth/stencil"},
		{Label: "EnablePSInterlock", Kind: CIKKeyword, Detail: "Enable pixel shader interlock"},
		{Label: "BeginNonUniformResourceIndex", Kind: CIKKeyword, Detail: "Begin non-uniform resource access"},
		{Label: "EndNonUniformResourceIndex", Kind: CIKKeyword, Detail: "End non-uniform resource access"},
		{Label: "ENABLE_WAVEOPS", Kind: CIKKeyword, Detail: "Enable wave operations"},
		{Label: "SET_OUTPUT_FORMAT", Kind: CIKKeyword, Detail: "Set output format"},
	}
}

func typeCompletions() []CompletionItem {
	return []CompletionItem{
		{Label: "float", Kind: CIKTypeParameter, Detail: "32-bit float"},
		{Label: "float2", Kind: CIKTypeParameter, Detail: "2-component float vector"},
		{Label: "float3", Kind: CIKTypeParameter, Detail: "3-component float vector"},
		{Label: "float4", Kind: CIKTypeParameter, Detail: "4-component float vector"},
		{Label: "float4x4", Kind: CIKTypeParameter, Detail: "4x4 float matrix"},
		{Label: "half", Kind: CIKTypeParameter, Detail: "16-bit float"},
		{Label: "half2", Kind: CIKTypeParameter, Detail: "2-component half vector"},
		{Label: "half4", Kind: CIKTypeParameter, Detail: "4-component half vector"},
		{Label: "int", Kind: CIKTypeParameter, Detail: "32-bit signed integer"},
		{Label: "int2", Kind: CIKTypeParameter, Detail: "2-component int vector"},
		{Label: "int3", Kind: CIKTypeParameter, Detail: "3-component int vector"},
		{Label: "int4", Kind: CIKTypeParameter, Detail: "4-component int vector"},
		{Label: "uint", Kind: CIKTypeParameter, Detail: "32-bit unsigned integer"},
		{Label: "uint2", Kind: CIKTypeParameter, Detail: "2-component uint vector"},
		{Label: "uint3", Kind: CIKTypeParameter, Detail: "3-component uint vector"},
		{Label: "uint4", Kind: CIKTypeParameter, Detail: "4-component uint vector"},
		{Label: "uint64_t", Kind: CIKTypeParameter, Detail: "64-bit unsigned integer"},
		{Label: "bool", Kind: CIKTypeParameter, Detail: "Boolean"},
		{Label: "Tex1D", Kind: CIKTypeParameter, Detail: "1D texture"},
		{Label: "Tex2D", Kind: CIKTypeParameter, Detail: "2D texture"},
		{Label: "Tex3D", Kind: CIKTypeParameter, Detail: "3D texture"},
		{Label: "TexCube", Kind: CIKTypeParameter, Detail: "Cube texture"},
		{Label: "Tex2DArray", Kind: CIKTypeParameter, Detail: "2D texture array"},
		{Label: "TexCubeArray", Kind: CIKTypeParameter, Detail: "Cube texture array"},
		{Label: "Depth2D", Kind: CIKTypeParameter, Detail: "2D depth texture"},
		{Label: "RWTex2D", Kind: CIKTypeParameter, Detail: "Read-write 2D texture"},
		{Label: "RWTex3D", Kind: CIKTypeParameter, Detail: "Read-write 3D texture"},
		{Label: "WTex2D", Kind: CIKTypeParameter, Detail: "Write-only 2D texture"},
		{Label: "Buffer", Kind: CIKTypeParameter, Detail: "Typed buffer"},
		{Label: "RWBuffer", Kind: CIKTypeParameter, Detail: "Read-write typed buffer"},
		{Label: "ByteBuffer", Kind: CIKTypeParameter, Detail: "Byte address buffer"},
		{Label: "RWByteBuffer", Kind: CIKTypeParameter, Detail: "Read-write byte address buffer"},
		{Label: "SamplerState", Kind: CIKTypeParameter, Detail: "Texture sampler"},
		{Label: "SamplerComparisonState", Kind: CIKTypeParameter, Detail: "Comparison sampler"},
	}
}

func snippetCompletions() []CompletionItem {
	return []CompletionItem{
		{
			Label:         "fsl-vertex-shader",
			Kind:          CIKSnippet,
			Detail:        "Complete vertex shader template",
			InsertTextFmt: 2,
			InsertText: `STRUCT(VSInput)
{
	DATA(float3, Position, POSITION);
	DATA(float2, TexCoord, TEXCOORD0);
};

STRUCT(VSOutput)
{
	DATA(float4, Position, SV_Position);
	DATA(float2, TexCoord, TEXCOORD0);
};

$1 VS_MAIN(VSInput In)
{
	INIT_MAIN;
	VSOutput Out;
	Out.Position = float4(In.Position, 1.0);
	Out.TexCoord = In.TexCoord;
	RETURN(Out);
}`,
		},
		{
			Label:         "fsl-compute-shader",
			Kind:          CIKSnippet,
			Detail:        "Complete compute shader template",
			InsertTextFmt: 2,
			InsertText: `NUM_THREADS(${1:64}, ${2:1}, ${3:1})
void CS_MAIN(SV_DispatchThreadID(uint3) dtid)
{
	INIT_MAIN;
	$0
	RETURN();
}`,
		},
	}
}
