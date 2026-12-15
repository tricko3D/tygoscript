package syntax

type references struct {
	free  map[string]bool
	bound map[string]int
	names []string
}

func (f Function) FreeNames() map[string]bool {
	r := references{free: map[string]bool{}, bound: map[string]int{}}
	r.function(f)
	return r.free
}

func (r *references) bind(name string) {
	if name != "" && name != "_" && !IsReserved(name) {
		r.names = append(r.names, name)
		r.bound[name]++
	}
}

func (r *references) pattern(p Pattern) {
	switch {
	case p.Inner != nil:
		r.pattern(*p.Inner)
	case p.Name == "{}":
		for _, field := range p.Fields {
			r.pattern(field.Value)
		}
	default:
		r.bind(p.Name)
	}
}

func (r *references) leave(mark int) {
	for _, name := range r.names[mark:] {
		r.bound[name]--
	}
	r.names = r.names[:mark]
}

func (r *references) function(f Function) {
	defer r.leave(len(r.names))
	for _, p := range f.Params {
		r.bind(p.Name)
	}
	r.block(f.Body)
}

func (r *references) expression(node Expr) {
	switch x := node.(type) {
	case Name:
		name := x.Text
		if name == "super" {
			name = "this"
		}
		if r.bound[name] == 0 {
			r.free[name] = true
		}
	case Unary:
		r.expression(x.Value)
	case Binary:
		r.expression(x.Left)
		r.expression(x.Right)
	case Member:
		r.expression(x.Object)
	case Index:
		r.expression(x.Object)
		r.expression(x.Key)
	case Call:
		r.expression(x.Target)
		for _, a := range x.Args {
			r.expression(a)
		}
	case Lambda:
		r.function(x.Fn)
	case Match:
		r.expression(x.Subject)
		for _, a := range x.Arms {
			mark := len(r.names)
			r.pattern(a.Pattern)
			r.expression(a.Guard)
			r.expression(a.Body)
			r.leave(mark)
		}
	case Select:
		for _, a := range x.Arms {
			for _, arg := range a.Args {
				r.expression(arg)
			}
			mark := len(r.names)
			r.bind(a.Binding)
			r.expression(a.Body)
			r.leave(mark)
		}
	}
}

func (r *references) block(items Block) {
	defer r.leave(len(r.names))
	for _, item := range items {
		r.statement(item)
	}
}

func (r *references) statement(item Stmt) {
	switch s := item.(type) {
	case Let:
		r.expression(s.Value)
		r.pattern(s.Pattern)
	case Assign:
		r.expression(s.Target)
		r.expression(s.Value)
	case Return:
		r.expression(s.Value)
	case Evaluate:
		r.expression(s.Value)
	case If:
		r.expression(s.Condition)
		r.block(s.Then)
		r.block(s.Else)
	case Loop:
		defer r.leave(len(r.names))
		r.statement(s.Init)
		r.expression(s.Condition)
		r.block(s.Body)
		r.statement(s.Update)
	}
}
