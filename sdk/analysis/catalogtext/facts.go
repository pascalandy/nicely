package catalogtext

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Taint summarizes whether a value carries hardcoded English text, raw err.Error(),
// or a locally constructed error.
type Taint struct {
	HasLetters    bool
	LetterSample  string
	HasProse      bool
	ProseSample   string
	ProseWhere    string
	HasRawErr     bool
	RawErrWhere   string
	HasOwnErr     bool
	OwnErrSample  string
	OwnErrWhere   string
	IsCommand     bool
	HasMapLetters bool
	MapLetters    string
	HasMapProse   bool
	MapProse      string
	MapProseAt    string
	HasMapRawErr  bool
	MapRawErrAt   string
}

func (t *Taint) merge(o Taint) bool {
	changed := false
	// Preserve IsCommand only while every letter or prose source is a command hint.
	hadText := t.HasLetters || t.HasProse
	oHasText := o.HasLetters || o.HasProse
	if oHasText {
		if !hadText && o.IsCommand {
			if !t.IsCommand {
				t.IsCommand = true
				changed = true
			}
		} else if !o.IsCommand && t.IsCommand {
			t.IsCommand = false
			changed = true
		}
	}
	if o.HasLetters && !t.HasLetters {
		t.HasLetters, t.LetterSample, changed = true, o.LetterSample, true
	}
	if o.HasProse && !t.HasProse {
		t.HasProse, t.ProseSample, t.ProseWhere, changed = true, o.ProseSample, o.ProseWhere, true
	}
	if o.HasRawErr && !t.HasRawErr {
		t.HasRawErr, t.RawErrWhere, changed = true, o.RawErrWhere, true
	}
	if o.HasOwnErr && !t.HasOwnErr {
		t.HasOwnErr, t.OwnErrSample, t.OwnErrWhere, changed = true, o.OwnErrSample, o.OwnErrWhere, true
	}
	if o.HasMapLetters && !t.HasMapLetters {
		t.HasMapLetters, t.MapLetters, changed = true, o.MapLetters, true
	}
	if o.HasMapProse && !t.HasMapProse {
		t.HasMapProse, t.MapProse, t.MapProseAt, changed = true, o.MapProse, o.MapProseAt, true
	}
	if o.HasMapRawErr && !t.HasMapRawErr {
		t.HasMapRawErr, t.MapRawErrAt, changed = true, o.MapRawErrAt, true
	}
	return changed
}

func (t Taint) hasVisibleTaint() bool {
	return t.HasProse || t.HasRawErr || t.HasMapProse || t.HasMapRawErr
}

// FieldTaint pairs an exported struct field name with its visible taint.
type FieldTaint struct {
	Name  string
	Taint Taint
}

// FieldsFact records exported struct fields whose values receive prose or raw err.Error().
type FieldsFact struct {
	Fields []FieldTaint
}

func (*FieldsFact) AFact() {}

func (f *FieldsFact) String() string {
	var parts []string
	for _, ft := range f.Fields {
		var kinds []string
		if ft.Taint.HasProse {
			kinds = append(kinds, "prose")
		}
		if ft.Taint.HasRawErr {
			kinds = append(kinds, "rawerr")
		}
		parts = append(parts, ft.Name+"="+strings.Join(kinds, "+"))
	}
	return "fields(" + strings.Join(parts, ",") + ")"
}

func (f *FieldsFact) lookup(name string) (Taint, bool) {
	for _, ft := range f.Fields {
		if ft.Name == name {
			return ft.Taint, true
		}
	}
	return Taint{}, false
}

// SinkParam pairs a function parameter index with its display sink kind.
type SinkParam struct {
	Index int
	Kind  SinkKind
}

// FuncFact records display-sink parameters, parameter pass-throughs, and return taint.
type FuncFact struct {
	SinkParams   []SinkParam
	RetParamBits uint64
	ReturnTaint  Taint
}

func (*FuncFact) AFact() {}

func (f *FuncFact) String() string {
	var parts []string
	for _, sp := range f.SinkParams {
		parts = append(parts, fmt.Sprintf("sink[%d]=%d", sp.Index, sp.Kind))
	}
	if f.ReturnTaint.HasProse {
		parts = append(parts, "ret=prose")
	}
	if f.ReturnTaint.HasRawErr {
		parts = append(parts, "ret=rawerr")
	}
	if f.ReturnTaint.HasOwnErr {
		parts = append(parts, "ret=ownerr")
	}
	return "func(" + strings.Join(parts, ",") + ")"
}

type fieldID struct {
	typeName *types.TypeName
	anon     *types.Struct
	field    string
}

func (st *state) selectorFieldID(sel *ast.SelectorExpr) (fieldID, bool) {
	selection, ok := st.pass.TypesInfo.Selections[sel]
	if !ok || selection.Kind() != types.FieldVal {
		return fieldID{}, false
	}
	recv := selection.Recv()
	tn := namedTypeObj(recv)
	if tn != nil {
		return fieldID{typeName: tn, field: sel.Sel.Name}, true
	}
	if ptr, ok := recv.(*types.Pointer); ok {
		recv = ptr.Elem()
	}
	if stct, ok := recv.Underlying().(*types.Struct); ok {
		return fieldID{anon: stct, field: sel.Sel.Name}, true
	}
	return fieldID{}, false
}

func (st *state) lookupField(fid fieldID) Taint {
	var out Taint
	if t, ok := st.fieldTaint[fid]; ok {
		out.merge(t)
	}
	if fid.typeName != nil && fid.typeName.Pkg() != nil && fid.typeName.Pkg() != st.pass.Pkg {
		if fact := st.importFieldsFact(fid.typeName); fact != nil {
			if ft, ok := fact.lookup(fid.field); ok {
				out.merge(ft)
			}
		}
	}
	return out
}

