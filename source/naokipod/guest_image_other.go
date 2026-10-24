//go:build !linux

package main

import "net/http"

func handleImageExport(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }
