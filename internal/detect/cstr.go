package detect

// Generic because syscall.Utsname is int8 or uint8 depending on the architecture.
func cstr[T int8 | uint8](a []T) string {
	b := make([]byte, 0, len(a))
	for _, v := range a {
		if v == 0 {
			break
		}
		b = append(b, byte(v))
	}
	return string(b)
}
