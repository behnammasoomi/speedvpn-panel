package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	content, err := os.ReadFile("license-server/api.php")
	if err != nil {
		fmt.Println("Error reading file:", err)
		os.Exit(1)
	}

	// Find the location to insert
	search := "'install' => $inst,\n        ];"
	replace := "'user_limit' => (int)($lic['user_limit'] ?? 0),\n            'auto_renew' => !empty($lic['auto_renew']),\n            'install' => $inst,\n        ];"

	newContent := strings.Replace(string(content), search, replace, 1)
	if newContent == string(content) {
		fmt.Println("Pattern not found!")
		os.Exit(1)
	}

	err = os.WriteFile("license-server/api.php", []byte(newContent), 0644)
	if err != nil {
		fmt.Println("Error writing file:", err)
		os.Exit(1)
	}
	fmt.Println("Done")
}