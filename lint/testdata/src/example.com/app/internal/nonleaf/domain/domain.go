package domain

var registry = map[string]int{}

func init() { registry["a"] = 1 }

func Get(k string) int { return registry[k] }