func (st *state) importFieldsFact(tn *types.TypeName) *FieldsFact {
	if cached, ok := st.importedF[tn]; ok {
		return cached
	}
	var fact FieldsFact
	if st.pass.ImportObjectFact(tn, &fact) {
		st.importedF[tn] = &fact
		return &fact
	}
	st.importedF[tn] = nil
	return nil
}

func (st *state) importFuncFact(fn *types.Func) *FuncFact {
	if cached, ok := st.importedFn[fn]; ok {
		return cached
	}
	var fact FuncFact
	if st.pass.ImportObjectFact(fn, &fact) {
		st.importedFn[fn] = &fact
		return &fact
	}
	st.importedFn[fn] = nil
	return nil
}

func (st *state) exportFieldFacts() {
	byType := map[*types.TypeName]map[string]Taint{}
	for fid, t := range st.fieldTaint {
		if fid.typeName == nil || fid.typeName.Pkg() != st.pass.Pkg || !fid.typeName.Exported() {
			continue
		}
		if !token.IsExported(fid.field) || !t.hasVisibleTaint() {
			continue
		}
		if byType[fid.typeName] == nil {
			byType[fid.typeName] = map[string]Taint{}
		}
		byType[fid.typeName][fid.field] = Taint{
			HasProse:     t.HasProse,
			ProseSample:  t.ProseSample,
			ProseWhere:   t.ProseWhere,
			HasRawErr:    t.HasRawErr,
			RawErrWhere:  t.RawErrWhere,
			HasMapProse:  t.HasMapProse,
			MapProse:     t.MapProse,
			MapProseAt:   t.MapProseAt,
			HasMapRawErr: t.HasMapRawErr,
			MapRawErrAt:  t.MapRawErrAt,
		}
	}
	for tn, fields := range byType {
		names := make([]string, 0, len(fields))
		for name := range fields {
			names = append(names, name)
		}
		sort.Strings(names)
		sorted := make([]FieldTaint, 0, len(names))
		for _, name := range names {
			sorted = append(sorted, FieldTaint{Name: name, Taint: fields[name]})
		}
		st.pass.ExportObjectFact(tn, &FieldsFact{Fields: sorted})
	}
}

func (st *state) exportFuncFacts() {
	seen := map[*types.Func]bool{}
	for fn := range st.funcSinks {
		seen[fn] = true
	}
	for fn := range st.funcRetTaint {
		seen[fn] = true
	}
	for fn := range st.funcRetParams {
		seen[fn] = true
	}
	for fn := range seen {
		if fn.Pkg() != st.pass.Pkg || !fn.Exported() {
			continue
		}
		sinks := st.funcSinks[fn]
		retBits := st.funcRetParams[fn]
		ret := st.funcRetTaint[fn]
		keepRet := Taint{
			HasProse:     ret.HasProse,
			ProseSample:  ret.ProseSample,
			ProseWhere:   ret.ProseWhere,
			HasRawErr:    ret.HasRawErr,
			RawErrWhere:  ret.RawErrWhere,
			HasOwnErr:    ret.HasOwnErr,
			OwnErrSample: ret.OwnErrSample,
			OwnErrWhere:  ret.OwnErrWhere,
			HasMapProse:  ret.HasMapProse,
			MapProse:     ret.MapProse,
			MapProseAt:   ret.MapProseAt,
			HasMapRawErr: ret.HasMapRawErr,
			MapRawErrAt:  ret.MapRawErrAt,
		}
		if len(sinks) == 0 && retBits == 0 && !keepRet.HasProse && !keepRet.HasRawErr && !keepRet.HasOwnErr && !keepRet.HasMapProse && !keepRet.HasMapRawErr {
			continue
		}
		idxs := make([]int, 0, len(sinks))
		for idx := range sinks {
			idxs = append(idxs, idx)
		}
		sort.Ints(idxs)
		sorted := make([]SinkParam, 0, len(idxs))
		for _, idx := range idxs {
			sorted = append(sorted, SinkParam{Index: idx, Kind: sinks[idx]})
		}
		st.pass.ExportObjectFact(fn, &FuncFact{SinkParams: sorted, RetParamBits: retBits, ReturnTaint: keepRet})
	}
}

func (st *state) mergeVar(obj types.Object, t Taint) bool {
	cur := st.varTaint[obj]
	if cur.merge(t) {
		st.varTaint[obj] = cur
		return true
	}
	return false
}

func (st *state) mergeMapValue(obj types.Object, t Taint) bool {
	var mt Taint
	if t.HasLetters {
		mt.HasMapLetters, mt.MapLetters = true, t.LetterSample
	}
	if t.HasProse {
		mt.HasMapProse, mt.MapProse, mt.MapProseAt = true, t.ProseSample, t.ProseWhere
	}
	if t.HasRawErr {
		mt.HasMapRawErr, mt.MapRawErrAt = true, t.RawErrWhere
	}
	return st.mergeVar(obj, mt)
}

func mapElemTaint(t Taint) Taint {
	var out Taint
	if t.HasMapLetters {
		out.HasLetters, out.LetterSample = true, t.MapLetters
	}
	if t.HasMapProse {
		out.HasProse, out.ProseSample, out.ProseWhere = true, t.MapProse, t.MapProseAt
	}
	if t.HasMapRawErr {
		out.HasRawErr, out.RawErrWhere = true, t.MapRawErrAt
	}
	return out
}

func (st *state) mergeField(fid fieldID, t Taint) bool {
	cur := st.fieldTaint[fid]
	if cur.merge(t) {
		st.fieldTaint[fid] = cur
		return true
	}
	return false
}
