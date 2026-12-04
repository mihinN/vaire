# What LLVM IR actually is

LLVM IR is the **intermediate representation** at the center of the LLVM compiler. It's the contract between the front end (which understands C, C++, Rust, Swift, …) and the back end (which understands x86, ARM, RISC-V, …). Everything LLVM does passes through it.

## The three-line summary

- **Front end** (`clang`) turns source into LLVM IR.
- **Optimizer** (`opt`) rewrites LLVM IR into better LLVM IR.
- **Back end** (`llc`) turns LLVM IR into machine code.

`vaire`'s `llvm-ir` stage runs `clang -S -emit-llvm`, which stops after the front end and hands you the IR text.

## What it looks like

For your `test.c`:

```c
int g = 5;
int square(int n) { return n * n; }
```

`clang -S -emit-llvm` produces roughly:

```llvm
@g = dso_local global i32 5, align 4          ; a global variable

define dso_local i32 @square(i32 noundef %n)  ; a function definition
  %1 = alloca i32, align 4                    ; space on the stack for n
  store i32 %n, ptr %1, align 4               ; n = argument
  %2 = load i32, ptr %1, align 4              ; read n
  %3 = load i32, ptr %1, align 4              ; read n again
  %4 = mul nsw i32 %2, %3                     ; n * n
  ret i32 %4                                  ; return it
```

Every line is one of five things:

| construct | example | meaning |
|---|---|---|
| **global** | `@g = global i32 5` | a module-level symbol (variable, function, constant) |
| **function** | `define i32 @square(i32 %n) { … }` | a defined function with a body |
| **declare** | `declare i32 @printf(ptr, ...)` | a function used but defined elsewhere |
| **basic block** | `entry:` / `if.then:` | a straight-line sequence of instructions ending in a terminator |
| **instruction** | `%4 = mul nsw i32 %2, %3` | an operation producing an SSA value `%4` |

Every value has a **type** (`i32`, `ptr`, `[10 x i8]`, `{ i32, i32 }`, …). Every function has a **signature**. Every global has **linkage** (`external`, `internal`, `private`, `linkonce_odr`, `dso_local`) and optionally **visibility** (`default`, `hidden`). The `noundef`, `nsw`, `align 4` bits are *metadata-ish annotations* the optimizer uses.

## The two properties that make it "IR" and not "a language"

**1. SSA form.** Every value is assigned exactly once, and every use refers to a named `%value`, never to a mutable variable. `n * n` above isn't "read n twice and multiply" — it's "read n into `%2`, read n into `%3`, multiply them". The `alloca`/`load`/`store` dance is how clang models C's mutable locals; the optimizer (`mem2reg`) then rewrites it into proper SSA:

```llvm
define dso_local i32 @square(i32 noundef %n) {
  %1 = mul nsw i32 %n, %n
  ret i32 %1
}
```

**2. Target-independent.** There is no register, no calling convention, no instruction encoding. `i32` is "an integer at least 32 bits", not "`%eax`". The same IR is valid input for `llc -march=x86-64` and `llc -march=aarch64`; the back end picks registers and instructions.

## Why `vaire` shows it

IR is the exact point where a **C identifier becomes a symbol**. Look at the transition:

| stage | what `square` looks like |
|---|---|
| AST | `FunctionDecl … square 'int (int)' extern` |
| **LLVM IR** | `define dso_local i32 @square(i32 noundef %n)` — name `square`, linkage `dso_local`, type `i32(i32)` |
| Assembly | `.globl square` `.type square,@function` `square:` |
| Object | symbol `square`, type `FUNC`, bind `GLOBAL`, section `.text` |

So the IR stage is where `vaire` can show:
- which names become **definitions** (`define`) vs **references** (`declare`)
- what **linkage** each gets (`static` → `internal`, `extern` → `external`, default → `dso_local` on Linux)
- that `printf` appears as `declare … @printf(ptr, ...)` — an *undefined* symbol the linker will resolve

`ParseIRGlobals` in `symbols.go` is deliberately shallow: it just pattern-matches `define`/`declare`/`@name =` lines and clips the rest. That's enough for the symbol-diff view. A real IR parser (or `llvm-dis` on bitcode) would give you far more — types, attributes, basic blocks, per-instruction metadata — but for vaire's purpose (tracking names into the ELF symbol table) the three constructs `define` / `declare` / global-variable are the whole story.

## What IR is *not*

- **Not portable machine code.** It's portable *to LLVM's back ends only*. GCC has its own IR (GIMPLE/RTL); Go has its own SSA IR; Rust used to, and now goes through LLVM.
- **Not stable across versions.** LLVM IR's textual format changes between major LLVM releases; the bitcode format has a version number. Clang and `llc` must match.
- **Not human source.** It's readable, but it's a compiler data structure printed as text. You'd never write it by hand except for tests.
- **Not the same "type" as C.** `i32` is not `int`; `ptr` is not `char *`; LLVM has no notion of `struct point` (it becomes `{ i32, i32 }`), no notion of `const`, no notion of `enum`. Those are front-end concepts. By the time you're in IR, only the layout survives.

## The `.ll` vs `.bc` distinction

`clang -S -emit-llvm` produces **textual** IR (`.ll`), which is what `vaire` parses. `clang -c -emit-llvm` produces **bitcode** (`.bc`), a compact binary encoding of the same thing. They're equivalent — `llvm-dis` converts `.bc` to `.ll`, `llvm-as` does the reverse. Text is for humans and regexes; bitcode is what the optimizer pipeline actually consumes.
