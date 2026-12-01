package mutation

// AccessMode identifies how a field contributes to a mutation.
type AccessMode uint8

const (
	Read AccessMode = iota
	Write
)

// CheckAccess traverses only validated canonical nodes. Full-value operations
// require descendant permissions; the generated checker enforces them.
// Target reads are required too because modified/matched counts and type
// guards can reveal persisted values even for a blind assignment.
func (s Schema) CheckAccess(r Request, check func(FieldSpec, AccessMode) error) error {
	if err := s.Validate(r); err != nil {
		return err
	}
	var visit func(Predicate) error
	visit = func(p Predicate) error {
		switch p.Kind() {
		case AndKind, OrKind, NotKind:
			for _, c := range p.Children() {
				if err := visit(c); err != nil {
					return err
				}
			}
			return nil
		}
		f, err := s.Resolve(p.Model(), p.Field())
		if err != nil {
			return err
		}
		return check(f, Read)
	}
	if r.Where != nil {
		if err := visit(*r.Where); err != nil {
			return err
		}
	}
	for _, o := range r.Operations {
		f, err := s.Resolve(o.Model(), o.Field())
		if err != nil {
			return err
		}
		if err = check(f, Write); err != nil {
			return err
		}
		if err = check(f, Read); err != nil {
			return err
		}
		if o.Kind() == SetIf {
			if err = visit(o.Condition()); err != nil {
				return err
			}
		}
		if o.Kind() == AppendOriginal || o.Kind() == AddToSetWithOriginal {
			model, name := o.Source()
			src, err := s.Resolve(model, name)
			if err != nil {
				return err
			}
			if err = check(src, Read); err != nil {
				return err
			}
		}
	}
	return nil
}
