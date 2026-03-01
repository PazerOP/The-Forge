# The Forge Shading Language (FSL) - Comprehensive Documentation

## Table of Contents

1. [Overview](#1-overview)
2. [Architecture](#2-architecture)
3. [Getting Started](#3-getting-started)
4. [Language Reference](#4-language-reference)
   - [Shader Stages and Entry Points](#41-shader-stages-and-entry-points)
   - [Scalar and Vector Types](#42-scalar-and-vector-types)
   - [Matrix Types](#43-matrix-types)
   - [Structures and Semantics](#44-structures-and-semantics)
   - [Resource Declarations (SRT)](#45-resource-declarations-srt)
   - [Texture Types and Sampling](#46-texture-types-and-sampling)
   - [Buffer Types](#47-buffer-types)
   - [Samplers](#48-samplers)
   - [Constant Buffers and Push Constants](#49-constant-buffers-and-push-constants)
   - [Root Signatures](#410-root-signatures)
   - [Built-in Functions](#411-built-in-functions)
   - [Atomic Operations](#412-atomic-operations)
   - [Memory Barriers](#413-memory-barriers)
   - [Wave Intrinsics](#414-wave-intrinsics)
   - [Raytracing](#415-raytracing)
   - [Parameter Qualifiers](#416-parameter-qualifiers)
   - [Control Flow and Attributes](#417-control-flow-and-attributes)
   - [Preprocessor Directives](#418-preprocessor-directives)
5. [Cross-Platform Compilation](#5-cross-platform-compilation)
6. [Command-Line Interface](#6-command-line-interface)
7. [Build Integration](#7-build-integration)
8. [Binary Output Format](#8-binary-output-format)
9. [Feature Pragmas](#9-feature-pragmas)
10. [Platform-Specific Notes](#10-platform-specific-notes)
11. [Known Bugs and Issues](#11-known-bugs-and-issues)
12. [Incomplete and Missing Features](#12-incomplete-and-missing-features)
13. [Common Patterns and Idioms](#13-common-patterns-and-idioms)

---

## 1. Overview

The Forge Shading Language (FSL) is a cross-platform shader language developed by The Forge Interactive Inc. It is a **superset of HLSL** designed to compile to the native shader language of every target platform supported by The-Forge rendering framework.

FSL is translated by a Python-based toolchain into:
- **HLSL** for Direct3D 11/12, Xbox One, Xbox Series X|S
- **GLSL 450** for Vulkan, Android Vulkan, Nintendo Switch, Meta Quest
- **Metal Shading Language (MSL)** for macOS and iOS
- **PSSL** for PlayStation 4 (Orbis) and PlayStation 5 (Prospero)

The philosophy of FSL is to mirror GPU memory access patterns rather than impose arbitrary abstractions, guiding users toward performant shader code while maintaining a single shader source across all platforms.

### Key Features

- Single shader source for all platforms (write once, compile everywhere)
- Unified Shader Resource Table (SRT) shared between FSL and C++
- Compile-time resource index resolution (no runtime string lookups)
- Frequency-based resource binding (Persistent, PerFrame, PerBatch, PerDraw)
- Hot-reload support via ReloadServer
- Incremental compilation
- Parallel multi-process compilation
- Support for advanced features: raytracing, wave intrinsics, VR multiview, variable rate shading

---

## 2. Architecture

### Toolchain Components

```
Common_3/Tools/ForgeShadingLanguage/
  fsl.py              - Main entry point and orchestrator
  utils.py            - Core preprocessing, parsing, and shader manipulation
  compilers.py        - Backend compiler invocation and binary packaging
  generators/
    __init__.py       - Generator module dispatcher
    d3d.py            - HLSL generation (D3D11, D3D12, Xbox, Orbis, Prospero)
    vulkan.py         - GLSL generation (Vulkan, Android, Switch, Quest)
    metal.py          - MSL generation (macOS, iOS)
  includes/
    d3d.h             - HLSL type definitions, macros, and built-in mappings
    d3d12_ext.h       - D3D12 extensions
    vulkan.h          - GLSL type definitions and built-in mappings
    vulkan_ext.h      - Vulkan GLSL extensions
    metal.h           - MSL type definitions and built-in mappings
    metal_ext.h       - Metal extensions
    fsl_ext.h         - Multiview/VR support
  VS/
    fsl_vs_call_helper.py  - Visual Studio build integration
    fsl.targets             - MSBuild targets
    fsl_rules.xml           - MSBuild rules
```

### Shader Header Files

```
Common_3/Graphics/FSL/
  fsl_srt.h           - Core SRT macro definitions (platform-independent)
  defaults.h          - Default descriptor and static sampler declarations
  d3d12_srt.h         - DirectX 12 SRT specifics
  vulkan_srt.h        - Vulkan SRT specifics
  metal_srt.h         - Metal SRT specifics (argument buffers)

Common_3/Graphics/
  ShaderUtilities.h.fsl  - Shared math and PBR utility functions
```

### Compilation Pipeline

```
 .fsl Source File
       |
       v
 C Preprocessor (mcpp on Windows / cc -E on Linux)
  - Resolves #include, #define, #ifdef
  - Injects platform defines and feature flags
       |
       v
 Shader Declaration Collector (utils.py)
  - Parses #vert, #frag, #comp, #geom, #graph, #rootsig blocks
  - Extracts resource declarations (STRUCT, CBUFFER, PUSH_CONSTANT, SRT)
  - Creates ShaderBinary objects per declared shader stage
  - Generates shader variants (derivatives) for permutations
       |
       v
 Platform-Specific Generator (d3d.py / vulkan.py / metal.py)
  - Translates FSL constructs to target language
  - Handles resource binding, entry points, I/O semantics
  - Outputs .hlsl / .glsl / .metal intermediate files
       |
       v
 Native Compiler (optional, with --compile flag)
  - dxc.exe (D3D12), glslangValidator (Vulkan), xcrun metal (Metal)
  - Produces compiled bytecode: .dxil, .spv, .air, .bsh
       |
       v
 FSL Binary Package
  - Multi-derivative packed format with @FSL header and metadata
```

---

## 3. Getting Started

### Minimal Vertex Shader

```c
#include "Resources.h.fsl"

STRUCT(VSInput)
{
    DATA(float3, Position, POSITION);
    DATA(float3, Normal,   NORMAL);
};

STRUCT(VSOutput)
{
    DATA(float4, Position, SV_Position);
    DATA(float4, Color,    COLOR);
};

ROOT_SIGNATURE(DefaultRootSignature)
VSOutput VS_MAIN(VSInput In, SV_InstanceID(uint) InstanceID)
{
    INIT_MAIN;
    VSOutput Out;
    Out.Position = mul(gUniformBlock.mvp, float4(In.Position, 1.0));
    Out.Color = float4(In.Normal * 0.5 + 0.5, 1.0);
    RETURN(Out);
}
```

### Minimal Fragment Shader

```c
STRUCT(VSOutput)
{
    DATA(float4, Position, SV_Position);
    DATA(float4, Color,    COLOR);
};

ROOT_SIGNATURE(DefaultRootSignature)
float4 PS_MAIN(VSOutput In)
{
    INIT_MAIN;
    RETURN(In.Color);
}
```

### Minimal Compute Shader

```c
#include "Resources.h.fsl"

ROOT_SIGNATURE(ComputeRootSignature)
NUM_THREADS(64, 1, 1)
void CS_MAIN(SV_DispatchThreadID(uint3) DTid)
{
    INIT_MAIN;
    // ... compute work ...
    RETURN();
}
```

### Key Rules

1. **Every shader entry point must use `INIT_MAIN;`** at the start of the function body.
2. **Every shader must use `RETURN(...);`** (not `return`) to exit.
3. **Entry points must use the `_MAIN` macros**: `VS_MAIN`, `PS_MAIN`, `CS_MAIN`, etc.
4. **Structures use `STRUCT()` / `DATA()`** macros, not raw struct syntax.
5. **A `ROOT_SIGNATURE()` declaration** must appear before the entry point.

---

## 4. Language Reference

### 4.1. Shader Stages and Entry Points

FSL declares shader stages within `.fsl` files using preprocessor-style directives:

| Directive | Description |
|-----------|-------------|
| `#vert <filename> [FT_FEATURE...]` | Vertex shader declaration |
| `#frag <filename> [FT_FEATURE...]` | Fragment/Pixel shader declaration |
| `#comp <filename> [FT_FEATURE...]` | Compute shader declaration |
| `#geom <filename> [FT_FEATURE...]` | Geometry shader declaration |
| `#graph <filename> [FT_FEATURE...]` | Graph/Raytracing shader declaration |
| `#rootsig <filename>` | Root signature declaration |
| `#end` | End of shader stage block |

Entry point macros:

| Macro | Description |
|-------|-------------|
| `VS_MAIN(...)` | Vertex shader entry point |
| `PS_MAIN(...)` | Pixel/Fragment shader entry point |
| `CS_MAIN(...)` | Compute shader entry point |
| `TC_MAIN(...)` | Tessellation control (Hull) shader entry point |
| `TE_MAIN(...)` | Tessellation evaluation (Domain) shader entry point |

**System-value input semantics** (used as flat arguments to entry points):

| Semantic | Description | Typical Type |
|----------|-------------|--------------|
| `SV_VERTEXID(type)` | Vertex index | `uint` |
| `SV_INSTANCEID(type)` | Instance index | `uint` |
| `SV_GROUPID(type)` | Compute thread group ID | `uint3` |
| `SV_DISPATCHTHREADID(type)` | Compute global thread ID | `uint3` |
| `SV_GROUPTHREADID(type)` | Compute local thread ID | `uint3` |
| `SV_GROUPINDEX(type)` | Compute local thread index | `uint` |
| `SV_SAMPLEINDEX(type)` | MSAA sample index | `uint` |
| `SV_PRIMITIVEID(type)` | Primitive ID | `uint` |
| `SV_ISFRONTFACE(type)` | Front face boolean | `bool` |
| `SV_COVERAGE(type)` | Coverage mask | `uint` |
| `SV_SHADINGRATE(type)` | Variable rate shading | `uint` |
| `SV_OUTPUTCONTROLPOINTID(type)` | Tessellation control point ID | `uint` |
| `SV_DOMAINLOCATION(type)` | Tessellation domain location | `float2/float3` |

### 4.2. Scalar and Vector Types

**Scalar types:**

| FSL Type | Description |
|----------|-------------|
| `float` | 32-bit floating point |
| `half` | 16-bit floating point |
| `min16float` | Minimum 16-bit float (alias for `half` on most platforms) |
| `int` | 32-bit signed integer |
| `uint` | 32-bit unsigned integer |
| `short` | Alias for `int` |
| `ushort` | Alias for `uint` |
| `bool` | Boolean |

**Vector types:**

| 2-component | 3-component | 4-component |
|-------------|-------------|-------------|
| `float2` | `float3` | `float4` |
| `half2` | `half3` | `half4` |
| `min16float2` | `min16float3` | `min16float4` |
| `int2` | `int3` | `int4` |
| `uint2` | `uint3` | `uint4` |
| `short2` | `short3` | `short4` |
| `ushort2` | `ushort3` | `ushort4` |
| `bool2` | `bool3` | `bool4` |

**Broadcast constructors** (create vectors with all components set to the same value):

| Macro | Expands To |
|-------|------------|
| `f2(x)` | `float2(x, x)` |
| `f3(x)` | `float3(x, x, x)` |
| `f4(x)` | `float4(x, x, x, x)` |
| `u2(x)` | `uint2(x, x)` |
| `u3(x)` | `uint3(x, x, x)` |
| `u4(x)` | `uint4(x, x, x, x)` |
| `i2(x)` | `int2(x, x)` |
| `i3(x)` | `int3(x, x, x)` |
| `i4(x)` | `int4(x, x, x, x)` |
| `h2(x)` | `half2(x, x)` |
| `h3(x)` | `half3(x, x, x)` |
| `h4(x)` | `half4(x, x, x, x)` |

**Special alias:**

| Type | Description |
|------|-------------|
| `packed_float3` | Platform-specific tightly packed float3 (12 bytes) |

### 4.3. Matrix Types

**Matrix types and aliases:**

| Alias | Full Type | Description |
|-------|-----------|-------------|
| `f2x2` | `float2x2` | 2x2 matrix |
| `f2x3` | varies by platform | 2 columns, 3 rows |
| `f2x4` | varies by platform | 2 columns, 4 rows |
| `f3x2` | varies by platform | 3 columns, 2 rows |
| `f3x3` | `float3x3` | 3x3 matrix |
| `f3x4` | varies by platform | 3 columns, 4 rows |
| `f4x2` | varies by platform | 4 columns, 2 rows |
| `f4x3` | varies by platform | 4 columns, 3 rows |
| `f4x4` | `float4x4` | 4x4 matrix |

> **Note:** FSL uses **row-major** convention by default. HLSL natively uses row-major,
> while GLSL and Metal use column-major. The FSL transpiler handles the necessary transpositions.

**Matrix construction helpers:**

```c
// From individual elements (row-major order)
make_f4x4_row_elems(E00, E01, ..., E33)

// From individual elements (column-major order)
make_f4x4_col_elems(E00, E01, ..., E33)

// From column vectors
make_f4x4_cols(C0, C1, C2, C3)

// From row vectors
make_f4x4_rows(R0, R1, R2, R3)
```

Equivalent helpers exist for `f2x2`, `f2x3`, `f3x2`, `f3x3` (partial - see [Known Issues](#11-known-bugs-and-issues)).

**Matrix access:**

```c
getCol(M, i)       // Get column i as a vector
getRow(M, i)       // Get row i as a vector
setCol(M, col, i)  // Set column i
setRow(M, row, i)  // Set row i
getElem(M, i, j)   // Get element at row i, column j
setElem(M, i, j, val)  // Set element
to_f3x3(M)         // Extract upper 3x3 from a 4x4 matrix
Identity()          // Returns 4x4 identity matrix
```

### 4.4. Structures and Semantics

Structures are declared using the `STRUCT()` and `DATA()` macros:

```c
STRUCT(MyStruct)
{
    DATA(float4, Position,  SV_Position);
    DATA(float2, TexCoord,  TEXCOORD0);
    DATA(float3, Normal,    NORMAL);
    DATA(float4, Color,     COLOR);
};
```

**`DATA(type, name, semantic)`** declares a struct member with a binding semantic.

**Common semantics:**

| Semantic | Description |
|----------|-------------|
| `POSITION` | Vertex position input |
| `NORMAL` | Vertex normal input |
| `TANGENT` | Vertex tangent input |
| `TEXCOORD0` - `TEXCOORD15` | Texture coordinates |
| `COLOR` / `COLOR0` - `COLOR7` | Color attributes |
| `SV_Position` | Clip-space position (output from VS, input to PS) |
| `SV_Target0` - `SV_Target7` | Render target outputs |
| `SV_Depth` | Depth output |
| `SV_RenderTargetArrayIndex` | Render target array index |

**Interpolation modifiers** (wrap around the type in `DATA()`):

```c
DATA(FLAT(float4),     FlatColor,     COLOR0);    // No interpolation
DATA(CENTROID(float2), CentroidUV,    TEXCOORD0); // Centroid interpolation
```

### 4.5. Resource Declarations (SRT)

FSL 2 introduces the **Shader Resource Table (SRT)** system for unified resource management. Resources are organized by update frequency and shared between shader (FSL) and application (C++) code.

**SRT structure declaration:**

```c
BEGIN_SRT(SrtData)
    BEGIN_SRT_SET(Persistent)
        DECL_TEXTURE(Persistent, Tex2D(float4), gDiffuseMap)
        DECL_TEXTURE(Persistent, Tex2D(float4), gNormalMap)
        DECL_SAMPLER(Persistent, SamplerState, gSampler)
    END_SRT_SET(Persistent)

    BEGIN_SRT_SET(PerFrame)
        DECL_CBUFFER(PerFrame, CBUFFER(FrameData), gFrameConstants)
    END_SRT_SET(PerFrame)

    BEGIN_SRT_SET(PerBatch)
        DECL_CBUFFER(PerBatch, CBUFFER(BatchData), gBatchConstants)
    END_SRT_SET(PerBatch)

    BEGIN_SRT_SET(PerDraw)
        DECL_CBUFFER(PerDraw, CBUFFER(DrawData), gDrawConstants)
        DECL_TEXTURE(PerDraw, Tex2D(float4), gObjectTexture)
    END_SRT_SET(PerDraw)
END_SRT(SrtData)
```

**SRT macros:**

| Macro | Description |
|-------|-------------|
| `BEGIN_SRT(name)` | Begin SRT structure definition |
| `END_SRT(name)` | End SRT structure definition |
| `BEGIN_SRT_NO_AB(name)` | Begin SRT without argument buffers (Metal) |
| `BEGIN_SRT_SET(freq)` | Begin a frequency-based resource set |
| `END_SRT_SET(freq)` | End a frequency-based resource set |
| `DECL_TEXTURE(freq, type, name)` | Declare a read-only texture |
| `DECL_RWTEXTURE(freq, type, name)` | Declare a read-write texture |
| `DECL_WTEXTURE(freq, type, name)` | Declare a write-only texture |
| `DECL_BUFFER(freq, type, name)` | Declare a read-only buffer |
| `DECL_RWBUFFER(freq, type, name)` | Declare a read-write buffer |
| `DECL_SAMPLER(freq, type, name)` | Declare a sampler |
| `DECL_CBUFFER(freq, type, name)` | Declare a constant buffer |
| `DECL_RAYTRACING(freq, type, name)` | Declare a raytracing acceleration structure |
| `DECL_ARRAY_TEXTURES(freq, type, name, count)` | Declare an array of textures |
| `DECL_ARRAY_RWTEXTURES(freq, type, name, count)` | Declare an array of RW textures |
| `DECL_ARRAY_RWBUFFERS(freq, type, name, count)` | Declare an array of RW buffers |

**Update frequency tiers:**

| Frequency | Set Index | Description |
|-----------|-----------|-------------|
| `Persistent` / `SET_Persistent` | 0 | Resources updated rarely (e.g., global textures) |
| `PerFrame` / `SET_PerFrame` | 1 | Resources updated once per frame |
| `PerBatch` / `SET_PerBatch` | 2 | Resources updated per material/batch |
| `PerDraw` / `SET_PerDraw` | 3 | Resources updated per draw call |

**C++ integration:**

```c
// Get compile-time resource index (no runtime string lookups)
SRT_RES_IDX(srt, freq, name)

// Descriptor set configuration
SRT_SET_DESC(srt, freq, maxSets, nodeIndex)
SRT_SET_DESC_LARGE_RW(srt, freq, maxSets, nodeIndex)
```

### 4.6. Texture Types and Sampling

**Read-only texture types:**

| FSL Type | Description |
|----------|-------------|
| `Tex1D(elementType)` | 1D texture |
| `Tex2D(elementType)` | 2D texture |
| `Tex3D(elementType)` | 3D texture |
| `TexCube(elementType)` | Cubemap texture |
| `Tex2DArray(elementType)` | 2D texture array |
| `TexCubeArray(elementType)` | Cubemap texture array |
| `Tex2DMS(elementType, sampleCount)` | 2D multisample texture |
| `Tex2DArrayMS(elementType, sampleCount)` | 2D multisample texture array |
| `Depth2D(elementType)` | 2D depth texture |

**Read-write texture types:**

| FSL Type | Description |
|----------|-------------|
| `RWTex1D(elementType)` | Read-write 1D texture |
| `RWTex2D(elementType)` | Read-write 2D texture |
| `RWTex3D(elementType)` | Read-write 3D texture |
| `RWTex1DArray(elementType)` | Read-write 1D texture array |
| `RWTex2DArray(elementType)` | Read-write 2D texture array |
| `WTex2D(elementType)` | Write-only 2D texture |
| `WTex3D(elementType)` | Write-only 3D texture |
| `RasterizerOrderedTex2D(elementType)` | Rasterizer-ordered 2D texture (Metal ROG) |

**Sampling functions:**

```c
// Standard sampling
SampleTex1D(tex, sampler, u)
SampleTex2D(tex, sampler, uv)
SampleTex3D(tex, sampler, uvw)
SampleTexCube(tex, sampler, direction)
SampleTex2DArray(tex, sampler, uvLayer)
SampleTexCubeArray(tex, sampler, dirLayer)

// Explicit LOD sampling
SampleLvlTex2D(tex, sampler, uv, lod)
SampleLvlTex3D(tex, sampler, uvw, lod)
SampleLvlTexCube(tex, sampler, direction, lod)
SampleLvlTex2DArray(tex, sampler, uvLayer, lod)
SampleLvlTexCubeArray(tex, sampler, dirLayer, lod)

// Sampling with offset
SampleLvlOffsetTex2D(tex, sampler, uv, lod, offset)
SampleLvlOffsetTex3D(tex, sampler, uvw, lod, offset)

// Gradient sampling
SampleGradTex2D(tex, sampler, uv, ddx, ddy)

// Projective sampling
SampleTex2DProj(tex, sampler, uvzw)

// Shadow / comparison sampling
CompareTex2D(tex, compSampler, uvCompare)
CompareTex2DProj(tex, compSampler, uvzCompare)

// Gather operations
GatherRedTex2D(tex, sampler, uv)
GatherRedOffsetTex2D(tex, sampler, uv, offset)
```

**Load functions (direct texel fetch, no filtering):**

```c
LoadTex1D(tex, sampler, coord, lod)
LoadTex2D(tex, sampler, coord, lod)
LoadTex3D(tex, sampler, coord, lod)
LoadTex2DArray(tex, sampler, coord, lod)
LoadTex2DMS(tex, sampler, coord, sampleIndex)
LoadLvlOffsetTex2D(tex, sampler, coord, lod, offset)

// RW texture loads
LoadRWTex1D(tex, coord)
LoadRWTex2D(tex, coord)
LoadRWTex3D(tex, coord)
```

**Write functions:**

```c
Write2D(rwTex, coord, value)   // Write to RW 2D texture
Write3D(rwTex, coord, value)   // Write to RW 3D texture
```

**Texture queries:**

```c
GetDimensions(tex, width, height)           // Get texture dimensions
GetDimensions(tex, width, height, depth)    // Get 3D texture dimensions
```

### 4.7. Buffer Types

| FSL Type | Description |
|----------|-------------|
| `Buffer(elementType)` | Read-only structured buffer |
| `RWBuffer(elementType)` | Read-write structured buffer |
| `RWCoherentBuffer(elementType)` | Coherent read-write buffer |
| `ByteBuffer` | Read-only byte-addressable buffer |
| `RWByteBuffer` | Read-write byte-addressable buffer |
| `WByteBuffer` | Write-only byte-addressable buffer |

**Byte buffer operations:**

```c
// Load from byte buffer
LoadByte(buffer, byteAddress)     // Returns uint
LoadByte2(buffer, byteAddress)    // Returns uint2
LoadByte3(buffer, byteAddress)    // Returns uint3
LoadByte4(buffer, byteAddress)    // Returns uint4

// Store to RW byte buffer
StoreByte(buffer, byteAddress, value)    // Store uint
StoreByte2(buffer, byteAddress, value)   // Store uint2
StoreByte3(buffer, byteAddress, value)   // Store uint3
StoreByte4(buffer, byteAddress, value)   // Store uint4
```

### 4.8. Samplers

| FSL Type | Description |
|----------|-------------|
| `SamplerState` | Standard texture sampler |
| `SamplerComparisonState` | Comparison (shadow) sampler |

**Built-in static samplers** (declared in `defaults.h`, always available):

| Name | Filter | Address Mode |
|------|--------|--------------|
| `gSamplerPointClamp` | Nearest | Clamp to edge |
| `gSamplerPointWrap` | Nearest | Repeat/Wrap |
| `gSamplerPointMirror` | Nearest | Mirror |
| `gSamplerPointBorder` | Nearest | Clamp to border |
| `gSamplerBilinearClamp` | Linear mag/min, point mip | Clamp to edge |
| `gSamplerBilinearWrap` | Linear mag/min, point mip | Repeat/Wrap |
| `gSamplerTrilinearClamp` | Linear mag/min/mip | Clamp to edge |
| `gSamplerTrilinearWrap` | Linear mag/min/mip | Repeat/Wrap |
| `gSamplerTrilinearMirror` | Linear mag/min/mip | Mirror |
| `gSamplerTrilinearBorder` | Linear mag/min/mip | Clamp to border |
| `gSamplerAnisotropic` | Anisotropic 8x | Repeat/Wrap |

**Custom static sampler declaration (in root signatures):**

```c
BEGIN_RS_STATIC_SAMPLERS()
    RS_STATIC_SAMPLER(
        type, name, register, space,
        filter, mipFilter, maxAnisotropy,
        addressU, addressV, addressW,
        comparisonFunc
    )
END_RS_STATIC_SAMPLERS()
```

**Filter modes:**

| Constant | Description |
|----------|-------------|
| `FILTER_NEAREST` / `FILTER_MIN_MAG_MIP_POINT` | Point filtering |
| `FILTER_LINEAR` / `FILTER_MIN_MAG_LINEAR_MIP_POINT` | Linear filtering |
| `MIPMAP_MODE_NEAREST` | Nearest mip selection |
| `MIPMAP_MODE_LINEAR` | Linear mip blending |

**Address modes:**

| Constant | Description |
|----------|-------------|
| `ADDRESS_MODE_REPEAT` | Tile/wrap |
| `ADDRESS_MODE_CLAMP_TO_EDGE` | Clamp |
| `ADDRESS_MODE_MIRROR` | Mirror |
| `ADDRESS_MODE_CLAMP_TO_BORDER` | Border color |

### 4.9. Constant Buffers and Push Constants

**Constant buffer:**

```c
CBUFFER(UniformData)
{
    DATA(float4x4, mvp,       None);
    DATA(float4,   color,     None);
    DATA(float,    roughness, None);
};
```

**Push constant:**

```c
PUSH_CONSTANT(RootConstant, b0)
{
    DATA(uint, drawID, None);
    DATA(uint, instanceOffset, None);
};
```

> **Limitation:** Arrays are not supported inside push constants. The transpiler will assert
> if an array field is encountered.

### 4.10. Root Signatures

Root signatures define the resource binding layout:

```c
ROOT_SIGNATURE(DefaultRootSignature)
```

Place `ROOT_SIGNATURE()` before the shader entry point to bind it to the pipeline.

**Root signature initialization (C++ side):**

```c
INIT_RS_DESC(desc, graphicsShaderFile, computeShaderFile)
```

### 4.11. Built-in Functions

FSL provides cross-platform abstractions for all standard shader math functions:

**Trigonometric:**
`sin`, `cos`, `tan`, `asin`, `acos`, `atan`, `atan2`, `sinh`, `cosh`, `tanh`, `sincos`

**Exponential:**
`pow`, `exp`, `exp2`, `log`, `log2`, `sqrt`, `rsqrt`, `rcp`

**Common math:**
`abs`, `sign`, `floor`, `ceil`, `round`, `frac` (fractional part), `mod`, `fmod`, `modf`
`min`, `max`, `clamp`, `saturate` (clamp to [0,1]), `lerp`/`mix`, `step`, `smoothstep`

**Vector operations:**
`dot`, `cross`, `length`, `distance`, `normalize`, `reflect`, `refract`, `faceforward`

**Derivative operations (fragment shader only):**
`ddx`, `ddy`, `ddx_coarse`, `ddy_coarse`, `ddx_fine`, `ddy_fine`

**Type casting:**
`asfloat`, `asuint`, `asint`, `f32tof16`, `f16tof32`

**Comparison helpers:**

```c
GreaterThan(A, B)         // Component-wise >
GreaterThanEqual(A, B)    // Component-wise >=
LessThan(A, B)            // Component-wise <
LessThanEqual(A, B)       // Component-wise <=
Equal(A, B)               // Component-wise ==

AllGreaterThan(X, Y)      // all(X > Y)
AnyGreaterThan(X, Y)      // any(X > Y)
// ... and so on for all combinations
```

**Bit operations:**

```c
extract_bits(src, offset, bits)    // Extract bit field
insert_bits(src, ins, offset, bits) // Insert bit field
NonUniformResourceIndex(X)          // Mark index as non-uniform for bindless
```

**Packing/Unpacking:**

```c
pack2Floats(low, high)         // Pack 2 floats into a uint
unpack2Floats(packed)          // Unpack uint into 2 floats
pack2Snorms(low, high)         // Pack signed normalized
unpack2Snorms(packed)
pack2Unorms(low, high)         // Pack unsigned normalized
unpack2Unorms(packed)
packUnorm4x8(value)            // Pack float4 to 4x8-bit unorm
unpackUnorm4x8(packed)
packSnorm2x16(value)           // Pack float2 to 2x16-bit snorm
unpackSnorm2x16(packed)
packUnorm2x16(value)
unpackUnorm2x16(packed)
packR11G11B10Float(rgb)        // Pack RGB to R11G11B10 format
unpackR11G11B10Float(packed)
```

**Special:**

```c
Pow5(x)         // Optimized x^5
discard          // Discard fragment (PS only)
clip(x)          // Discard if x < 0 (PS only)
```

### 4.12. Atomic Operations

```c
AtomicAdd(dest, value, original)
AtomicOr(dest, value, original)
AtomicAnd(dest, value, original)
AtomicXor(dest, value, original)
AtomicExchange(dest, value, original)
AtomicCompareExchange(dest, compare, value, original)
AtomicStore(dest, value)
AtomicLoad(src)

// Texture atomics
AtomicMin2D(tex, coord, value, original)
AtomicMax2D(tex, coord, value, original)
AtomicMin3D(tex, coord, value, original)
AtomicMax3D(tex, coord, value, original)
```

### 4.13. Memory Barriers

```c
GroupMemoryBarrier()    // Synchronize threadgroup shared memory
AllMemoryBarrier()      // Full device + group memory barrier
MemoryBarrier()         // Device memory barrier
DeviceMemoryBarrier()   // Explicit device memory barrier
```

### 4.14. Wave Intrinsics

Enable with: `#pragma FT_WAVE_OPS`

Wave operation capability flags:

| Flag | Value | Description |
|------|-------|-------------|
| `WAVE_OPS_BASIC_BIT` | 0x01 | Basic wave operations |
| `WAVE_OPS_VOTE_BIT` | 0x02 | Wave vote (any/all) |
| `WAVE_OPS_ARITHMETIC_BIT` | 0x04 | Wave reductions |
| `WAVE_OPS_BALLOT_BIT` | 0x08 | Wave ballot |
| `WAVE_OPS_SHUFFLE_BIT` | 0x10 | Wave shuffle |
| `WAVE_OPS_SHUFFLE_RELATIVE_BIT` | 0x20 | Relative shuffle |
| `WAVE_OPS_CLUSTERED_BIT` | 0x40 | Clustered operations |
| `WAVE_OPS_QUAD_BIT` | 0x80 | Quad operations |
| `WAVE_OPS_PARTITIONED_BIT_NV` | 0x100 | NVIDIA partitioned ops |

Wave operations are enabled per-shader via `ENABLE_WAVEOPS(flags)` in the entry point declaration.

### 4.15. Raytracing

Enable with: `#pragma FT_RAYTRACING`

**Acceleration structure type:**

```c
TopLevelBvhDescriptor   // Top-level acceleration structure (TLAS)
```

**Ray query operations:**

```c
RayQueryClosestHit(tlas, traversalFlags, rayFlags, ray, mask, hit)
RayQueryAnyHit(tlas, traversalFlags, rayFlags, ray, mask, hit)
RayQueryBeginForEachCandidate(hit)
RayQueryEndForEachCandidate(hit)
RayQueryIsHit(hit)
RayQueryIsHitTriangle(hit)
RayQueryIsHitNonOpaqueTriangle(hit)
RayQueryCommitCandidate(hit)
RayQueryProceed(hit)

// Hit information queries
RayQueryBarycentrics(hit)
RayQueryPrimitiveIndex(hit)
RayQueryInstanceID(hit)
RayQueryGeometryIndex(hit)
RayQueryInstanceIndex(hit)
RayQueryRayT(hit)
RayQueryCandidateBarycentrics(hit)
RayQueryCandidatePrimitiveIndex(hit)
RayQueryCandidateInstanceID(hit)
RayQueryCandidateGeometryIndex(hit)
```

**Ray traversal flags:**

| Flag | Description |
|------|-------------|
| `RAY_TRAVERSAL_FLAG_NONE` | No special traversal |
| `RAY_TRAVERSAL_FLAG_NO_AABB_GEOMETRY` | Skip AABB geometry |
| `RAY_TRAVERSAL_FLAG_NO_AABB_INSTANCE` | Skip AABB instances |
| `RAY_TRAVERSAL_FLAG_USE_SHARED_STACK` | Use shared traversal stack |
| `RAY_TRAVERSAL_FLAG_DEFAULT` | Platform default |

**Ray flags:**

| Flag | Description |
|------|-------------|
| `RAY_FLAG_NONE` | No flags |
| `RAY_FLAG_FORCE_OPAQUE` | Force all geometry opaque |
| `RAY_FLAG_FORCE_NON_OPAQUE` | Force all geometry non-opaque |
| `RAY_FLAG_ACCEPT_FIRST_HIT_AND_END_SEARCH` | Accept first hit |
| `RAY_FLAG_SKIP_CLOSEST_HIT_SHADER` | Skip closest hit shader |
| `RAY_FLAG_CULL_BACK_FACING_TRIANGLES` | Cull back faces |
| `RAY_FLAG_CULL_FRONT_FACING_TRIANGLES` | Cull front faces |
| `RAY_FLAG_CULL_OPAQUE` | Cull opaque geometry |
| `RAY_FLAG_CULL_NON_OPAQUE` | Cull non-opaque geometry |
| `RAY_FLAG_SKIP_TRIANGLES` | Skip triangle geometry |
| `RAY_FLAG_SKIP_AABB` | Skip procedural geometry |

### 4.16. Parameter Qualifiers

```c
inout(T)     // Pass by reference (read and write)
out(T)       // Output parameter
in(T)        // Input parameter (const reference on C++ side)

// Array variants
inout_array(T, N)  // Array with read/write semantics
out_array(T, N)    // Array with output semantics
in_array(T, N)     // Array with input semantics

groupshared(T)     // Thread group shared memory declaration
```

### 4.17. Control Flow and Attributes

**Loop attributes:**

```c
UNROLL           // Unroll loop completely
UNROLL_N(count)  // Unroll loop N times
FLATTEN          // Flatten branches (avoid divergence)
LOOP             // Prefer loop over unroll
```

**Compute shader attributes:**

```c
NUM_THREADS(x, y, z)   // Thread group dimensions
```

**Fragment shader attributes:**

```c
discard    // Discard the current fragment
```

### 4.18. Preprocessor Directives

FSL uses the C preprocessor (mcpp on Windows, cc -E on Linux) and supports:

```c
#include "filename.h.fsl"
#define MACRO value
#ifdef MACRO / #ifndef MACRO / #if defined(MACRO)
#else / #elif
#endif
#pragma FT_FEATURE_NAME    // Enable feature
#pragma ~FT_FEATURE_NAME   // Disable feature
```

**Automatically defined macros (injected by the transpiler):**

| Macro | When Defined |
|-------|-------------|
| `__fsl` | Always (identifies FSL compilation) |
| `DIRECT3D11` | D3D11 target |
| `DIRECT3D12` | D3D12/Xbox/Scarlett target |
| `VULKAN` | Vulkan/Android/Switch/Quest target |
| `METAL` | macOS/iOS target |
| `ORBIS` | PS4 target |
| `PROSPERO` | PS5 target |
| `TARGET_<PLATFORM>` | Exact platform (e.g., `TARGET_QUEST`) |
| `STAGE_VERT` / `STAGE_FRAG` / `STAGE_COMP` / etc. | Current shader stage |
| `_DEBUG` | Debug build |
| `NDEBUG` | Release build |
| `FT_<FEATURE>` | Enabled features (per shader) |

**Shader variants via USERMACRO comments:**

```c
// USERMACRO: QUALITY [0,1,2]
// USERMACRO: SHADOW_TYPE [PCF,VSM,ESM]
```

These generate compile-time shader permutations.

---

## 5. Cross-Platform Compilation

### Platform and Language Mapping

| Platform | Language | Compiler | Output |
|----------|----------|----------|--------|
| `DIRECT3D11` | HLSL | FXC (fxc.exe) | .fxo |
| `DIRECT3D12` | HLSL | DXC (dxc.exe) | .dxil |
| `VULKAN` | GLSL 450 | glslangValidator | .spv (SPIR-V) |
| `ANDROID_VULKAN` | GLSL 450 | glslangValidator | .spv |
| `SWITCH` | GLSL 450 | glslangValidator | .spv |
| `QUEST` | GLSL 450 | glslangValidator | .spv |
| `MACOS` | MSL 2.3+ | xcrun metal | .air |
| `IOS` | MSL 2.3+ | xcrun metal | .air |
| `ORBIS` | PSSL | orbis-wave-psslc | .bsh |
| `PROSPERO` | PSSL | prospero-wave-psslc | .bsh |
| `XBOX` | HLSL | Xbox GDK dxc | .dxil |
| `SCARLETT` | HLSL | Xbox GDK dxc | .dxil |

### Shader Model Requirements (D3D)

| Feature | Minimum Shader Model |
|---------|---------------------|
| Default (D3D11) | SM 5.0 |
| Default (D3D12/Xbox) | SM 5.1 |
| Variable Rate Shading | SM 6.4 |
| Raytracing | SM 6.5 |
| 64-bit Atomics | SM 6.6 |
| Dynamic Resources | SM 6.6 |
| Graph Shaders | SM 6.8 |

### SPIR-V Target Versions (Vulkan)

| Feature | SPIR-V Version |
|---------|----------------|
| Default | SPIR-V 1.0 |
| Wave Operations | SPIR-V 1.3 |
| Raytracing | SPIR-V 1.4 |

### Metal Standard Versions

| Feature | Metal Standard |
|---------|---------------|
| Default | MSL 2.3 |
| Raytracing | MSL 2.4 |
| 64-bit Atomics | MSL 2.4 |

---

## 6. Command-Line Interface

```bash
python fsl.py <fsl_input> [options]
```

| Argument | Description |
|----------|-------------|
| `fsl_input` | Input .fsl file path |
| `-d, --destination DIR` | Output directory for generated shader sources (required) |
| `-b, --binaryDestination DIR` | Output directory for compiled binaries (required) |
| `-i, --intermediateDestination DIR` | Cache directory for intermediate files |
| `-l, --language LANG [LANG2...]` | Target language(s) (default: all platforms) |
| `-I, --includes DIR [DIR2...]` | Additional include directories |
| `--verbose` | Verbose output |
| `--compile` | Compile generated shaders to binary format |
| `--debug` | Debug mode (include symbols, no optimization) |
| `--rootSignature SIG` | Root signature file |
| `--incremental` | Enable incremental builds (skip unchanged shaders) |
| `--mp N` | Number of processes for parallel compilation (-1 = all cores) |
| `--reloadServerPort PORT` | ReloadServer port (default: 6543) |
| `--cache-args` | Cache invocation arguments for ReloadServer hot-reload |

**Example:**

```bash
python fsl.py MyShader.fsl \
    -d ./generated \
    -b ./binaries \
    -l DIRECT3D12 VULKAN \
    --compile \
    --incremental \
    --mp 8
```

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `FSL_COMPILER_FXC` | Path to fxc.exe | Windows Kits 10.0.17763.0 |
| `FSL_COMPILER_DXC` | Path to dxc.exe | Common_3/.../DirectXShaderCompiler/bin/x64 |
| `FSL_COMPILER_VK` | Path to glslangValidator | Common_3/.../VulkanSDK/bin/Win32 |
| `FSL_COMPILER_LINUX_VK` | Linux Vulkan compiler | Common_3/.../VulkanSDK/bin/Linux |
| `FSL_COMPILER_MACOS` | Path to Metal tools | /usr/bin (xcrun) or Metal Developer Tools |
| `FSL_COMPILER_IOS` | Path to iOS Metal tools | Metal Developer Tools/ios/bin |
| `SCE_ORBIS_SDK_DIR` | PS4 SDK root | (required for PS4 builds) |
| `SCE_PROSPERO_SDK_DIR` | PS5 SDK root | (required for PS5 builds) |
| `GXDKLATEST` | Xbox GDK root | (required for Xbox builds) |

---

## 7. Build Integration

### Visual Studio

FSL integrates with Visual Studio via MSBuild:
- `VS/fsl.targets` - MSBuild target definitions
- `VS/fsl_rules.xml` - Custom build rules for .fsl files
- `VS/fsl_vs_call_helper.py` - Wrapper script that converts VS build parameters to fsl.py arguments

### Hot Reload

FSL supports hot shader reloading during development:

1. Run with `--cache-args` to generate `reload-server.txt`
2. A ReloadServer monitors shader files for changes
3. Modified shaders are automatically recompiled and hot-swapped at runtime
4. Configure the port with `--reloadServerPort`

---

## 8. Binary Output Format

Compiled FSL shaders are packaged in a custom binary format:

```c
struct FSLMetadata {
    uint32_t mUseMultiView;      // VR multiview enabled
    uint32_t mICB;               // Indirect command buffer
    uint32_t mNumThreads[4];     // Compute thread group size (x, y, z, 0)
    uint32_t mOutputTypeMask;    // Output type bitmask
};

struct FSLDerivative {
    uint64_t mHash;              // Derivative hash for lookup
    uint64_t mDataStart;         // Offset into binary data
    uint64_t mCodeSize;          // Size of compiled code
};

struct FSLHeader {
    char     mMagic[4];          // "@FSL" magic bytes
    uint32_t mDerivativeCount;   // Number of shader variants
    FSLMetadata mMetadata;       // Shader metadata
    FSLDerivative mDerivatives[]; // Variable-length derivative array
    // Followed by concatenated compiled shader bytecode
};
```

Each derivative represents a shader variant with different preprocessor defines (e.g., descriptor indexing on/off for Vulkan).

---

## 9. Feature Pragmas

Features are enabled per-shader using `#pragma FT_<NAME>`:

| Pragma | Description |
|--------|-------------|
| `#pragma FT_PRIM_ID` | Enable SV_PrimitiveID in fragment shaders |
| `#pragma FT_RAYTRACING` | Enable raytracing support |
| `#pragma FT_VRS` | Enable Variable Rate Shading |
| `#pragma FT_MULTIVIEW` | Enable VR multiview rendering |
| `#pragma FT_NO_AB` | Disable Metal argument buffers |
| `#pragma FT_ICB` | Enable Indirect Command Buffers |
| `#pragma FT_VDP` | Enable Vertex Draw Parameters |
| `#pragma FT_INVARIANT` | Enable invariant position output |
| `#pragma FT_ATOMICS_64` | Enable 64-bit atomic operations |
| `#pragma FT_DYNAMIC_RESOURCES` | Enable dynamic resource indexing |
| `#pragma FT_WAVE_OPS` | Enable wave/SIMD operations |

Features can also be specified per-shader declaration:

```
#frag MyPixelShader.frag.fsl FT_PRIM_ID FT_RAYTRACING
```

Disable a previously enabled feature:

```
#pragma ~FT_PRIM_ID
```

### VR / Multiview

```c
#pragma FT_MULTIVIEW

VR_VIEW_ID              // Current view index (0 = left eye, 1 = right eye)
VR_MULTIVIEW_COUNT      // Number of views (typically 2)
```

### Platform Feature Availability

| Feature | D3D12 | Vulkan | Metal | PSSL |
|---------|-------|--------|-------|------|
| `FT_RAYTRACING` | SM 6.5+ | SPIR-V 1.4 | MSL 2.4 | Yes |
| `FT_VRS` | SM 6.4+ | N/A | N/A | N/A |
| `FT_ATOMICS_64` | SM 6.6 | SPIR-V 1.3 | MSL 2.4 | Yes |
| `FT_DYNAMIC_RESOURCES` | SM 6.6 | SPIR-V 1.3 | Via AB | Yes |
| `FT_WAVE_OPS` | Yes | SPIR-V 1.3+ | SIMD group | Yes |
| `FT_MULTIVIEW` | N/A | Quest only | N/A | N/A |
| `FT_ICB` | Yes | N/A | Yes | Yes |
| `FT_PRIM_ID` | Via GS | Yes | Via GS | Yes |
| `FT_INVARIANT` | Yes | Yes | Yes | Yes |

---

## 10. Platform-Specific Notes

### Direct3D 12 / HLSL
- Resources use `register(t#, space#)` / `register(b#, space#)` / `register(u#, space#)` / `register(s#, space#)` binding
- SRT resources are expanded to flat register declarations
- Root signatures use `[RootSignature(sig)]` attribute

### Vulkan / GLSL
- Uses `layout(set=N, binding=M)` for resource binding
- Push constants use `layout(push_constant) uniform` blocks
- Generates descriptor indexing derivatives (with/without `nonuniformEXT()`)
- A passthrough geometry shader is auto-generated when `SV_PRIMITIVEID` is used in fragment shaders
- `half` / `min16float` are **downgraded to `float`** in GLSL (no native half support)
- Multiview uses `GL_OVR_multiview2` extension (Quest only)

### Metal / MSL
- Resources are grouped into **Argument Buffers** per update frequency
- Each SRT frequency set becomes a `SRTSet<freq>` struct passed via `[[buffer(N)]]`
- Functions that access global resources have those resources injected as parameters
- An optimization pass removes unused argument buffer parameters
- `threadgroup` shared memory is passed as function parameters
- Wave operations map to `simd_lane_id` / `simd_group` operations
- **Sampler-only argument buffers are not supported**

### PlayStation (PSSL)
- Uses PSSL-specific profiles: `sce_vs_vs_orbis`, `sce_ps_orbis`, etc.
- Prospero supports ray queries with `libScePsr.wal` linkage
- `GroupShared` maps to `thread_group_memory`

### Xbox
- Uses Xbox GDK's DXC compiler
- Platform-specific shader model requirements
- Custom include directories via `xbox_utils`

---

## 11. Known Bugs and Issues

### Critical Bugs in the FSL Transpiler

#### BUG-001: Python `is` vs `==` comparison for integers (d3d.py:118, d3d.py:124)

**File:** `generators/d3d.py`, lines 118 and 124

```python
# Line 118 - BUG
if ( open_parenthesis_index is not -1) and (comma_index is not -1) :

# Line 124 - BUG
if register_index is not -1:
```

**Problem:** Python's `is` operator checks **object identity**, not equality. While CPython caches small integers (typically -5 to 256), this is an implementation detail, not a language guarantee. The correct operator is `!=`.

**Impact:** On non-CPython implementations (PyPy, Jython) or with certain Python versions, `find()` returning `-1` could fail the identity check even when the value is `-1`, causing resource register replacement to silently fail and produce incorrect HLSL output.

**Fix:** Replace `is not -1` with `!= -1` and `is not` with `!=`.

---

#### BUG-002: Python `is` vs `==` comparison for strings (utils.py:681, utils.py:730)

**File:** `utils.py`, lines 681 and 730

```python
if platform_langs[platform] is 'DIRECT3D12':
```

**Problem:** Same issue as BUG-001 but with string comparison. Python's `is` checks identity, not equality. String interning is an implementation detail. Using `is` for string comparison is unreliable.

**Impact:** Could cause incorrect platform detection during preprocessing, leading to wrong preprocessor defines or missing derivative generation on some Python implementations.

**Fix:** Replace `is` with `==`.

---

#### BUG-003: Derivative hash not synchronized with C++ runtime (compilers.py:336)

**File:** `compilers.py`, line 336

```python
#TODO If we use a hash it needs to be the same as in C++
derivative_hash = derivative_index  # Using index, not actual hash
```

**Problem:** The FSL binary format uses a hash field in derivative descriptors for runtime lookup. Currently the Python toolchain writes the derivative *index* as the hash, but the C++ runtime may expect a proper hash value. If the C++ side is ever updated to use real hashing, this will break derivative lookup at runtime.

**Impact:** Potential runtime failure to load correct shader variants if C++ hash implementation changes.

---

#### BUG-004: Incomplete matrix construction helpers (d3d.h:100)

**File:** `includes/d3d.h`, line 100

```c
// TODO: add all the others
```

Only `make_f3x2_cols` is implemented. The following helpers are missing for non-square matrices:
- `make_f3x2_rows`, `make_f3x2_row_elems`, `make_f3x2_col_elems`
- `make_f2x4_*`, `make_f3x4_*`, `make_f4x2_*`, `make_f4x3_*` variants

**Impact:** Users attempting to construct non-square matrices (other than through `make_f3x3_*` and `make_f4x4_*`) will get compilation errors.

---

### Moderate Issues

#### ISSUE-005: SV_SHADINGRATE not implemented on Metal (metal.h:65)

```c
#define SV_SHADINGRATE      [[_ERROR_NOT_IMPLEMENTED]]
```

**Impact:** Any shader using `SV_SHADINGRATE` will fail to compile on Metal targets with a cryptic error referencing `_ERROR_NOT_IMPLEMENTED`.

---

#### ISSUE-006: WaveActiveBallot assumes max 64-bit SIMD groups (metal.h:566)

```c
// FIXME: This won't include higher bits if Apple ever supports 128 lanes in an SIMD-group.
```

**Impact:** Future Apple hardware with >64 lane SIMD groups would produce incorrect ballot results.

---

#### ISSUE-007: ByteBuffer/RWByteBuffer not fully handled in Metal (utils.py:790)

```python
# TODO: properly handle these in metal.py
```

**Impact:** ByteBuffer and RWByteBuffer resource types may produce incorrect or missing code on Metal targets.

---

#### ISSUE-008: Function overloading not supported (utils.py:897)

```python
raise Exception('error: function overloading is not supported.')
```

**Impact:** Any FSL shader that defines multiple functions with the same name but different parameters will fail during transpilation. This is a design limitation, not a bug, but it can be surprising for HLSL users who are accustomed to function overloading.

---

#### ISSUE-009: Metal sampler-only argument buffers not supported (metal.py:227)

```python
print('WARN: Sampler-only AB not supported!')
```

**Impact:** If a frequency set contains only samplers (no textures or buffers), Metal argument buffer generation will produce a warning and may produce incorrect code.

---

#### ISSUE-010: Metal array element assignment incomplete (metal.py:315)

```python
# TODO: handle this case
```

**Impact:** Certain array element assignment patterns within argument buffer structures may not be correctly translated to Metal.

---

#### ISSUE-011: VK_T_* type mapping macros are technical debt (vulkan.h:643)

```c
// TODO: get rid of these
```

**Impact:** Code maintainability issue; legacy type mapping macros should be replaced with cleaner alternatives.

---

#### ISSUE-012: Indirect Command Buffer definition incomplete for Metal (metal.h:661)

```c
// #TODO - Define this
```

**Impact:** ICB (Indirect Command Buffer) feature may not work correctly on Metal.

---

#### ISSUE-013: Graph shader exception handling needs review (utils.py:397)

```python
# Graph shaders exception. #TODO: Check again
```

**Impact:** Graph/raytracing shader parsing may have edge cases that aren't properly handled.

---

### Warnings and Code Quality Issues

#### WARN-001: Duplicate shader declarations silently handled (utils.py:635)

When a shader is declared twice, only the first declaration is compiled. A warning is printed but compilation continues. This could mask configuration errors.

---

#### WARN-002: NO_FSL_DEFINITIONS pragma handling (vulkan.py:324, metal.py:248)

Both the Vulkan and Metal generators have TODO comments about improving `#ifdef NO_FSL_DEFINITIONS` handling, suggesting the current implementation may not cover all cases.

---

#### WARN-003: D3D12 SRT header inclusion commented out (d3d.py:174)

```python
# TODO: do we need this? if not remove.
```

Suggests uncertainty about whether `d3d12_srt.h` should be included, indicating potential dead code or missing functionality.

---

## 12. Incomplete and Missing Features

### Not Implemented

| Feature | Status | Notes |
|---------|--------|-------|
| **Tessellation shaders** (Hull/Domain) | Partial | TC_MAIN/TE_MAIN declared but limited transpiler support |
| **Mesh shaders** | Not implemented | No support in any generator |
| **Task/Amplification shaders** | Not implemented | No support in any generator |
| **Callable shaders** (raytracing) | Limited | Partial support only |
| **Hit group shaders** (raytracing) | Limited | Partial support only |
| **Variable Rate Shading on Metal** | Not implemented | Defined as `_ERROR_NOT_IMPLEMENTED` |
| **Multiview on non-Quest platforms** | Not implemented | Only Quest/Vulkan is supported |

### Partially Implemented

| Feature | Status | Notes |
|---------|--------|-------|
| **Non-uniform resource indexing** | Partial | Works on Vulkan/D3D, incomplete on Metal |
| **ByteBuffer on Metal** | Partial | TODO in utils.py, may produce incorrect code |
| **ICB (Indirect Command Buffers) on Metal** | Partial | Feature definition commented out |
| **Prospero/Orbis ray query** | Partial | Not all intrinsics are covered |
| **Complex Metal argument buffer patterns** | Partial | May miss conditionally accessed resources |
| **Buffer array handling on Metal** | Partial | Unrolls to separate parameters; can exhaust binding slots |

### Platform-Specific Gaps

| Platform | Gap |
|----------|-----|
| **Direct3D 11** | Legacy platform; some newer features may not work |
| **Metal** | Complex argument buffer optimization may miss edge cases |
| **Orbis/Prospero** | Requires proprietary SDK; limited external testing |
| **Xbox** | Requires latest GDK; shader model compatibility edge cases |

---

## 13. Common Patterns and Idioms

### Resource File Organization

```
MyFeature/Shaders/FSL/
  Global.srt.h          - Shader Resource Table definition
  Resources.h.fsl       - Resource includes and struct definitions
  ShaderDefs.h.fsl      - Shared constants and defines
  MyFeature.vert.fsl    - Vertex shader
  MyFeature.frag.fsl    - Fragment shader
  MyFeature.comp.fsl    - Compute shader (if needed)
```

### VR/Multiview Conditional Pattern

```c
#if FT_MULTIVIEW
    float4x4 viewProj = gFrameData.viewProjMat[VR_VIEW_ID];
#else
    float4x4 viewProj = gFrameData.viewProjMat;
#endif
```

### Shader Variant Pattern

```c
// USERMACRO: QUALITY [0,1,2]
#ifndef QUALITY
    #define QUALITY 1
#endif

#if QUALITY == 0
    #define SAMPLE_COUNT 16
#elif QUALITY == 1
    #define SAMPLE_COUNT 64
#else
    #define SAMPLE_COUNT 256
#endif
```

### Platform-Specific Code Path

```c
#if defined(TARGET_QUEST)
    // Quest-specific optimization
#elif defined(VULKAN)
    // Vulkan desktop path
#elif defined(METAL)
    // Metal path
#else
    // D3D path
#endif
```

### Compute Shader with Shared Memory

```c
ROOT_SIGNATURE(ComputeRootSignature)
NUM_THREADS(GROUP_SIZE, 1, 1)
void CS_MAIN(SV_GroupThreadID(uint3) GTid, SV_GroupIndex(uint) GI)
{
    INIT_MAIN;

    // Declare shared memory
    GroupShared(float4) sharedData[GROUP_SIZE];

    // Load data into shared memory
    sharedData[GI] = LoadRWTex2D(gInputTex, int2(GTid.xy));

    // Synchronize
    GroupMemoryBarrier();

    // Use synchronized data
    float4 result = sharedData[GI] + sharedData[(GI + 1) % GROUP_SIZE];

    Write2D(gOutputTex, int2(GTid.xy), result);
    RETURN();
}
```

### SRT Definition with C++ Sharing

The SRT header (`.srt.h`) is designed to be included by both FSL shaders and C++ code:

```c
// Global.srt.h - shared between FSL and C++
BEGIN_SRT(GlobalSRT)
    BEGIN_SRT_SET(Persistent)
        DECL_TEXTURE(Persistent, Tex2D(float4), gAlbedoMap)
        DECL_TEXTURE(Persistent, Tex2D(float4), gNormalMap)
        DECL_SAMPLER(Persistent, SamplerState, gLinearSampler)
    END_SRT_SET(Persistent)

    BEGIN_SRT_SET(PerFrame)
        DECL_CBUFFER(PerFrame, CBUFFER(FrameUniforms), gFrameData)
    END_SRT_SET(PerFrame)
END_SRT(GlobalSRT)
```

In C++, use `SRT_RES_IDX(GlobalSRT, Persistent, gAlbedoMap)` to get the compile-time resource index.

---

## Appendix A: File Extension Conventions

| Extension | Description |
|-----------|-------------|
| `.fsl` | FSL shader source file |
| `.vert.fsl` | Vertex shader |
| `.frag.fsl` | Fragment/Pixel shader |
| `.comp.fsl` | Compute shader |
| `.geom.fsl` | Geometry shader |
| `.h.fsl` | FSL header file (included, not compiled directly) |
| `.srt.h` | Shader Resource Table definition (shared with C++) |

## Appendix B: Descriptor Type Mapping (C++ Side)

| C++ Enum | Description |
|----------|-------------|
| `DESCRIPTOR_TYPE_SAMPLER` | Sampler state |
| `DESCRIPTOR_TYPE_UNIFORM_BUFFER` | Constant/uniform buffer |
| `DESCRIPTOR_TYPE_RW_BUFFER` | Read-write structured buffer |
| `DESCRIPTOR_TYPE_RW_BUFFER_RAW` | Read-write byte address buffer |
| `DESCRIPTOR_TYPE_BUFFER` | Read-only structured buffer |
| `DESCRIPTOR_TYPE_BUFFER_RAW` | Read-only byte address buffer |
| `DESCRIPTOR_TYPE_TEXTURE` | Shader resource view (texture) |
| `DESCRIPTOR_TYPE_RW_TEXTURE` | Unordered access view (RW texture) |
| `DESCRIPTOR_TYPE_ACCELERATION_STRUCTURE` | Raytracing TLAS |

## Appendix C: Shader Statistics (Repository)

| Category | Count |
|----------|-------|
| Total .fsl files | ~319 |
| Vertex shaders | ~85 |
| Fragment shaders | ~101 |
| Compute shaders | ~67 |
| Header files (.h.fsl) | ~64 |
| Files using ROOT_SIGNATURE | ~240 |
| Files using NUM_THREADS | ~68 |
| Files using VR/Multiview | ~208 |
| Files using texture sampling | ~181 |
| Files using byte buffers | ~195 |
| Files using RW textures/buffers | ~98 |
| Files using synchronization | ~78 |
