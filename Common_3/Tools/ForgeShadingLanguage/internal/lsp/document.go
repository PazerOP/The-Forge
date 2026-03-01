// Copyright (c) 2017-2025 The Forge Interactive Inc.
// Licensed under the Apache License, Version 2.0.

package lsp

import (
	"net/url"
	"strings"
	"sync"
)

// Document represents an open FSL file.
type Document struct {
	URI     string
	Path    string
	Content string
	Version int
	Parsed  *ParseResult
}

// DocumentStore manages open documents.
type DocumentStore struct {
	mu   sync.RWMutex
	docs map[string]*Document
}

// NewDocumentStore creates an empty document store.
func NewDocumentStore() *DocumentStore {
	return &DocumentStore{
		docs: make(map[string]*Document),
	}
}

// Open adds or updates a document.
func (ds *DocumentStore) Open(uri, content string, version int) *Document {
	ds.mu.Lock()
	defer ds.mu.Unlock()

	path := uriToPath(uri)
	doc := &Document{
		URI:     uri,
		Path:    path,
		Content: content,
		Version: version,
	}
	doc.Parsed = Parse(content, path)
	ds.docs[uri] = doc
	return doc
}

// Update applies changes to a document (full sync).
func (ds *DocumentStore) Update(uri, content string, version int) *Document {
	return ds.Open(uri, content, version)
}

// Close removes a document.
func (ds *DocumentStore) Close(uri string) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	delete(ds.docs, uri)
}

// Get retrieves a document by URI.
func (ds *DocumentStore) Get(uri string) *Document {
	ds.mu.RLock()
	defer ds.mu.RUnlock()
	return ds.docs[uri]
}

// All returns all open documents.
func (ds *DocumentStore) All() []*Document {
	ds.mu.RLock()
	defer ds.mu.RUnlock()
	docs := make([]*Document, 0, len(ds.docs))
	for _, d := range ds.docs {
		docs = append(docs, d)
	}
	return docs
}

func uriToPath(uri string) string {
	if strings.HasPrefix(uri, "file://") {
		u, err := url.Parse(uri)
		if err == nil {
			return u.Path
		}
	}
	return uri
}

func pathToURI(path string) string {
	return "file://" + path
}
