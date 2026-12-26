package nudge

import "os"

// Load returns the parsed template for kind. An empty path uses the embedded
// generic default ([Default]); any other path is read exactly as written — no ~
// expansion, no directory walk, no filename convention — so it is the one file
// the operator's config names. An unreadable file is a *[TemplateError] with
// rule [RuleUnreadable]; a readable one is parsed by [Parse]. Load is the
// fire-time read: it runs on every fire, so an edit takes effect on the next one
// with no restart.
func Load(kind Kind, path string) (Template, error) {
	data, terr := readTemplate(kind, path)
	if terr != nil {
		return Template{}, terr
	}
	return Parse(kind, data)
}

// CheckFile reports every problem with the template the config names for kind,
// in file order, or nil when it is clean: one [RuleUnreadable] problem when the
// file cannot be read, otherwise every refusal [Check] finds. An empty path
// checks the embedded default. It is the `lucid validate` read (the nudges
// check), which reports one finding per problem.
func CheckFile(kind Kind, path string) []*TemplateError {
	data, terr := readTemplate(kind, path)
	if terr != nil {
		return []*TemplateError{terr}
	}
	return Check(kind, data)
}

// readTemplate returns the template bytes for kind: the embedded default for an
// empty path, otherwise exactly the file at path. An unknown kind is refused; a
// read failure is a [RuleUnreadable] refusal carrying the operating-system
// error.
func readTemplate(kind Kind, path string) ([]byte, *TemplateError) {
	if _, ok := kindSpecs[kind]; !ok {
		return nil, unknownKindError(kind)
	}
	if path == "" {
		return Default(kind), nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: the operator's configured template path, read exactly as written (the firewall seam)
	if err != nil {
		return nil, &TemplateError{Rule: RuleUnreadable, Msg: reasonUnreadable + ": " + err.Error()}
	}
	return data, nil
}
