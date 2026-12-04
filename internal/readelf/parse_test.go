package readelf

import "testing"

const sectionsOut = `Section Headers:
  [Nr] Name              Type            Address          Off    Size   ES Flg Lk Inf Al
  [ 0]                   NULL            0000000000000000 000000 000000 00      0   0  0
  [ 1] .interp           PROGBITS        0000000000000318 000318 00001c 00   A  0   0  1
  [ 2] .note.gnu.property NOTE            0000000000000338 000338 000020 00   A  0   0  8
  [ 3] .text             PROGBITS        0000000000001050 001050 00015a 00  AX  0   0 16
  [ 4] .bss              NOBITS          000000000000401c 00301c 000004 00  WA  0   0  1
  [ 5] .symtab           SYMTAB          0000000000000000 003070 000390 18      6  18  8
Key to Flags:
  W (write), A (alloc), X (execute)
`

const segmentsOut = `Program Headers:
  Type           Offset   VirtAddr           PhysAddr           FileSiz  MemSiz   Flg Align
  PHDR           0x000040 0x0000000000000040 0x0000000000000040 0x0002d8 0x0002d8 R   0x8
  INTERP         0x000318 0x0000000000000318 0x0000000000000318 0x00001c 0x00001c R   0x1
      [Requesting program interpreter: /lib64/ld-linux-x86-64.so.2]
  LOAD           0x001000 0x0000000000001000 0x0000000000001000 0x0001b9 0x0001b9 R E 0x1000
  GNU_STACK      0x000000 0x0000000000000000 0x0000000000000000 0x000000 0x000000 RW  0x10

 Section to Segment mapping:
  Segment Sections...
   00     
   01     .interp 
   02     .text .bss 
   03     
`

const symbolsOut = `Symbol table '.dynsym' contains 2 entries:
   Num:    Value          Size Type    Bind   Vis      Ndx Name
     0: 0000000000000000     0 NOTYPE  LOCAL  DEFAULT  UND 
     1: 0000000000000000     0 FUNC    GLOBAL DEFAULT  UND puts@GLIBC_2.2.5 (2)

Symbol table '.symtab' contains 2 entries:
   Num:    Value          Size Type    Bind   Vis      Ndx Name
     0: 0000000000000000     0 NOTYPE  LOCAL  DEFAULT  UND 
     1: 0000000000001139    26 FUNC    GLOBAL DEFAULT    3 main
`

const relocsOut = `
Relocation section '.rela.text' at offset 0x188 contains 3 entries:
    Offset             Info             Type               Symbol's Value  Symbol's Name + Addend
0000000000000011  0000000500000002 R_X86_64_PC32          0000000000000000 g - 4
0000000000000026  0000000600000004 R_X86_64_PLT32         0000000000000000 printf - 4

Relocation section '.rela.dyn' at offset 0x540 contains 2 entries:
    Offset             Info             Type               Symbol's Value  Symbol's Name + Addend
0000000000003de8  0000000000000008 R_X86_64_RELATIVE                         1130
0000000000003fe0  0000000100000006 R_X86_64_GLOB_DAT      0000000000000000 _ITM_deregisterTMCloneTable + 0
`

func TestParseSections(t *testing.T) {
	secs := parseSections(sectionsOut)
	if len(secs) != 5 { // the null section is skipped
		t.Fatalf("got %d sections, want 5", len(secs))
	}
	if s := secs[1]; s.Name != ".note.gnu.property" || s.Type != "NOTE" || s.Align != 8 {
		t.Errorf("section 2 parsed wrong: %+v", s)
	}
	if s := secs[2]; s.Flags != "AX" || s.Size != 0x15a || s.Align != 16 {
		t.Errorf(".text parsed wrong: %+v", s)
	}
	// Empty Flg column must not shift Lk/Inf/Al.
	if s := secs[4]; s.Flags != "" || s.Link != 6 || s.Info != 18 || s.Align != 8 || s.EntSz != 0x18 {
		t.Errorf(".symtab parsed wrong: %+v", s)
	}
}

func TestParseSegmentsAndLink(t *testing.T) {
	rep := &Report{Sections: parseSections(sectionsOut), Segments: parseSegments(segmentsOut)}
	rep.link()
	if len(rep.Segments) != 4 {
		t.Fatalf("got %d segments, want 4", len(rep.Segments))
	}
	if s := rep.Segments[1]; s.Type != "INTERP" || s.Interp != "/lib64/ld-linux-x86-64.so.2" {
		t.Errorf("INTERP wrong: %+v", s)
	}
	load := rep.Segments[2]
	if load.Flags != "R E" || load.Align != 0x1000 || load.VAddr != 0x1000 {
		t.Errorf("LOAD wrong: %+v", load)
	}
	if len(load.SecPos) != 2 || rep.Sections[load.SecPos[0]].Name != ".text" {
		t.Errorf("LOAD sections wrong: %v", load.SecPos)
	}
	if text := rep.Sections[2]; len(text.SegPos) != 1 || text.SegPos[0] != 2 {
		t.Errorf(".text segments wrong: %v", text.SegPos)
	}
	if len(rep.Segments[3].SecPos) != 0 {
		t.Errorf("GNU_STACK should contain no sections")
	}
}

func TestParseSymbols(t *testing.T) {
	tabs := parseSymbols(symbolsOut)
	if len(tabs) != 2 || tabs[0].Name != ".dynsym" || tabs[1].Name != ".symtab" {
		t.Fatalf("tables wrong: %+v", tabs)
	}
	if s := tabs[0].Symbols[1]; s.Name != "puts@GLIBC_2.2.5" || s.Ndx != "UND" || s.Type != "FUNC" {
		t.Errorf("dynsym entry wrong: %+v", s)
	}
	if s := tabs[1].Symbols[1]; s.Name != "main" || s.Value != 0x1139 || s.Size != 26 || s.Ndx != "3" {
		t.Errorf("symtab entry wrong: %+v", s)
	}
	if s := tabs[1].Symbols[0]; s.Name != "" {
		t.Errorf("null symbol should have empty name, got %q", s.Name)
	}
}

func TestParseRelocs(t *testing.T) {
	tabs := parseRelocs(relocsOut)
	if len(tabs) != 2 || tabs[0].AppliesTo() != ".text" || len(tabs[0].Entries) != 2 {
		t.Fatalf("tables wrong: %+v", tabs)
	}
	if r := tabs[0].Entries[1]; r.Type != "R_X86_64_PLT32" || r.SymName != "printf" || r.Addend != "- 4" {
		t.Errorf("PLT32 entry wrong: %+v", r)
	}
	if r := tabs[1].Entries[0]; r.SymName != "" || r.Addend != "1130" {
		t.Errorf("RELATIVE entry wrong: %+v", r)
	}
	if r := tabs[1].Entries[1]; r.SymName != "_ITM_deregisterTMCloneTable" || r.Addend != "+ 0" {
		t.Errorf("GLOB_DAT entry wrong: %+v", r)
	}
}
