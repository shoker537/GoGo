package lib

func Words(s string) []string { return s.trim().lower().split(" ") }
