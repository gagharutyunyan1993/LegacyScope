package model

import "testing"

func TestProcedureNames(t *testing.T) {
	for _, text := range []string{"calcTax", "Lib/Tax", "Lib/", " x ", "*LIBL/a", "表"} {
		if got := ProcedureName(text); got == nil || *got != (NameExpression{Kind: NameLiteral, Text: text}) {
			t.Errorf("%q: got %v", text, got)
		}
	}
	for _, text := range []string{"", " ", "\t "} {
		if got := ProcedureName(text); got != nil {
			t.Errorf("%q: got %v", text, got)
		}
	}
}

func TestObjectAndFileNames(t *testing.T) {
	for _, tt := range []struct{ text, object, file string }{
		{"CUSTOMERS", "- CUSTOMERS", "- CUSTOMERS"},
		{"SALES/CUSTOMERS", "SALES CUSTOMERS", "SALES CUSTOMERS"},
		{"Sales/Customers", "Sales Customers", "Sales Customers"},
		{" SALES / CUSTOMERS ", "SALES CUSTOMERS", "SALES CUSTOMERS"},
		{"CUSTOMERS ", "- CUSTOMERS", "- CUSTOMERS"},
		{"*LIBL/CUSTOMERS", "- CUSTOMERS", "- CUSTOMERS"},
		{" *libl /CUSTOMERS", "- CUSTOMERS", "- CUSTOMERS"},
		{"*CURLIB/CUSTOMERS", "*CURLIB CUSTOMERS", "*CURLIB CUSTOMERS"},
		{"/CUSTOMERS", "- CUSTOMERS", "- CUSTOMERS"},
		{"SALES.CUSTOMERS", "- SALES.CUSTOMERS", "- SALES.CUSTOMERS"},
		{"Größe/表", "Größe 表", "Größe 表"},
		{"", "", ""}, {"  ", "", ""}, {"SALES/", "", ""}, {"SALES/ ", "", ""}, {"/", "", ""},
		{"A/B/C", "A/B C", ""}, {"/A/B", "/A B", ""}, {"SALES/CUSTOMERS(JAN)", "SALES CUSTOMERS(JAN)", ""}, {"CUSTOMERS(JAN", "- CUSTOMERS(JAN", ""}, {"JAN)", "- JAN)", ""},
	} {
		describe := func(name *NameExpression) string {
			switch {
			case name == nil:
				return ""
			case name.Kind != NameLiteral:
				return string(name.Kind)
			case name.Qualifier == nil:
				return "- " + name.Text
			}
			return *name.Qualifier + " " + name.Text
		}
		if got := describe(ObjectName(tt.text)); got != tt.object {
			t.Errorf("object %q: got %q, want %q", tt.text, got, tt.object)
		}
		if got := describe(FileName(tt.text)); got != tt.file {
			t.Errorf("file %q: got %q, want %q", tt.text, got, tt.file)
		}
	}
}
