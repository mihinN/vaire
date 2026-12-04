// Package clang drives the compiler front end one stage at a time and
// extracts what clang knows *while compiling*: preprocessor output, raw and
// parsed tokens, the AST, front-end symbols, LLVM IR, assembly and finally the
// object file / executable. It deliberately knows nothing about readelf.
package clang

import (
	"fmt"
	"strings"
	"time"
)

// StageID identifies one step of the compilation pipeline.
type StageID int

const (
	Preprocess StageID = iota
	RawTokens
	Tokens
	AST
	Symbols
	LLVMIR
	Assembly
	Object
	Executable
)

// Stage describes a pipeline step for display and for the CLI.
type Stage struct {
	ID    StageID
	Key   string // stable CLI name, e.g. "raw-tokens"
	Name  string // short UI name
	Flags string // the clang options that produce it
	About string // one-paragraph explanation shown in the UI
}

// Stages lists every stage in pipeline order.
var Stages = []Stage{
	{Preprocess, "preprocess", "Preprocess", "-E -dD",
		"Macro expansion, #include resolution and conditional compilation. -dD keeps every #define/#undef in the output; '# N \"file\"' lines are line markers showing which header a line came from."},
	{RawTokens, "raw-tokens", "Raw tokens", "-Xclang -dump-raw-tokens",
		"The lexer's view of the untouched source, before the preprocessor runs: directives (#, include), whitespace and punctuation are all separate tokens."},
	{Tokens, "tokens", "Tokens", "-Xclang -dump-tokens",
		"The token stream the parser consumes after preprocessing, with source locations and lexer flags (StartOfLine, LeadingSpace...)."},
	{AST, "ast", "AST", "-Xclang -ast-dump",
		"The abstract syntax tree produced by the parser and semantic analysis (Sema). Every declaration, statement and expression with its resolved type."},
	{Symbols, "symbols", "Front-end symbols", "AST decls + LLVM IR globals",
		"Names the front end has declared: functions, variables, typedefs and fields seen by the parser (this file only), plus the module-level symbols CodeGen emits to LLVM IR. This is symbol data that exists BEFORE any object file or .symtab does."},
	{LLVMIR, "llvm-ir", "LLVM IR", "-S -emit-llvm",
		"Front-end output: LLVM IR. Globals (@name) carry linkage and visibility; this is where a C identifier becomes a symbol."},
	{Assembly, "asm", "Assembly", "-S",
		"Back-end output. Instruction selection and register allocation are done; .globl/.type/.size directives declare the symbols the assembler will put in .symtab. Relocations do not exist yet."},
	{Object, "object", "Object (.o)", "-c",
		"Assembler output. The .symtab and the relocation sections (.rela.*) are created here: every reference the assembler could not resolve is recorded for the linker."},
	{Executable, "exe", "Executable", "link",
		"The linked program. Symbols are resolved, sections are packed into segments (program headers) and dynamic relocations (.rela.dyn / .rela.plt) are left for the loader."},
}

// Info returns the Stage record for an ID.
func (id StageID) Info() Stage { return Stages[id] }

// IsELF reports whether the stage produces an ELF file to inspect with readelf.
func (id StageID) IsELF() bool { return id == Object || id == Executable }

// ParseStage maps a CLI key (see Stage.Key) to a StageID.
func ParseStage(key string) (StageID, error) {
	key = strings.ToLower(strings.TrimSpace(key))
	keys := make([]string, 0, len(Stages))
	for _, s := range Stages {
		if s.Key == key {
			return s.ID, nil
		}
		keys = append(keys, s.Key)
	}
	return 0, fmt.Errorf("unknown stage %q (valid: %s)", key, strings.Join(keys, ", "))
}

// Result is what one stage produced.
type Result struct {
	Warnings []string
	Stage    StageID
	Command  string        // the clang command line(s) that ran
	Output   string        // formatted text for display
	Stderr   string        // raw compiler diagnostics
	Artifact string        // path of the .o / executable, for ELF stages
	Duration time.Duration // wall-clock time of the stage
}
