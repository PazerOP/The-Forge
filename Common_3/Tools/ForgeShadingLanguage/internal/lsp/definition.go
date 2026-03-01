// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package lsp

import (
	"encoding/json"
	"os"
	"strings"
)

func (s *Server) handleDefinition(msg *jsonrpcMessage) {
	var params TextDocumentPositionParams
	json.Unmarshal(msg.Params, &params)

	doc := s.docs.Get(params.TextDocument.URI)
	if doc == nil || doc.Parsed == nil {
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

	// Check #include directives - navigate to included file
	for _, inc := range doc.Parsed.Includes {
		if inc.Line == params.Position.Line {
			if _, err := os.Stat(inc.Path); err == nil {
				s.sendResponse(msg.ID, Location{
					URI:   pathToURI(inc.Path),
					Range: Range{Start: Position{0, 0}, End: Position{0, 0}},
				})
				return
			}
		}
	}

	// Check struct references -> go to STRUCT declaration
	if sym, ok := doc.Parsed.StructMap[word]; ok {
		s.sendResponse(msg.ID, Location{
			URI: params.TextDocument.URI,
			Range: Range{
				Start: Position{Line: sym.Line, Character: sym.Col},
				End:   Position{Line: sym.Line, Character: sym.Col + len(sym.Name)},
			},
		})
		return
	}

	// Check resource and push constant references
	for _, sym := range doc.Parsed.Symbols {
		if sym.Name == word {
			s.sendResponse(msg.ID, Location{
				URI: params.TextDocument.URI,
				Range: Range{
					Start: Position{Line: sym.Line, Character: sym.Col},
					End:   Position{Line: sym.Line, Character: sym.Col + len(sym.Name)},
				},
			})
			return
		}
	}

	// Check includes in other open documents
	for _, otherDoc := range s.docs.All() {
		if otherDoc.URI == params.TextDocument.URI {
			continue
		}
		if otherDoc.Parsed == nil {
			continue
		}
		if sym, ok := otherDoc.Parsed.StructMap[word]; ok {
			s.sendResponse(msg.ID, Location{
				URI: otherDoc.URI,
				Range: Range{
					Start: Position{Line: sym.Line, Character: sym.Col},
					End:   Position{Line: sym.Line, Character: sym.Col + len(sym.Name)},
				},
			})
			return
		}
	}

	s.sendResponse(msg.ID, nil)
}

func wordAtPosition(line string, col int) string {
	if col > len(line) {
		col = len(line)
	}

	// Find word boundaries
	start := col
	for start > 0 && isWordChar(line[start-1]) {
		start--
	}
	end := col
	for end < len(line) && isWordChar(line[end]) {
		end++
	}

	if start == end {
		return ""
	}
	return line[start:end]
}

func isWordChar(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_'
}
