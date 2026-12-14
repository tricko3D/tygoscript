package syntax

func References(body Block) map[string]bool {
	names := map[string]bool{}
	var visit func(Expr)
	var block func(Block)
	visit = func(node Expr) {
		switch x := node.(type) {
		case Name:
			names[x.Text] = true
		case Unary:
			visit(x.Value)
		case Binary:
			visit(x.Left)
			visit(x.Right)
		case Member:
			visit(x.Object)
		case Index:
			visit(x.Object)
			visit(x.Key)
		case Call:
			visit(x.Target)
			for _, a := range x.Args {
				visit(a)
			}
		case Lambda:
			block(x.Fn.Body)
		case Match:
			visit(x.Subject)
			for _, a := range x.Arms {
				visit(a.Guard)
				visit(a.Body)
			}
		case Select:
			for _, a := range x.Arms {
				for _, arg := range a.Args {
					visit(arg)
				}
				visit(a.Body)
			}
		}
	}
	block = func(items Block) {
		for _, item := range items {
			switch s := item.(type) {
			case Let:
				visit(s.Value)
			case Assign:
				visit(s.Target)
				visit(s.Value)
			case Return:
				visit(s.Value)
			case Evaluate:
				visit(s.Value)
			case If:
				visit(s.Condition)
				block(s.Then)
				block(s.Else)
			case Loop:
				block(Block{s.Init})
				visit(s.Condition)
				block(s.Body)
				block(Block{s.Update})
			}
		}
	}
	block(body)
	return names
}
