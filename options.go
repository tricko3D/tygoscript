package main

type present uint32

func some(v val) val {
	switch tag := v.ref.(type) {
	case nil:
		v.ref = present(1)
	case present:
		v.ref = tag + 1
	}
	return v
}
func unpack(t string, v val) variant {
	if !is(t, "Option") {
		return v.ref.(variant)
	}
	if v.ref == nil {
		return variant{tag: "None"}
	}
	if tag, ok := v.ref.(present); ok {
		if tag == 1 {
			v.ref = nil
		} else {
			v.ref = tag - 1
		}
	}
	return variant{"Some", v}
}
