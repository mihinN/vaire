# vaire

vaire lets you follow one C file from macro expansion to a linked ELF executable. Step through Clang’s output in a terminal UI, or print a single stage for scripts and comparisons.

## Quick start

On Linux, install Go 1.22 or later to build vaire. Put Clang and GNU binutils’ `readelf` on your `PATH`. The example also needs C standard library headers and a working linker.

```sh
go build -o vaire ./cmd/vaire
./vaire examples/test.c
```

In the bundled example, press `3` to see how the `SQ(n)` macro expands into tokens, then `4` to find the multiplication in the syntax tree for `square`. To inspect the optimized assembly directly from the command line, run:

```sh
./vaire -stage asm -cflag=-O2 examples/test.c
```

## Pipeline

| # | Stage | Command | What you see |
|---|-------|---------|--------------|
| 1 | Preprocess | `clang -E -dD` | expanded source + every `#define` |
| 2 | Raw tokens | `clang -Xclang -dump-raw-tokens` | lexer output before the preprocessor |
| 3 | Tokens | `clang -Xclang -dump-tokens` | parser's token stream, as an aligned table |
| 4 | AST | `clang -Xclang -ast-dump` | the syntax tree |
| 5 | Front-end symbols | AST decls + LLVM IR globals | names declared by the parser and emitted by CodeGen, **before** any symbol table exists |
| 6 | LLVM IR | `clang -S -emit-llvm` | module-level `@symbols` with linkage |
| 7 | Assembly | `clang -S` | `.globl` / `.type` directives, no relocations yet |
| 8 | Object | `clang -c` + readelf | `.symtab` and **relocation entries** (`.rela.*`) are created here |
| 9 | Executable | link + readelf | symbols, dynamic relocations, **segment <-> section map** |

Only stage 1 runs automatically. Press `n` to step, `a` to run the rest, or `x` to skip straight to the executable (stages 2-7 stay un-run).

## Controls

| Input | Action |
|-------|--------|
| click a stage / `1`-`9` | show it (runs it if needed) |
| `n` / Enter | run the next stage |
| `a` | run all remaining stages (`s` / Esc stops after the current one) |
| `x` | jump to the final executable |
| click a tab / `Tab` | ELF views: Segment map, Symbols, Relocations, ELF header |
| click a segment or section / arrows | select it; the connector tree shows every linked item |
| mouse wheel, PgUp/PgDn | scroll |
| `q` | quit |

### Segment map

Click a **segment** (program header): its sections light up and a connector tree links them. Click a **section**: the segment(s) that load it light up. The panel below shows offsets, sizes, flags, and e.g. that `memsz > filesz` means `.bss`. Sections that are in no segment (`.symtab`, `.strtab`, ...) are marked `file only`: they exist in the file but are never loaded.

## Flags

```
vaire [flags] file.c
  -cflag=-O2        extra compile flag (repeatable)
  -ldflag=-lm       extra link flag (repeatable)
  -cc clang-18      compiler to use
  -plain            no TUI: run all stages, print results (good for scripts/pipes)
  -stage ast        print one stage in plain mode (preprocess raw-tokens tokens ast symbols llvm-ir asm object exe)
  -keep             retain the temporary build directory and print its path on exit
  -workdir DIR      write artifacts to DIR and leave them there on exit
  -version          print the vaire version
  -h                show usage and available flags
```

## Layout

```
cmd/vaire/main.go        wiring only
internal/cli/             flag parsing + --plain mode
internal/clang/           runs clang stages, parses tokens / AST decls / IR symbols   (knows nothing of readelf)
internal/readelf/         runs readelf, parses sections / segments / symbols / relocs (knows nothing of clang)
internal/proc/            safe process runner: no shell, timeout, bounded output
internal/ui/              Bubble Tea UI: the only package that uses both clang and readelf
```

## Tests

```
go test ./...
```
Parser tests use real clang/readelf output samples. The UI tests drive the model headlessly (including mouse clicks) and skip themselves if clang/readelf are missing.

## Notes

- Bubble Tea v1 asks the terminal for its background colour at start-up. Terminals answer instantly; one that never answers delays start-up by ~5 s.
- AST/token dumps include system headers (`<stdio.h>`), so they're long: scroll to the end for your own code. Front-end symbols are filtered to your file only.
- Relocations in an *executable* are dynamic ones (`.rela.dyn`/`.rela.plt`); the rich per-instruction ones (`R_X86_64_PC32`, `PLT32`...) are in the **Object** stage, before the linker resolves them.

## Code of Conduct

Treat contributors with respect and keep technical criticism focused on the work. The [Code of Conduct](CODE_OF_CONDUCT.md) explains how to report a concern and how maintainers may respond.

## Security Policy

Please report suspected vulnerabilities privately. The [Security Policy](SECURITY.md) describes how to reach a maintainer, what to include in a report, and what access the build tools have when inspecting a file.
