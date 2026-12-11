package lipo

func (l *Lipo) ExtractFamily(arches ...string) error {
	return l.extract(true, arches)
}
