package ir

import "strings"

var initialisms = map[string]string{"id": "ID", "uuid": "UUID", "url": "URL", "http": "HTTP", "api": "API"}

// Pascal turns "available_days" or "deduct-balance" into "AvailableDays" or "DeductBalance".
func Pascal(s string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == '.' }) {
		if up, ok := initialisms[w]; ok {
			b.WriteString(up)
			continue
		}
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

// Camel turns "check-balance" into "checkBalance".
func Camel(s string) string {
	ws := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == '.' })
	if len(ws) == 0 {
		return ""
	}
	return ws[0] + Pascal(strings.Join(ws[1:], "_"))
}

// Snake turns "deduct-balance" into "deduct_balance".
func Snake(s string) string { return strings.ReplaceAll(s, "-", "_") }

// Domain is the first segment of an ID.
func (id ID) Domain() string { d, _, _ := strings.Cut(string(id), "."); return d }

// Last is the final segment of an ID.
func (id ID) Last() string { return string(id)[strings.LastIndexByte(string(id), '.')+1:] }

// Local drops the domain segment: "hrm.leave-balance" becomes "leave-balance".
func (id ID) Local() string { _, l, _ := strings.Cut(string(id), "."); return l }

// TypeName is the Go type of a record: "hrm.leave-balance" becomes "LeaveBalance".
func (id ID) TypeName() string { return Pascal(id.Local()) }

// FuncName is the Go function of a leaf or operation: "hrm.leave.deduct-balance" becomes "DeductBalance".
func (id ID) FuncName() string { return Pascal(id.Last()) }

// ErrName is the Go sentinel of an error: "hrm.insufficient-balance" becomes "ErrInsufficientBalance".
func (id ID) ErrName() string { return "Err" + Pascal(id.Local()) }

// FileName is the Go file of a leaf or operation: "hrm.leave.deduct-balance" becomes "deduct_balance.go".
func (id ID) FileName() string { return Snake(id.Last()) + ".go" }
