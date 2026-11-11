// Package diagnostics exposes the read-only Support building blocks to the
// application. The operator protocol and repair engine remain private to Support.
package diagnostics

import "github.com/mumg/ai_secretary/windows/internal/support"

type Tool = support.Tool
type Result = support.Result
type LogEntry = support.LogEntry
type LocalHost = support.LocalHost
type Audit = support.Audit

var Catalog = support.Catalog
var NewLocalHost = support.NewLocalHost
var NewAudit = support.NewAudit
var Queries = support.DiagnosticQueries
var QueryMinRevision = support.DiagnosticQueryMinRevision
var SchemaRange = support.DiagnosticSchemaRange
var ValidateResult = support.ValidateDiagnosticResult
var ValidateLogPage = support.ValidateDiagnosticLogPage

var SafePath = support.DiagnosticSafePath
var SecureDirectory = support.DiagnosticSecureDirectory
