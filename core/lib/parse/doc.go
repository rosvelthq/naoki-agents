// Package parse provides shared logic for parsing model responses into typed structs.
//
// Naming convention for "raw/encoded input → typed value":
//
//   - Parse{Type}: input is a raw string (e.g. model response) that may contain
//     markdown, extra text, or code blocks. The function extracts the payload
//     (e.g. JSON from a ```json ... ``` block) and unmarshals into Type.
//     Use this for all "model output → struct" parsing (e.g. ParseCall, ParseAction).
//
//   - Decode{Type}: input is already the encoded form (e.g. a bare JSON string).
//     No markdown or extraction; direct decode. Use when the caller has pure JSON.
//
//   - Deserialize{Type}: input is bytes (e.g. []byte). Use when the source is
//     binary or when the API is byte-oriented.
package parse
