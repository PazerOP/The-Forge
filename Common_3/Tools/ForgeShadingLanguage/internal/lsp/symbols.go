// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package lsp

import (
	"encoding/json"
)

// LSP SymbolKind constants
const (
	SKFile      = 1
	SKModule    = 2
	SKNamespace = 3
	SKClass     = 5
	SKMethod    = 6
	SKProperty  = 7
	SKField     = 8
	SKFunction  = 12
	SKVariable  = 13
	SKConstant  = 14
	SKString    = 15
	SKStruct    = 23
	SKEvent     = 24
)

func (s *Server) handleDocumentSymbol(msg *jsonrpcMessage) {
	var params DocumentSymbolParams
	json.Unmarshal(msg.Params, &params)

	doc := s.docs.Get(params.TextDocument.URI)
	if doc == nil || doc.Parsed == nil {
		s.sendResponse(msg.ID, []DocumentSymbol{})
		return
	}

	var symbols []DocumentSymbol

	for _, sym := range doc.Parsed.Symbols {
		ds := symbolToDocSymbol(sym)
		symbols = append(symbols, ds)
	}

	s.sendResponse(msg.ID, symbols)
}

func symbolToDocSymbol(sym *Symbol) DocumentSymbol {
	kind := SKVariable
	switch sym.Kind {
	case SymbolStruct:
		kind = SKStruct
	case SymbolStructField:
		kind = SKField
	case SymbolEntryPoint:
		kind = SKFunction
	case SymbolStageBlock:
		kind = SKModule
	case SymbolPushConstant:
		kind = SKConstant
	case SymbolResource:
		kind = SKProperty
	case SymbolFunction:
		kind = SKFunction
	case SymbolInclude:
		kind = SKFile
	}

	endLine := sym.Line
	if sym.EndLine > 0 {
		endLine = sym.EndLine
	}

	ds := DocumentSymbol{
		Name:   sym.Name,
		Detail: sym.Detail,
		Kind:   kind,
		Range: Range{
			Start: Position{Line: sym.Line, Character: 0},
			End:   Position{Line: endLine, Character: 100},
		},
		SelectionRange: Range{
			Start: Position{Line: sym.Line, Character: sym.Col},
			End:   Position{Line: sym.Line, Character: sym.Col + len(sym.Name)},
		},
	}

	for _, child := range sym.Children {
		ds.Children = append(ds.Children, symbolToDocSymbol(child))
	}

	return ds
}
