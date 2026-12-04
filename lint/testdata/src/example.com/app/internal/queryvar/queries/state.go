package queries

var cache = map[string]int{} // want `CON-008: leaf package declares package-level variables`

func Get(k string) int { return cache[k] }
