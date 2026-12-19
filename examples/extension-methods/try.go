package main

import "os"

func readConfig() ([]byte, error) {
	data := Try(os.ReadFile("config.json"))
	return data
}
