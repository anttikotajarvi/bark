package codegen

import (
	"fmt"
	"strings"
)

func Indent(text string, spaces int) string {
	prefix := strings.Repeat(" ", spaces)
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			lines[i] = ""
		} else {
			lines[i] = prefix + strings.TrimSpace(line)
		}
	}
	return strings.Join(lines, "\n")
}

func Mapping(keyType, valueType string) string {
	return fmt.Sprintf("Mapping<%s, %s>", keyType, valueType)
}

func Field(name, typeExpr string) string {
	return fmt.Sprintf("%s: %s", PropertyName(name), typeExpr)
}

func ClassDecl(name, contents string) string {
	return fmt.Sprintf("class %s {\n%s\n}", name, Indent(contents, 2))
}

func OpenClassDecl(name, contents string) string {
	return fmt.Sprintf("open class %s {\n%s\n}", name, Indent(contents, 2))
}

// Backticked so names like old-products, 2024 or class are valid.
func PropertyName(name string) string {
	return "`" + name + "`"
}

// RawString quotes s as a Pkl raw string (#"..."#), with enough #s that
// nothing in s ends it or starts an interpolation.
func RawString(s string) string {
	d := "#"
	for strings.Contains(s, `"`+d) || strings.Contains(s, `\`+d) {
		d += "#"
	}
	return d + `"` + s + `"` + d
}

func ImportAs(path, name string) string {
	return fmt.Sprintf("import %q as %s", path, name)
}
